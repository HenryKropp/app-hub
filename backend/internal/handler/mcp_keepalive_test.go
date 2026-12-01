package handler

import (
	"bufio"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// An idle SSE stream gets ": keepalive" comments, so a client that drops
// streams quiet for 5 minutes (Claude Code) keeps the MCP connection while a
// plan box waits for the person.
func TestSSEKeepaliveWritesCommentsOnIdleStream(t *testing.T) {
	release := make(chan struct{})
	h := sseKeepalive(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("event: message\ndata: {}\n\n"))
		http.NewResponseController(w).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}), 20*time.Millisecond)
	srv := httptest.NewServer(h)
	defer srv.Close()
	defer close(release)

	resp, err := http.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	var lines []string
	deadline := time.After(2 * time.Second)
	got := make(chan string)
	go func() {
		for sc.Scan() {
			got <- sc.Text()
		}
		close(got)
	}()
	keepalives := 0
	for keepalives < 2 {
		select {
		case l, ok := <-got:
			if !ok {
				t.Fatalf("stream ended early; lines %q", lines)
			}
			lines = append(lines, l)
			if l == ": keepalive" {
				keepalives++
			}
		case <-deadline:
			t.Fatalf("no keepalive comments; lines %q", lines)
		}
	}
	if lines[0] != "event: message" || lines[1] != "data: {}" {
		t.Fatalf("the event must come whole and first, got %q", lines)
	}
}

// A JSON answer is never touched.
func TestSSEKeepaliveLeavesJSONAlone(t *testing.T) {
	h := sseKeepalive(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		time.Sleep(60 * time.Millisecond)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}), 10*time.Millisecond)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/", nil))
	body, _ := io.ReadAll(rec.Body)
	if string(body) != `{"ok":true}` {
		t.Fatalf("body = %q", body)
	}
}

// Nothing is written after the handler returns (the writer is gone then).
func TestSSEKeepaliveStopsWithHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	h := sseKeepalive(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		time.Sleep(35 * time.Millisecond)
	}), 10*time.Millisecond)
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	n := strings.Count(rec.Body.String(), ": keepalive")
	time.Sleep(50 * time.Millisecond)
	if after := strings.Count(rec.Body.String(), ": keepalive"); after != n {
		t.Fatalf("wrote %d keepalives after the handler returned", after-n)
	}
	if n == 0 {
		t.Fatal("expected keepalives while the handler ran")
	}
}
