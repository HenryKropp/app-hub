package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/shared/porteiro"
)

// echo answers each connection with what it receives.
func echo(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() { defer c.Close(); io.Copy(c, c) }()
		}
	}()
	return l.Addr().String()
}

type harness struct {
	dir              string
	proxy, db, entry string
	cancel           context.CancelFunc
}

func listen(t *testing.T) net.Listener {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func start(t *testing.T, subnet, dbTarget string) *harness {
	t.Helper()
	dir := t.TempDir()
	if err := porteiro.WriteRules(dir, "ziv-apps-1", porteiro.RulesFile{AppID: 1, Subnet: subnet, Block: true, Allowed: []string{"a.com"}}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "token"), []byte("segredo-do-ziv\n"), 0o600)
	lp, ld, le := listen(t), listen(t), listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	cfg := config{Dir: dir, DBTarget: dbTarget, TokenFile: filepath.Join(dir, "token"), Reload: 30 * time.Millisecond}
	go serve(ctx, cfg, lp, ld, le)
	t.Cleanup(func() { cancel(); time.Sleep(50 * time.Millisecond) }) // let the last log line land
	time.Sleep(50 * time.Millisecond)                                 // first load
	return &harness{dir: dir, proxy: lp.Addr().String(), db: ld.Addr().String(), entry: le.Addr().String(), cancel: cancel}
}

func connect(t *testing.T, addr, target, token string) (net.Conn, int) {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	c.SetDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(c, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n", target, target)
	if token != "" {
		fmt.Fprintf(c, "X-Ziv-Token: %s\r\n", token)
	}
	io.WriteString(c, "\r\n")
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil {
		c.Close()
		return nil, 0
	}
	return &bufConn{Conn: c, r: br}, resp.StatusCode
}

type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (b *bufConn) Read(p []byte) (int, error) { return b.r.Read(p) }

func roundTrip(t *testing.T, c net.Conn) {
	t.Helper()
	io.WriteString(c, "ola")
	b := make([]byte, 3)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "ola" {
		t.Fatalf("tunnel: %q %v", b, err)
	}
}

func TestProxyUnknownSourceClosed(t *testing.T) {
	h := start(t, "10.0.0.0/8", echo(t)) // 127.0.0.1 is in no app network
	if _, code := connect(t, h.proxy, "a.com:443", ""); code != 0 {
		t.Fatalf("unknown source got %d", code)
	}
}

func TestProxyDecidesAndLogs(t *testing.T) {
	h := start(t, "127.0.0.0/8", echo(t))
	if _, code := connect(t, h.proxy, "b.com:443", ""); code != 403 {
		t.Fatalf("not listed got %d", code)
	}
	r := &porteiro.LogReader{Dir: h.dir, State: filepath.Join(h.dir, "estado.json")}
	var got string
	for i := 0; i < 100 && got == ""; i++ {
		es, _ := r.Next()
		for _, e := range es {
			got = e.Scope + " " + e.Host + " " + string(e.Decision)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got != "ziv-apps-1 b.com barrado_fora_da_lista" {
		t.Fatalf("log %q", got)
	}
}

func TestProxyRefusesMetadataName(t *testing.T) {
	h := start(t, "127.0.0.0/8", echo(t))
	exec := func() {
		porteiro.WriteRules(h.dir, "ziv-apps-1", porteiro.RulesFile{AppID: 1, Subnet: "127.0.0.0/8", Allowed: []string{"metadata.google.internal"}})
	}
	exec()
	time.Sleep(80 * time.Millisecond)
	if _, code := connect(t, h.proxy, "metadata.google.internal:80", ""); code != 403 {
		t.Fatalf("metadata got %d", code)
	}
}

func TestDBRelay(t *testing.T) {
	h := start(t, "127.0.0.0/8", echo(t))
	c, err := net.Dial("tcp", h.db)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(3 * time.Second))
	roundTrip(t, c)
}

func TestDBRelayUnknownSource(t *testing.T) {
	h := start(t, "10.0.0.0/8", echo(t))
	c, err := net.Dial("tcp", h.db)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * time.Second))
	io.WriteString(c, "ola")
	if n, _ := c.Read(make([]byte, 3)); n != 0 {
		t.Fatal("unknown source reached the database")
	}
}

func TestEntry(t *testing.T) {
	target := echo(t)
	h := start(t, "127.0.0.1/32", target) // the box network: 127.0.0.1 is in it, 127.0.0.2 is not
	_, port, _ := net.SplitHostPort(target)
	if _, code := connect(t, h.entry, "127.0.0.1:"+port, ""); code != 403 {
		t.Fatalf("no token %d", code)
	}
	if _, code := connect(t, h.entry, "127.0.0.1:"+port, "errado"); code != 403 {
		t.Fatalf("wrong token %d", code)
	}
	if _, code := connect(t, h.entry, "127.0.0.2:"+port, "segredo-do-ziv"); code != 403 {
		t.Fatalf("unknown ip %d", code)
	}
	c, code := connect(t, h.entry, "127.0.0.1:"+port, "segredo-do-ziv")
	if code != 200 {
		t.Fatalf("right token %d", code)
	}
	defer c.Close()
	roundTrip(t, c)
}

func TestNewRuleAfterReload(t *testing.T) {
	h := start(t, "10.0.0.0/8", echo(t))
	if _, code := connect(t, h.proxy, "a.com:443", ""); code != 0 {
		t.Fatalf("before %d", code)
	}
	porteiro.WriteRules(h.dir, "ziv-apps-2", porteiro.RulesFile{AppID: 2, Subnet: "127.0.0.0/8", Block: true})
	time.Sleep(100 * time.Millisecond)
	if _, code := connect(t, h.proxy, "zzz.com:443", ""); code != 403 {
		t.Fatalf("after reload %d", code)
	}
}

// One app holding many open connections cannot exhaust the porteiro that
// every company shares: past the cap per source, new ones close at once,
// on the proxy and the database relay alike (review I-6).
func TestCapPerSource(t *testing.T) {
	dir := t.TempDir()
	if err := porteiro.WriteRules(dir, "ziv-apps-1", porteiro.RulesFile{AppID: 1, Subnet: "127.0.0.1/32", Block: true}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "token"), []byte("segredo-do-ziv\n"), 0o600)
	db, _ := net.Listen("tcp", "127.0.0.1:0")
	defer db.Close()
	go func() {
		for {
			c, err := db.Accept()
			if err != nil {
				return
			}
			defer c.Close()
		}
	}()
	lp, ld, le := listen(t), listen(t), listen(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go serve(ctx, config{Dir: dir, DBTarget: db.Addr().String(), TokenFile: filepath.Join(dir, "token"), Reload: 30 * time.Millisecond, MaxPerSource: 3}, lp, ld, le)
	time.Sleep(50 * time.Millisecond)

	var held []net.Conn
	defer func() {
		for _, c := range held {
			c.Close()
		}
	}()
	for _, a := range []string{lp.Addr().String(), lp.Addr().String(), ld.Addr().String()} {
		c, err := net.Dial("tcp", a)
		if err != nil {
			t.Fatal(err)
		}
		held = append(held, c)
	}
	time.Sleep(50 * time.Millisecond)
	for _, a := range []string{lp.Addr().String(), ld.Addr().String()} {
		c, err := net.Dial("tcp", a)
		if err != nil {
			t.Fatal(err)
		}
		c.SetReadDeadline(time.Now().Add(time.Second))
		_, err = c.Read(make([]byte, 1))
		c.Close()
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			t.Fatalf("%s: connection past the cap stayed open", a)
		}
	}
	// Closing one frees a place.
	held[0].Close()
	held = held[1:]
	time.Sleep(50 * time.Millisecond)
	c, err := net.Dial("tcp", lp.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("unexpected data")
	} else if ne, ok := err.(net.Error); !ok || !ne.Timeout() {
		t.Fatalf("freed place still refused: %v", err)
	}
}
