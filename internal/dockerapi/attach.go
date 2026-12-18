package dockerapi

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Sanjeever/lxnt/internal/service"
)

type attachment struct {
	conn    net.Conn                // 升级后的双向连接
	input   io.Reader               // 包括 HTTP 解析器已缓冲的输入
	started chan *service.Execution // 启动后交给输出订阅者，启动前移除时关闭
}

func (s *session) attachContainer(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil || len(q) < 3 || len(q) > 4 || q.Get("stream") != "1" || len(q) == 4 && q.Get("stdin") != "1" ||
		q.Get("stdout") != "1" || q.Get("stderr") != "1" || r.ContentLength != 0 ||
		!strings.EqualFold(r.Header.Get("Upgrade"), "tcp") || !strings.EqualFold(r.Header.Get("Connection"), "upgrade") {
		failure(w, http.StatusBadRequest, "expected a non-TTY stream upgrade for stdout and stderr")
		return
	}
	for _, values := range q {
		if len(values) != 1 {
			failure(w, http.StatusBadRequest, "duplicate attach option")
			return
		}
	}
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	if c.openStdin != q.Has("stdin") || c.run != nil || c.attached != nil {
		s.mu.Unlock()
		failure(w, http.StatusConflict, "expected an unattached container with matching stdin")
		return
	}
	conn, rw, err := http.NewResponseController(w).Hijack()
	if err != nil {
		s.mu.Unlock()
		failure(w, http.StatusInternalServerError, "cannot upgrade container stream")
		return
	}
	a := &attachment{conn, rw.Reader, make(chan *service.Execution, 1)}
	c.attached = a
	s.mu.Unlock()
	defer conn.Close()
	defer func() {
		s.mu.Lock()
		c.attached = nil
		s.mu.Unlock()
	}()
	deadline := time.Now().Add(30 * time.Second)
	if conn.SetDeadline(deadline) != nil {
		return
	}
	if _, err := fmt.Fprint(conn, "HTTP/1.1 101 UPGRADED\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Type: application/vnd.docker.multiplexed-stream\r\n\r\n"); err != nil {
		return
	}
	// net/http 在输入 EOF 时可能取消请求。半关闭后仍需投递来宾输出。
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	select {
	case <-ctx.Done():
	case run := <-a.started:
		if run == nil {
			return
		}
		// 从日志起点读取，短命令可能已在订阅前退出并自动移除。
		started := false
		if err := run.SubscribeLogs(false)(ctx, logFrame{conn, 1, &started, nil}, logFrame{conn, 2, &started, nil}); err != nil {
			return
		}
		// 来宾可能未读完 stdin 就退出。清空已发送的输入，避免关闭时复位连接。
		if c.openStdin && conn.SetReadDeadline(time.Now().Add(100*time.Millisecond)) == nil {
			io.Copy(io.Discard, a.input)
		}
	}
}
