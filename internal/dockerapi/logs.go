package dockerapi

import (
	"encoding/binary"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/Sanjeever/lxnt/internal/service"
)

// Docker 非终端日志使用 8 字节帧头。流编号 1 和 2 分别对应标准输出和标准错误。
type logFrame struct {
	dst     http.ResponseWriter
	stream  byte
	started *bool
	live    *http.ResponseController
}

func (f logFrame) Write(data []byte) (int, error) {
	if f.live != nil {
		if err := f.live.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return 0, err
		}
	}
	header := [8]byte{f.stream}
	binary.BigEndian.PutUint32(header[4:], uint32(len(data)))
	*f.started = true
	if _, err := f.dst.Write(header[:]); err != nil {
		return 0, err
	}
	n, err := f.dst.Write(data)
	if err == nil && f.live != nil {
		if err = f.live.Flush(); err == nil {
			err = f.live.SetWriteDeadline(time.Time{})
		}
	}
	return n, err
}

func (c container) logs(w http.ResponseWriter, r *http.Request) {
	s, ok := c.lookup(w, r)
	if !ok {
		return
	}
	writeLogs(w, r, func(out, errout io.Writer) error {
		return s.Logs(c.path, out, errout)
	}, nil)
}

func writeLogs(w http.ResponseWriter, r *http.Request, send func(io.Writer, io.Writer) error,
	subscribe func(bool) service.LogFollower) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !supportedLogs(query) || r.Method != http.MethodGet || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "expected stdout=1 or stderr=1 and tail=all or tail=0")
		return
	}
	var live *http.ResponseController
	newOnly := query.Get("tail") == "0"
	if query.Get("follow") == "1" {
		if subscribe == nil {
			failure(w, http.StatusBadRequest, "follow requires an image session")
			return
		}
		live = http.NewResponseController(w)
	}
	w.Header().Set("Content-Type", "application/vnd.docker.multiplexed-stream")
	started := false
	var out, errout io.Writer
	if query.Get("stdout") == "1" {
		out = logFrame{w, 1, &started, live}
	}
	if query.Get("stderr") == "1" {
		errout = logFrame{w, 2, &started, live}
	}
	if live != nil {
		follow := subscribe(newOnly)
		// 即使来宾还没有输出也先确认订阅，空闲期间取消普通响应的写入时限。
		if live.Flush() != nil || live.SetWriteDeadline(time.Time{}) != nil {
			panic(http.ErrAbortHandler)
		}
		if err := follow(r.Context(), out, errout); err != nil {
			panic(http.ErrAbortHandler)
		}
		live.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return
	}
	if newOnly {
		return
	}
	if err := send(out, errout); err != nil {
		if started {
			panic(http.ErrAbortHandler)
		}
		failure(w, http.StatusInternalServerError, "cannot read service logs")
	}
}

func supportedLogs(query url.Values) bool {
	for option, values := range query {
		if len(values) != 1 {
			return false
		}
		switch option {
		case "stdout", "stderr", "follow":
			if values[0] != "1" && values[0] != "0" {
				return false
			}
		case "timestamps":
			if values[0] != "0" {
				return false
			}
		case "tail":
			if values[0] != "all" && values[0] != "0" {
				return false
			}
		default:
			return false
		}
	}
	return query.Get("stdout") == "1" || query.Get("stderr") == "1"
}
