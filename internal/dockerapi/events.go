package dockerapi

import (
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Sanjeever/lxnt/internal/service"
)

type eventActor struct {
	ID         string
	Attributes map[string]string
}

type event struct {
	Status       string `json:"status,omitempty"`
	ID           string `json:"id,omitempty"`
	From         string `json:"from,omitempty"`
	Type, Action string
	Actor        eventActor
	Scope        string `json:"scope"`
	Time         int64  `json:"time"`
	TimeNano     int64  `json:"timeNano"`
}

// 会话锁保护环形缓冲区和通知通道。每个读者独立跟踪位置，写响应时释放锁。
type eventLog struct {
	entries [256]event
	next    uint64
	changed chan struct{}
}

func (l *eventLog) publish(e event) {
	now := time.Now()
	e.Scope, e.Time, e.TimeNano = "local", now.Unix(), now.UnixNano()
	l.entries[l.next%uint64(len(l.entries))] = e
	l.next++
	if l.changed != nil {
		close(l.changed)
		l.changed = nil
	}
}

func (s *session) networkEvent(action string) {
	n := s.current
	s.history.publish(event{Type: "network", Action: action, Actor: eventActor{n.ID, map[string]string{
		"name": n.Name, "type": n.Driver,
	}}})
}

func (s *session) containerEvent(c *managed, action string, code *uint8) {
	attrs := make(map[string]string, len(c.state.Labels)+3)
	maps.Copy(attrs, c.state.Labels)
	attrs["name"], attrs["image"] = c.name, c.state.Digest
	if code != nil {
		attrs["exitCode"] = strconv.Itoa(int(*code))
	}
	s.history.publish(event{
		Type: "container", Action: action, Actor: eventActor{c.state.ID, attrs},
		Status: action, ID: c.state.ID, From: c.state.Digest,
	})
}

// 执行结束、停止和移除可能同时观察到退出。会话锁保证 die 只发一次且先于 destroy。
func (s *session) reportExit(c *managed, state service.State) {
	if c.exited == nil {
		return
	}
	_, code := outcome(state)
	s.containerEvent(c, "die", code)
	close(c.exited)
	c.exited = nil
}

type eventOptions struct {
	since, until time.Time
	filters      map[string]map[string]bool
}

func eventTime(value string) (time.Time, bool) {
	sec, fraction, point := strings.Cut(value, ".")
	seconds, err := strconv.ParseUint(sec, 10, 63)
	if err != nil || len(fraction) > 9 || point && fraction == "" {
		return time.Time{}, false
	}
	nanos, err := strconv.ParseUint(fraction+strings.Repeat("0", 9-len(fraction)), 10, 32)
	t := time.Unix(int64(seconds), int64(nanos))
	return t, err == nil && time.Unix(0, t.UnixNano()).Equal(t)
}

// Docker CLI 使用布尔映射，Python SDK 使用字符串数组。一次请求须采用同一种格式。
func eventFilters(data []byte) (map[string]map[string]bool, bool) {
	var filters map[string]map[string]bool
	if json.Unmarshal(data, &filters) != nil {
		var lists map[string][]*string
		if json.Unmarshal(data, &lists) != nil {
			return nil, false
		}
		filters = make(map[string]map[string]bool, len(lists))
		for name, values := range lists {
			if values == nil {
				return nil, false
			}
			flags := make(map[string]bool, len(values))
			for _, value := range values {
				if value == nil {
					return nil, false
				}
				flags[*value] = true
			}
			filters[name] = flags
		}
	}
	for name, flags := range filters {
		if flags == nil || name != "type" && name != "event" && name != "label" {
			return nil, false
		}
		for _, set := range flags {
			if !set {
				return nil, false
			}
		}
	}
	return filters, filters != nil
}

func parseEvents(raw string) (eventOptions, bool) {
	var opts eventOptions
	q, err := url.ParseQuery(raw)
	if err != nil {
		return opts, false
	}
	for key, values := range q {
		if len(values) != 1 {
			return opts, false
		}
		switch key {
		case "since", "until":
			t, ok := eventTime(values[0])
			if !ok {
				return opts, false
			}
			if key == "since" {
				opts.since = t
			} else {
				opts.until = t
			}
		case "filters":
			var ok bool
			opts.filters, ok = eventFilters([]byte(values[0]))
			if !ok {
				return opts, false
			}
		default:
			return opts, false
		}
	}
	return opts, opts.until.IsZero() || !opts.until.Before(opts.since)
}

func (o eventOptions) matches(e event) bool {
	types, actions := o.filters["type"], o.filters["event"]
	return (len(types) == 0 || types[e.Type]) && (len(actions) == 0 || actions[e.Action]) &&
		matches(e.Actor.Attributes, o.filters["label"]) &&
		(o.since.IsZero() || e.TimeNano >= o.since.UnixNano())
}

func (s *session) events(w http.ResponseWriter, r *http.Request) {
	opts, ok := parseEvents(r.URL.RawQuery)
	if !ok || r.Method != http.MethodGet || r.ContentLength != 0 {
		failure(w, http.StatusBadRequest, "unsupported event query")
		return
	}
	l := &s.history
	const size = uint64(len(l.entries))
	s.mu.Lock()
	pos := l.next
	if !opts.since.IsZero() || !opts.until.IsZero() {
		pos -= min(pos, size)
	}
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	ctrl := http.NewResponseController(w)
	if ctrl.Flush() != nil {
		return
	}
	var timeout <-chan time.Time
	if !opts.until.IsZero() {
		timer := time.NewTimer(time.Until(opts.until))
		defer timer.Stop()
		timeout = timer.C
	}
	enc := json.NewEncoder(w)
	for {
		if r.Context().Err() != nil {
			return
		}
		s.mu.Lock()
		if l.next-pos > size {
			s.mu.Unlock()
			// 读者落后超过整个缓冲区，断开连接以免报告不完整的事件流。
			panic(http.ErrAbortHandler)
		}
		if pos < l.next {
			e := l.entries[pos%size]
			pos++
			s.mu.Unlock()
			if !opts.until.IsZero() && e.TimeNano > opts.until.UnixNano() {
				return
			}
			if opts.matches(e) {
				if ctrl.SetWriteDeadline(time.Now().Add(10*time.Second)) != nil || enc.Encode(e) != nil || ctrl.Flush() != nil {
					return
				}
			}
			continue
		}
		if l.changed == nil {
			l.changed = make(chan struct{})
		}
		changed := l.changed
		s.mu.Unlock()
		// 空闲订阅可能长于服务器对普通响应的写入时限。
		if ctrl.SetWriteDeadline(time.Time{}) != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-timeout:
			ctrl.SetWriteDeadline(time.Now().Add(10 * time.Second))
			return
		case <-changed:
		}
	}
}
