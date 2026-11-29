package engine

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// Entradas are the Ziv's local doors to blocked boxes. A box on an internal
// network publishes no port; for each one the Ziv listens on 127.0.0.1 and
// carries every connection through the porteiro's way in (CONNECT with the
// token), so the gateway keeps talking to 127.0.0.1:<port> as before.
type Entradas struct {
	Addr  string                 // the porteiro's way in, 127.0.0.1:3130
	Token func() (string, error) // the secret the porteiro checks

	mu    sync.Mutex
	doors map[string]*door
}

type door struct {
	l      net.Listener
	target string
}

// Port is the local port that leads to ip:port of the box id; the same box
// keeps its door while the target does not change.
func (e *Entradas) Port(ctx context.Context, id, ip string, port int) (int, error) {
	target := net.JoinHostPort(ip, strconv.Itoa(port))
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.doors == nil {
		e.doors = map[string]*door{}
	}
	if d, ok := e.doors[id]; ok {
		if d.target == target {
			return d.l.Addr().(*net.TCPAddr).Port, nil
		}
		d.l.Close()
		delete(e.doors, id)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	e.doors[id] = &door{l: l, target: target}
	go e.serve(l, target)
	return l.Addr().(*net.TCPAddr).Port, nil
}

func (e *Entradas) serve(l net.Listener, target string) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go e.carry(c, target)
	}
}

func (e *Entradas) carry(c net.Conn, target string) {
	defer c.Close()
	tok, err := e.Token()
	if err != nil {
		return
	}
	up, err := net.DialTimeout("tcp", e.Addr, 10*time.Second)
	if err != nil {
		return
	}
	defer up.Close()
	_ = up.SetDeadline(time.Now().Add(30 * time.Second))
	fmt.Fprintf(up, "CONNECT %s HTTP/1.1\r\nHost: %s\r\nX-Ziv-Token: %s\r\n\r\n", target, target, tok)
	br := bufio.NewReader(up)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != http.StatusOK {
		return
	}
	_ = up.SetDeadline(time.Time{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		io.Copy(up, c)
		if cw, ok := up.(interface{ CloseWrite() error }); ok {
			cw.CloseWrite()
		}
	}()
	io.Copy(c, br) // br holds what the porteiro sent after its reply
	c.Close()      // the box is done: end the caller's side too
	wg.Wait()
}

// Close shuts the door of box id (the box was removed).
func (e *Entradas) Close(id string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if d, ok := e.doors[id]; ok {
		d.l.Close()
		delete(e.doors, id)
	}
}

// CloseAll shuts every door.
func (e *Entradas) CloseAll() {
	e.mu.Lock()
	defer e.mu.Unlock()
	for id, d := range e.doors {
		d.l.Close()
		delete(e.doors, id)
	}
}
