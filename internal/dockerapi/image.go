package dockerapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Sanjeever/lxnt/internal/oci"
)

type imagePull func(context.Context) (*oci.Process, error)

type localImage struct {
	reference string       // 镜像名称及清单摘要
	process   *oci.Process // 可供独立容器启动的进程配置
}

type PullOptions struct {
	VolumeItems  int             // 卷内文件和目录的总数上限
	WritableMiB  int             // 单个容器的可写文件预算
	DynamicMiB   int             // 每个来宾地址空间的动态内存预算
	Forks        int32           // 每次执行的累计 fork 上限
	Threads      int             // 每个进程的存活线程上限
	IntelVendor  bool            // 以 Intel 厂商标识运行拉取的镜像
	X86V2        bool            // 向拉取的镜像报告 x86-64-v2 特性位
	Forward      LoopbackForward // 管道启动者为一个已授权镜像预设的回环入口
	LargeImages  bool            // 授权该管道为每个镜像使用更大的字节和条目预算
	ImageSearch  bool            // 授权来宾 UID 0 列出和搜索镜像目录
	AllowEnv     []string        // 客户端可向来宾环境添加的变量名
	Instructions uint64          // 每个容器的指令上限，零使用会话默认值
	Allowed      []string        // 会话可拉取的镜像清单
	VolumeRoot   string          // 创建会话卷的宿主私有目录
	VolumeCount  int             // 会话可同时保留的卷数
	BindFile     string          // 用户授权读取的宿主普通文件
	BindTarget   string          // 用户授权覆盖的绝对来宾路径
}

type LoopbackForward struct {
	Image string // 目标镜像的完整清单引用
	Host  uint16 // 127.0.0.1 上的固定 TCP 端口
	Guest uint16 // 私有网络内的目标 TCP 端口
}

// Session 在开放管道前加载本地镜像或验证允许拉取的引用。
func Session(reference, layout string, opts PullOptions) (http.Handler, error) {
	s := &session{}
	if reference != "" || layout != "" {
		name, digest, ok := strings.Cut(reference, "@")
		if !ok || name == "" || layout == "" || len(opts.Allowed) != 0 {
			return nil, fmt.Errorf("expected image name@sha256:<digest> and local layout")
		}
		p, err := oci.Load(layout, digest)
		if err != nil {
			return nil, err
		}
		s.images = []localImage{{reference, p}}
	}
	if len(opts.Allowed) != 0 {
		s.allowEnv = make(map[string]bool, len(opts.AllowEnv))
		for _, key := range opts.AllowEnv {
			if !envName.MatchString(key) || s.allowEnv[key] {
				return nil, fmt.Errorf("expected distinct guest environment variable names")
			}
			s.allowEnv[key] = true
		}
		if (opts.BindFile == "") != (opts.BindTarget == "") || opts.BindTarget != "" && !strings.HasPrefix(opts.BindTarget, "/") {
			return nil, fmt.Errorf("expected a host file and absolute guest bind target")
		}
		s.volumeRoot, s.bindFile, s.bindTarget = opts.VolumeRoot, opts.BindFile, opts.BindTarget
		s.instructions = opts.Instructions
		s.forks = opts.Forks
		s.threads = opts.Threads
		s.dynamicMiB = opts.DynamicMiB
		s.writableMiB = opts.WritableMiB
		s.volumeItems = opts.VolumeItems
		s.volumeCount = opts.VolumeCount
		s.intelVendor = opts.IntelVendor
		s.x86V2 = opts.X86V2
		s.imageSearch = opts.ImageSearch
		s.allowed = make(map[oci.HubImage]imagePull)
		for _, ref := range opts.Allowed {
			h, err := oci.ParseHubImage(ref)
			if err != nil {
				return nil, err
			}
			s.allowed[h] = func(ctx context.Context) (*oci.Process, error) {
				return h.Pull(ctx, opts.LargeImages)
			}
		}
		if f := opts.Forward; f != (LoopbackForward{}) {
			h, err := oci.ParseHubImage(f.Image)
			if err != nil || s.allowed[h] == nil || f.Host == 0 || f.Guest == 0 {
				return nil, fmt.Errorf("expected an authorized manifest and fixed loopback forwarding ports")
			}
			f.Image = h.String()
			s.forward = f
		}
	}
	return routes(container{}, s), nil
}

func (s *session) lookupImage(key string) *localImage {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.imageLocked(key)
}

func (s *session) imageLocked(key string) *localImage {
	if len(s.allowed) != 0 {
		if h, err := oci.ParseHubImage(key); err == nil {
			key = h.String()
		} else {
			tag := strings.TrimPrefix(key, "docker.io/library/")
			if !strings.Contains(tag, ":") {
				tag += ":latest"
			}
			if ref, ok := s.tags[tag]; ok {
				key = ref
			}
		}
	}
	for i := range s.images {
		img := &s.images[i]
		if img.reference == key || img.process.ImageID == key {
			return img
		}
	}
	return nil
}

func (s *session) tagsLocked(ref string) []string {
	tags := []string{}
	for tag, target := range s.tags {
		if target == ref {
			tags = append(tags, tag)
		}
	}
	slices.Sort(tags)
	return tags
}

var versionTag = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

func (s *session) tagImage(w http.ResponseWriter, r *http.Request) {
	source, ok := strings.CutSuffix(r.PathValue("path"), "/tag")
	if !ok {
		failure(w, http.StatusNotFound, "unsupported LXNT API request: "+r.Method+" "+r.URL.Path)
		return
	}
	q, err := url.ParseQuery(r.URL.RawQuery)
	ref, parseErr := oci.ParseHubImage(source)
	repo := q.Get("repo")
	tag := q.Get("tag")
	if err != nil || parseErr != nil || r.ContentLength != 0 || len(q) != 2 || len(q["repo"]) != 1 ||
		len(q["tag"]) != 1 || len(tag) > 128 || tag != "latest" && !versionTag.MatchString(tag) ||
		!strings.HasPrefix(ref.String(), "docker.io/library/"+repo+"@") {
		failure(w, http.StatusBadRequest, "expected a manifest digest and the same repository's latest or numeric version tag")
		return
	}
	s.mu.Lock()
	if s.imageLocked(ref.String()) == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such image: "+source)
		return
	}
	if s.tags == nil {
		s.tags = make(map[string]string)
	}
	// 按授权清单数为版本和 latest 预留标签空间，限制同一管道内的别名总量。
	key := repo + ":" + tag
	if _, exists := s.tags[key]; !exists && len(s.tags) >= 2*len(s.allowed) {
		s.mu.Unlock()
		failure(w, http.StatusConflict, "session image tag limit reached")
		return
	}
	s.tags[key] = ref.String()
	s.mu.Unlock()
	w.WriteHeader(http.StatusCreated)
}

func (s *session) pullImage(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) != 2 || len(q["fromImage"]) != 1 || len(q["tag"]) != 1 || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "expected fromImage and manifest digest")
		return
	}
	h, err := oci.ParseHubImage(q.Get("fromImage") + "@" + q.Get("tag"))
	if err != nil {
		failure(w, http.StatusBadRequest, err.Error())
		return
	}
	pull := s.allowed[h]
	if pull == nil {
		failure(w, http.StatusForbidden, "image not authorized for this pipe: "+h.String())
		return
	}
	if !s.pulling.TryLock() {
		failure(w, http.StatusConflict, "another image pull is in progress")
		return
	}
	defer s.pulling.Unlock()
	status := "Already present: "
	if s.lookupImage(h.String()) == nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		p, err := pull(ctx)
		if err != nil {
			failure(w, http.StatusBadGateway, "pull "+h.String()+": "+err.Error())
			return
		}
		if ctx.Err() != nil {
			failure(w, http.StatusRequestTimeout, ctx.Err().Error())
			return
		}
		if s.imageSearch {
			for i := range p.Files {
				p.Files[i].RootSearch = p.Files[i].Directory
			}
		}
		s.mu.Lock()
		s.images = append(s.images, localImage{h.String(), p})
		s.mu.Unlock()
		status = "Downloaded: "
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": status + h.String()})
}

func (s *session) listImages(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		failure(w, http.StatusBadRequest, "invalid image query")
		return
	}
	var dangling bool
	for key, values := range q {
		if len(values) != 1 {
			failure(w, http.StatusBadRequest, "duplicate image option "+key)
			return
		}
		switch key {
		case "all":
			// 会话没有中间镜像，两种取值对应同一份列表。
			if _, err := strconv.ParseBool(values[0]); err != nil {
				failure(w, http.StatusBadRequest, "invalid all option")
				return
			}
		case "only_ids":
			if values[0] != "0" {
				failure(w, http.StatusBadRequest, "unsupported only_ids option")
				return
			}
		case "filters":
			filters, ok := decodeFilters(values[0])
			if !ok {
				failure(w, http.StatusBadRequest, "invalid image filters")
				return
			}
			for name, flags := range filters {
				if name != "dangling" || len(flags) != 1 || !flags["true"] && !flags["false"] {
					failure(w, http.StatusBadRequest, "unsupported image filter "+name)
					return
				}
				dangling = flags["true"]
			}
		default:
			failure(w, http.StatusBadRequest, "unsupported image option "+key)
			return
		}
	}
	items := []map[string]any{}
	if s != nil && !dangling {
		s.mu.Lock()
		for _, img := range s.images {
			p := img.process
			count := 0
			for _, c := range s.containers {
				if c.process == p {
					count++
				}
			}
			items = append(items, map[string]any{
				"Id": p.ImageID, "ParentId": "", "RepoTags": s.tagsLocked(img.reference), "RepoDigests": []string{img.reference},
				"Created": p.Created.Unix(), "Size": p.LayerBytes, "SharedSize": -1, "Labels": p.Labels, "Containers": count,
			})
		}
		s.mu.Unlock()
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(items)
}

func (s *session) inspectImage(w http.ResponseWriter, r *http.Request) {
	key, ok := strings.CutSuffix(r.PathValue("path"), "/json")
	s.mu.Lock()
	img := s.imageLocked(key)
	if !ok || img == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such image: "+key)
		return
	}
	tags := s.tagsLocked(img.reference)
	s.mu.Unlock()
	if r.URL.RawQuery != "" {
		failure(w, http.StatusBadRequest, "unsupported image inspect options")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	p := img.process
	item := map[string]any{
		"Id": p.ImageID, "RepoTags": tags, "RepoDigests": []string{img.reference}, "Config": p.ImageConfig,
		"Architecture": "amd64", "Os": "linux", "Size": p.LayerBytes,
	}
	if !p.Created.IsZero() {
		item["Created"] = p.Created
	}
	json.NewEncoder(w).Encode(item)
}
