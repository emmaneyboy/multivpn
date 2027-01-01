package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

type logEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

type logRing struct {
	mu      sync.Mutex
	entries []logEntry
	max     int
}

func newLogRing(max int) *logRing {
	if max <= 0 {
		max = 128
	}
	return &logRing{max: max, entries: make([]logEntry, 0, max)}
}

func (r *logRing) add(level, msg string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(msg) > 1024 {
		msg = msg[:1024] + "..."
	}
	if len(r.entries) >= r.max {
		copy(r.entries, r.entries[1:])
		r.entries = r.entries[:len(r.entries)-1]
	}
	r.entries = append(r.entries, logEntry{
		Time:    time.Now().Format(time.RFC3339Nano),
		Level:   level,
		Message: msg,
	})
}

func (r *logRing) clear() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.entries = r.entries[:0]
}

func (r *logRing) text() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var b strings.Builder
	for i, e := range r.entries {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "%s [%s] %s", e.Time, e.Level, e.Message)
	}
	return b.String()
}

func (r *logRing) json() string {
	r.mu.Lock()
	cp := append([]logEntry(nil), r.entries...)
	r.mu.Unlock()
	if cp == nil {
		cp = []logEntry{}
	}
	b, err := json.Marshal(cp)
	if err != nil {
		return "[]"
	}
	return string(b)
}
