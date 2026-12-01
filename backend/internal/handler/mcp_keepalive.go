package handler

import (
	"net/http"
	"strings"
	"sync"
	"time"
)

// mcpKeepaliveEvery is how often an idle MCP event stream gets a comment.
// Claude Code drops a stream that stays quiet for about 5 minutes, and with it
// any tool call still waiting, such as a plan box the person has not answered
// yet (2026-12-01).
var mcpKeepaliveEvery = 25 * time.Second

// sseKeepalive writes an SSE comment (": keepalive") every interval on
// responses that are event streams, while the handler runs. Clients ignore
// comments (SSE spec), so unlike MCP pings it needs no answer and can't
// close a session. Other responses pass untouched.
func sseKeepalive(next http.Handler, every time.Duration) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kw := &keepaliveWriter{ResponseWriter: w, every: every, stop: make(chan struct{})}
		defer kw.close()
		next.ServeHTTP(kw, r)
	})
}

// keepaliveWriter serializes the handler's writes with the comments: the SDK
// writes each event in one Write, so a comment never lands inside one.
type keepaliveWriter struct {
	http.ResponseWriter
	every   time.Duration
	mu      sync.Mutex
	started bool
	closed  bool
	stop    chan struct{}
	done    chan struct{}
}

func (k *keepaliveWriter) WriteHeader(code int) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.ResponseWriter.WriteHeader(code)
	k.startLocked()
}

func (k *keepaliveWriter) Write(b []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.startLocked()
	return k.ResponseWriter.Write(b)
}

func (k *keepaliveWriter) Flush() {
	k.mu.Lock()
	defer k.mu.Unlock()
	_ = http.NewResponseController(k.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach the real writer.
func (k *keepaliveWriter) Unwrap() http.ResponseWriter { return k.ResponseWriter }

// startLocked starts the ticker once, when the response is an event stream.
func (k *keepaliveWriter) startLocked() {
	if k.started || k.closed {
		return
	}
	k.started = true
	if !strings.HasPrefix(k.Header().Get("Content-Type"), "text/event-stream") {
		return
	}
	k.done = make(chan struct{})
	go k.loop()
}

func (k *keepaliveWriter) loop() {
	defer close(k.done)
	t := time.NewTicker(k.every)
	defer t.Stop()
	for {
		select {
		case <-k.stop:
			return
		case <-t.C:
			k.mu.Lock()
			if k.closed {
				k.mu.Unlock()
				return
			}
			_, err := k.ResponseWriter.Write([]byte(": keepalive\n\n"))
			if err == nil {
				_ = http.NewResponseController(k.ResponseWriter).Flush()
			}
			k.mu.Unlock()
			if err != nil {
				return
			}
		}
	}
}

// close stops the comments before the handler's writer goes away.
func (k *keepaliveWriter) close() {
	k.mu.Lock()
	k.closed = true
	done := k.done
	k.mu.Unlock()
	close(k.stop)
	if done != nil {
		<-done
	}
}
