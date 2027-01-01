package api

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseResolvers(t *testing.T) {
	got := ParseResolvers(" 8.8.8.8 , 1.1.1.1\nhttps://dns.example/dns-query;tls://dns.example\r\n")
	want := []string{"8.8.8.8", "1.1.1.1", "https://dns.example/dns-query", "tls://dns.example"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
	if got := ParseResolvers(" , ; \n"); len(got) != 0 {
		t.Fatalf("empty input yielded %v", got)
	}
}

func TestHandleValidation(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("empty options should fail")
	}
	h, err := NewHandle()
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Configure("", "", "", 0, 0, false, 0); err == nil {
		t.Fatal("empty configure should fail")
	}
	if err := h.Configure("t.example", "nothex", "8.8.8.8", 4, 0, false, 0); err == nil {
		t.Fatal("invalid key should fail")
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "", 4, 0, false, 0); err == nil {
		t.Fatal("missing resolver should fail")
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 4, -1, false, 0); err == nil {
		t.Fatal("negative interval should fail")
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 4, 0, false, 0); err != nil {
		t.Fatalf("valid configure: %v", err)
	}
	if err := h.Start(); err == nil {
		t.Fatal("Start with zero public key should fail")
	}
	if _, err := h.StartLocalListener(""); err == nil {
		t.Fatal("listener should require connected tunnel")
	}
	if err := h.AddResolver("ftp://invalid"); err == nil {
		t.Fatal("invalid resolver should be rejected")
	}
	if err := h.AddResolver("https://dns.example/dns-query"); err != nil {
		t.Fatalf("valid add resolver: %v", err)
	}
	if !h.RemoveResolver("https://dns.example/dns-query") {
		t.Fatal("remove resolver should succeed")
	}
	if id, err := h.OpenStream(); err == nil || id != 0 {
		t.Fatalf("OpenStream without session = %d, %v", id, err)
	}
	if _, err := h.WriteStream(1, []byte("x")); err == nil {
		t.Fatal("WriteStream unknown id should fail")
	}
	if _, err := h.ReadStream(1, 10); err == nil {
		t.Fatal("ReadStream unknown id should fail")
	}
	if err := h.CloseStream(1); err != nil {
		t.Fatalf("CloseStream unknown id: %v", err)
	}
	_ = h.StatsJSON()
	if err := h.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 4, 0, false, 0); err == nil {
		t.Fatal("configure after Close should fail")
	}
	if err := h.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
}

func TestHandleStateAndLogs(t *testing.T) {
	h, err := NewHandle()
	if err != nil {
		t.Fatal(err)
	}
	var state map[string]interface{}
	if err := json.Unmarshal([]byte(h.State()), &state); err != nil {
		t.Fatal(err)
	}
	if state["state"] != "stopped" || state["configured"] != false {
		t.Fatalf("state=%s", h.State())
	}
	if err := h.Configure("t.example", strings.Repeat("00", 32), "8.8.8.8", 0, 0, false, 0); err != nil {
		t.Fatal(err)
	}
	h.log("info", "hello %s", "world")
	if !strings.Contains(h.Logs(), "hello world") {
		t.Fatalf("logs=%q", h.Logs())
	}
	var entries []map[string]string
	if err := json.Unmarshal([]byte(h.LogsJSON()), &entries); err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0]["level"] != "info" || entries[0]["message"] != "hello world" {
		t.Fatalf("entries=%v", entries)
	}
	h.ClearLogs()
	if h.Logs() != "" {
		t.Fatalf("logs not cleared: %q", h.Logs())
	}
	if h.LogsJSON() != "[]" {
		t.Fatalf("empty logs json=%s", h.LogsJSON())
	}
	// Log ring stays bounded and drops oldest entries.
	for i := 0; i < 400; i++ {
		h.log("info", "entry %d", i)
	}
	lines := strings.Split(h.Logs(), "\n")
	if len(lines) > 256 {
		t.Fatalf("log ring exceeded bound: %d lines", len(lines))
	}
	if !strings.Contains(lines[len(lines)-1], "entry 399") {
		t.Fatalf("last line=%q", lines[len(lines)-1])
	}
	_ = h.Close()
}

func TestHandleStatsJSONEmpty(t *testing.T) {
	h, _ := NewHandle()
	defer h.Close()
	var v map[string]interface{}
	if err := json.Unmarshal([]byte(h.StatsJSON()), &v); err != nil {
		t.Fatalf("StatsJSON invalid: %v", err)
	}
	if v["state"] != "stopped" {
		t.Fatalf("stats=%s", h.StatsJSON())
	}
	if h.ResolverHealthJSON() != `{"resolvers":null}` {
		t.Fatalf("health json=%s", h.ResolverHealthJSON())
	}
	if h.LogsJSON() != "[]" {
		t.Fatalf("logs json=%s", h.LogsJSON())
	}
	if h.ActiveLocalConns() != 0 {
		t.Fatal("expected zero local conns")
	}
}
