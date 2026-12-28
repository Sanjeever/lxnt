package dockerapi

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Docker 客户端会发送大量默认字段。只接受镜像原始命令和空的宿主配置。
type createRequest struct {
	Env                               []string // 客户端显式传入的来宾环境
	Image                             string
	Labels                            map[string]string
	AttachStdout, AttachStderr        bool
	AttachStdin, OpenStdin, StdinOnce bool
	ExposedPorts                      map[string]struct{}
	containerDefaults
	HostConfig struct {
		ShmSize     int64 // 客户端请求的 /dev/shm 字节上限
		NetworkMode string
		AutoRemove  bool
		Binds       []string
		Mounts      []struct {
			Type     string // Docker 挂载类型
			Source   string // 客户端请求的源文件
			Target   string // 来宾内挂载位置
			ReadOnly bool   // 客户端是否要求只读
		}
		ExtraHosts   []string
		PortBindings map[string][]struct{ HostIP, HostPort string }
		hostDefaults
	}
	NetworkingConfig struct {
		EndpointsConfig map[string]struct {
			Aliases []string
			endpointDefaults
		}
	}
}

type containerDefaults struct {
	Hostname, Domainname, User, WorkingDir string
	Tty                                    bool
	Volumes                                struct{}
	Cmd, Entrypoint, OnBuild               *struct{}
}

var envName = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

func (r *createRequest) environment(base []string, allowed map[string]bool) ([]string, error) {
	if len(r.Env) == 0 {
		return base, nil
	}
	seen := make(map[string]bool, len(r.Env))
	for _, item := range r.Env {
		key, _, ok := strings.Cut(item, "=")
		if !ok || !allowed[key] || seen[key] || strings.ContainsRune(item, 0) {
			return nil, fmt.Errorf("expected distinct authorized guest environment assignments")
		}
		seen[key] = true
	}
	for _, item := range base {
		if key, _, _ := strings.Cut(item, "="); seen[key] {
			return nil, fmt.Errorf("cannot replace an image environment variable")
		}
	}
	return slices.Concat(base, r.Env), nil
}

type hostDefaults struct {
	ContainerIDFile, VolumeDriver, CgroupnsMode, IpcMode, Cgroup, PidMode string
	UTSMode, UsernsMode, Isolation, CgroupParent, CpusetCpus, CpusetMems  string
	Privileged, PublishAllPorts, ReadonlyRootfs, OomKillDisable           bool
	ConsoleSize                                                           [2]int
	LogConfig                                                             struct {
		Type   string
		Config struct{}
	}
	RestartPolicy struct {
		Name              string
		MaximumRetryCount int
	}
	MaskedPaths, ReadonlyPaths                                                                                                    *struct{}
	VolumesFrom, CapAdd, CapDrop, GroupAdd, Links, SecurityOpt                                                                    emptyList
	Dns, DnsOptions, DnsSearch, Devices, DeviceCgroupRules, DeviceRequests, Ulimits                                               emptyList
	BlkioWeightDevice, BlkioDeviceReadBps, BlkioDeviceWriteBps, BlkioDeviceReadIOps, BlkioDeviceWriteIOps                         emptyList
	MemorySwappiness, PidsLimit                                                                                                   *int64
	OomScoreAdj, CpuShares, Memory, NanoCpus, BlkioWeight, CpuPeriod, CpuQuota                                                    int64
	CpuRealtimePeriod, CpuRealtimeRuntime, MemoryReservation, MemorySwap, CpuCount, CpuPercent, IOMaximumIOps, IOMaximumBandwidth int64
}

// Docker CLI 对部分未配置的选项发送空数组，Compose 则发送 null。
type emptyList struct{}

func (*emptyList) UnmarshalJSON(data []byte) error {
	var items []json.RawMessage
	if err := json.Unmarshal(data, &items); err != nil || len(items) != 0 {
		return fmt.Errorf("expected an empty list")
	}
	return nil
}

type endpointDefaults struct {
	IPAMConfig, Links, DriverOpts, DNSNames                                               *struct{}
	MacAddress, NetworkID, EndpointID, Gateway, IPAddress, IPv6Gateway, GlobalIPv6Address string
	GwPriority, IPPrefixLen, GlobalIPv6PrefixLen                                          int
}

func (r *createRequest) supported(pulled bool) bool {
	h := r.HostConfig
	endpoints := r.NetworkingConfig.EndpointsConfig
	ep, ok := endpoints[h.NetworkMode]
	if h.MemorySwappiness != nil && *h.MemorySwappiness == -1 {
		h.MemorySwappiness = nil
	}
	if h.PidsLimit != nil && *h.PidsLimit == 0 {
		h.PidsLimit = nil
	}
	if h.RestartPolicy.Name == "no" || h.RestartPolicy.Name == "always" && pulled && !h.AutoRemove && !r.OpenStdin {
		h.RestartPolicy.Name = ""
	}
	if h.NetworkMode != "" && len(endpoints) == 0 {
		ok = true
	}
	if !ok || len(endpoints) > 1 || r.containerDefaults != (containerDefaults{}) ||
		r.AttachStdin != r.OpenStdin || r.StdinOnce != r.OpenStdin ||
		h.NetworkMode == "default" && len(ep.Aliases) != 0 ||
		h.hostDefaults != (hostDefaults{}) || len(h.ExtraHosts) != 0 ||
		ep.endpointDefaults != (endpointDefaults{}) {
		return false
	}
	for _, alias := range ep.Aliases {
		if !networkName.MatchString(alias) {
			return false
		}
	}
	return true
}

// 允许一个显式的 IPv4 回环映射，本地预载会话继续由系统分配端口。
func (r *createRequest) publishedPort(allowFixed, loopbackDefault bool) (uint16, uint16, bool) {
	bindings := r.HostConfig.PortBindings
	if len(r.ExposedPorts) == 0 && len(bindings) == 0 {
		return 0, 0, true
	}
	if len(r.ExposedPorts) != 1 || len(bindings) != 1 {
		return 0, 0, false
	}
	for key := range r.ExposedPorts {
		entries := bindings[key]
		if len(entries) != 1 || entries[0].HostIP != "127.0.0.1" && !(loopbackDefault && entries[0].HostIP == "") {
			return 0, 0, false
		}
		var host uint64
		if value := entries[0].HostPort; value != "" {
			var err error
			host, err = strconv.ParseUint(value, 10, 16)
			if err != nil || host != 0 && !allowFixed {
				return 0, 0, false
			}
		}
		port, tcp := strings.CutSuffix(key, "/tcp")
		n, err := strconv.ParseUint(port, 10, 16)
		return uint16(n), uint16(host), tcp && err == nil && n > 0
	}
	return 0, 0, false
}
