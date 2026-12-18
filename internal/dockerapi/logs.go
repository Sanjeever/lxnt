package dockerapi

import (
	"encoding/binary"
	"io"
	"net/http"
	"net/url"
)

// Docker 非终端日志使用 8 字节帧头。流编号 1 和 2 分别对应标准输出和标准错误。
type logFrame struct {
	dst     http.ResponseWriter
	stream  byte
	started *bool
}

func (f logFrame) Write(data []byte) (int, error) {
	header := [8]byte{f.stream}
	binary.BigEndian.PutUint32(header[4:], uint32(len(data)))
	*f.started = true
	if _, err := f.dst.Write(header[:]); err != nil {
		return 0, err
	}
	return f.dst.Write(data)
}

func (c container) logs(w http.ResponseWriter, r *http.Request) {
	s, ok := c.lookup(w, r)
	if !ok {
		return
	}
	writeLogs(w, r, func(out, errout io.Writer) error {
		return s.Logs(c.path, out, errout)
	})
}

func writeLogs(w http.ResponseWriter, r *http.Request, send func(io.Writer, io.Writer) error) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || !supportedLogs(query) {
		failure(w, http.StatusBadRequest, "expected stdout=1 or stderr=1 and tail=all")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.docker.multiplexed-stream")
	started := false
	var out, errout io.Writer
	if query.Get("stdout") == "1" {
		out = logFrame{w, 1, &started}
	}
	if query.Get("stderr") == "1" {
		errout = logFrame{w, 2, &started}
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
		case "stdout", "stderr":
			if values[0] != "1" && values[0] != "0" {
				return false
			}
		case "timestamps", "follow":
			if values[0] != "0" {
				return false
			}
		case "tail":
			if values[0] != "all" {
				return false
			}
		default:
			return false
		}
	}
	return query.Get("stdout") == "1" || query.Get("stderr") == "1"
}
