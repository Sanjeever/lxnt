package dockerapi

import (
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/Sanjeever/lxnt/internal/service"
)

func (s *session) waitContainer(w http.ResponseWriter, r *http.Request) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	condition := q.Get("condition")
	if err != nil || r.ContentLength != 0 || len(q) != 0 && (len(q) != 1 || len(q["condition"]) != 1) ||
		condition != "" && condition != "not-running" && condition != "next-exit" && condition != "removed" {
		failure(w, http.StatusBadRequest, "unsupported container wait options")
		return
	}
	s.mu.Lock()
	c := s.find(r.PathValue("id"))
	if c == nil {
		s.mu.Unlock()
		failure(w, http.StatusNotFound, "No such container: "+r.PathValue("id"))
		return
	}
	state := c.snapshot()
	exited := c.exited
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	switch condition {
	case "removed":
		exited = nil
	case "next-exit":
		// 会话不支持重启，已退出实例下一次状态变化只能是移除。
		if state.Status != "created" && state.Status != "running" {
			exited = nil
		}
	default:
		if state.Status != "running" {
			writeWait(w, state)
			return
		}
	}

	// 先确认订阅，再等待当前实例。名称复用后也不能转向新容器。
	ctrl := http.NewResponseController(w)
	if ctrl.Flush() != nil || ctrl.SetWriteDeadline(time.Time{}) != nil {
		return
	}
	select {
	case <-r.Context().Done():
		return
	case <-exited:
	case <-c.removed:
	}
	if ctrl.SetWriteDeadline(time.Now().Add(10*time.Second)) != nil {
		return
	}
	writeWait(w, c.snapshot())
}

func writeWait(w http.ResponseWriter, state service.State) {
	_, code := outcome(state)
	var status uint8
	if code != nil {
		status = *code
	}
	response := map[string]any{"StatusCode": status}
	if state.Error != "" {
		response["Error"] = map[string]string{"Message": state.Error}
	}
	json.NewEncoder(w).Encode(response)
}
