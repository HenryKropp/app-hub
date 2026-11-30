package egress

import (
	"bufio"
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu sync.Mutex
	e  []Entry
}

func (r *recorder) add(e Entry) { r.mu.Lock(); r.e = append(r.e, e); r.mu.Unlock() }
func (r *recorder) wait(t *testing.T, n int) []Entry {
	t.Helper()
	for i := 0; i < 200; i++ {
		r.mu.Lock()
		if len(r.e) >= n {
			out := append([]Entry(nil), r.e...)
			r.mu.Unlock()
			return out
		}
		r.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected %d entries", n)
	return nil
}

// fakeResolver sends every name to the given IP.
func fakeResolver(ip string) func(context.Context, string) ([]net.IP, error) {
	return func(context.Context, string) ([]net.IP, error) { return []net.IP{net.ParseIP(ip)}, nil }
}

func startProxy(t *testing.T, p *Proxy) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go p.Serve(l)
	t.Cleanup(func() { l.Close() })
	return l.Addr().String()
}

func rulesFor(r Rules) func(net.Addr) (string, Rules, bool) {
	return func(net.Addr) (string, Rules, bool) { return "rede-1", r, true }
}

func clientVia(proxyAddr string) *http.Client {
	u, _ := url.Parse("http://" + proxyAddr)
	return &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{Proxy: http.ProxyURL(u),
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}}
}

// target serves on 127.0.0.1; the request names "site.test" so the rules
// see a name, and the fake resolver maps it back to 127.0.0.1.
func siteURL(srv *httptest.Server, scheme string) string {
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(strings.TrimPrefix(srv.URL, "https://"), "http://"))
	return scheme + "://site.test:" + port + "/"
}

func TestConnectAllowedCountsBytes(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		w.Write([]byte("ola mundo"))
	}))
	defer srv.Close()
	rec := &recorder{}
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{Allowed: []string{"site.test"}, Block: true}), Record: rec.add, Resolver: fakeResolver("127.0.0.1")})
	resp, err := clientVia(addr).Post(siteURL(srv, "https"), "text/plain", strings.NewReader(strings.Repeat("x", 5000)))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "ola mundo" {
		t.Fatalf("body %q", b)
	}
	e := rec.wait(t, 1)[0]
	if e.Decision != Passed || e.Host != "site.test" || e.Scope != "rede-1" || e.BytesOut < 5000 || e.BytesIn == 0 || e.Port == 0 || e.End.Before(e.Start) {
		t.Fatalf("entry %+v", e)
	}
}

func TestConnectForbidden403(t *testing.T) {
	rec := &recorder{}
	dialed := false
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{Forbidden: []string{"wetransfer.com"}}), Record: rec.add,
		Resolver: func(context.Context, string) ([]net.IP, error) { dialed = true; return nil, fmt.Errorf("no") }})
	_, err := clientVia(addr).Get("https://www.wetransfer.com/")
	if err == nil || !strings.Contains(err.Error(), "Forbidden") {
		t.Fatalf("err %v", err)
	}
	if e := rec.wait(t, 1)[0]; e.Decision != Forbidden || e.Host != "www.wetransfer.com" || e.Port != 443 {
		t.Fatalf("entry %+v", e)
	}
	if dialed {
		t.Fatal("forbidden site was resolved")
	}
}

func TestConnectNotListedWhenBlocking(t *testing.T) {
	rec := &recorder{}
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{Allowed: []string{"a.com"}, Block: true}), Record: rec.add})
	if _, err := clientVia(addr).Get("https://b.com/"); err == nil {
		t.Fatal("expected refusal")
	}
	if e := rec.wait(t, 1)[0]; e.Decision != NotListed {
		t.Fatalf("entry %+v", e)
	}
}

func TestRebindingToInternalBlocked(t *testing.T) {
	rec := &recorder{}
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{Allowed: []string{"site.test"}, Block: true}), Record: rec.add,
		BlockInternal: true, Resolver: fakeResolver("169.254.169.254")})
	if _, err := clientVia(addr).Get("https://site.test/"); err == nil {
		t.Fatal("expected refusal")
	}
	if e := rec.wait(t, 1)[0]; e.Decision != Internal {
		t.Fatalf("entry %+v", e)
	}
}

func TestInternalIPLiteralBlocked(t *testing.T) {
	rec := &recorder{}
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: rec.add, BlockInternal: true})
	// Plain http: the refusal is an ordinary 403 answer.
	resp, err := clientVia(addr).Get("http://169.254.169.254/computeMetadata/v1/")
	if err != nil || resp.StatusCode != 403 {
		t.Fatalf("expected 403, got %v %v", resp, err)
	}
	resp.Body.Close()
	if e := rec.wait(t, 1)[0]; e.Decision != Internal {
		t.Fatalf("entry %+v", e)
	}
}

func TestPortNotAllowed(t *testing.T) {
	rec := &recorder{}
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: rec.add, Ports: []int{443}})
	c, _ := net.Dial("tcp", addr)
	defer c.Close()
	fmt.Fprintf(c, "CONNECT smtp.x.com:25 HTTP/1.1\r\nHost: smtp.x.com:25\r\n\r\n")
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil || resp.StatusCode != 403 {
		t.Fatalf("resp %v %v", resp, err)
	}
	if e := rec.wait(t, 1)[0]; e.Decision != NotListed || e.Port != 25 {
		t.Fatalf("entry %+v", e)
	}
}

func TestPlainHTTPForward(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != "" {
			w.WriteHeader(500)
			return
		}
		w.Write([]byte("path=" + r.URL.Path))
	}))
	defer srv.Close()
	rec := &recorder{}
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: rec.add, Resolver: fakeResolver("127.0.0.1")})
	u := siteURL(srv, "http") + "abc"
	req, _ := http.NewRequest("GET", u, nil)
	req.Header.Set("Proxy-Authorization", "x")
	resp, err := clientVia(addr).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "path=/abc" {
		t.Fatalf("body %q", b)
	}
	if e := rec.wait(t, 1)[0]; e.Decision != Passed || e.BytesIn == 0 {
		t.Fatalf("entry %+v", e)
	}
}

func TestUpstreamChained(t *testing.T) {
	got := make(chan string, 1)
	up, _ := net.Listen("tcp", "127.0.0.1:0")
	defer up.Close()
	go func() {
		c, err := up.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		req, err := http.ReadRequest(bufio.NewReader(c))
		if err == nil {
			got <- req.Method + " " + req.Host
		}
		io.WriteString(c, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
	}()
	upURL, _ := url.Parse("http://" + up.Addr().String())
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: func(Entry) {}, Upstream: upURL})
	clientVia(addr).Get("https://api.x.com/")
	select {
	case s := <-got:
		if s != "CONNECT api.x.com:443" {
			t.Fatalf("upstream got %q", s)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("upstream not used")
	}
}

func TestMaxPerScope(t *testing.T) {
	hold, _ := net.Listen("tcp", "127.0.0.1:0")
	defer hold.Close()
	go func() {
		for {
			c, err := hold.Accept()
			if err != nil {
				return
			}
			_ = c // keep open
		}
	}()
	_, port, _ := net.SplitHostPort(hold.Addr().String())
	rec := &recorder{}
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: rec.add, MaxPerScope: 1, Resolver: fakeResolver("127.0.0.1")})
	c1, _ := net.Dial("tcp", addr)
	defer c1.Close()
	fmt.Fprintf(c1, "CONNECT site.test:%s HTTP/1.1\r\n\r\n", port)
	r1, err := http.ReadResponse(bufio.NewReader(c1), nil)
	if err != nil || r1.StatusCode != 200 {
		t.Fatalf("first %v %v", r1, err)
	}
	c2, _ := net.Dial("tcp", addr)
	defer c2.Close()
	fmt.Fprintf(c2, "CONNECT site.test:%s HTTP/1.1\r\n\r\n", port)
	r2, err := http.ReadResponse(bufio.NewReader(c2), nil)
	if err != nil || r2.StatusCode != 429 {
		t.Fatalf("second %v %v", r2, err)
	}
}

func TestUnknownSourceClosed(t *testing.T) {
	addr := startProxy(t, &Proxy{Rules: func(net.Addr) (string, Rules, bool) { return "", Rules{}, false }, Record: func(Entry) {}})
	c, _ := net.Dial("tcp", addr)
	defer c.Close()
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	fmt.Fprintf(c, "CONNECT a.com:443 HTTP/1.1\r\n\r\n")
	n, _ := c.Read(make([]byte, 10))
	if n != 0 {
		t.Fatal("unknown source got a reply")
	}
}

func TestHeaderTooLarge(t *testing.T) {
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: func(Entry) {}})
	c, _ := net.Dial("tcp", addr)
	defer c.Close()
	fmt.Fprintf(c, "CONNECT a.com:443 HTTP/1.1\r\nX: %s\r\n\r\n", strings.Repeat("a", 9000))
	resp, err := http.ReadResponse(bufio.NewReader(c), nil)
	if err != nil || resp.StatusCode != 400 {
		t.Fatalf("resp %v %v", resp, err)
	}
}

// A download that keeps flowing is not cut because the client sends
// nothing: the idle time counts both ways together (review I-1).
func TestIdleCountsBothWays(t *testing.T) {
	site, _ := net.Listen("tcp", "127.0.0.1:0")
	defer site.Close()
	go func() {
		c, err := site.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		for i := 0; i < 15; i++ {
			c.Write([]byte{'x'})
			time.Sleep(100 * time.Millisecond)
		}
	}()
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: func(Entry) {}, Idle: 500 * time.Millisecond, Resolver: fakeResolver("127.0.0.1")})
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_, port, _ := net.SplitHostPort(site.Addr().String())
	fmt.Fprintf(c, "CONNECT site.test:%s HTTP/1.1\r\nHost: site.test:%s\r\n\r\n", port, port)
	br := bufio.NewReader(c)
	resp, err := http.ReadResponse(br, nil)
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("%v %v", resp, err)
	}
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	got, _ := io.ReadAll(br)
	if len(got) != 15 {
		t.Fatalf("got %d of 15 bytes: the flowing download was cut", len(got))
	}
}

// Quiet both ways for Idle closes the tunnel.
func TestIdleClosesQuietTunnel(t *testing.T) {
	site, _ := net.Listen("tcp", "127.0.0.1:0")
	defer site.Close()
	go func() {
		c, err := site.Accept()
		if err == nil {
			time.Sleep(5 * time.Second)
			c.Close()
		}
	}()
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: func(Entry) {}, Idle: 300 * time.Millisecond, Resolver: fakeResolver("127.0.0.1")})
	c, _ := net.Dial("tcp", addr)
	defer c.Close()
	_, port, _ := net.SplitHostPort(site.Addr().String())
	fmt.Fprintf(c, "CONNECT site.test:%s HTTP/1.1\r\nHost: x\r\n\r\n", port)
	br := bufio.NewReader(c)
	http.ReadResponse(br, nil)
	start := time.Now()
	_ = c.SetReadDeadline(time.Now().Add(4 * time.Second))
	io.ReadAll(br)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("quiet tunnel stayed open %v", time.Since(start))
	}
}

// Plain http through the company proxy goes as a normal proxied request,
// not CONNECT to port 80, which many company proxies refuse (review I-5).
func TestUpstreamPlainHTTPForwarded(t *testing.T) {
	got := make(chan string, 1)
	up, _ := net.Listen("tcp", "127.0.0.1:0")
	defer up.Close()
	go func() {
		c, err := up.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		req, err := http.ReadRequest(bufio.NewReader(c))
		if err == nil {
			got <- req.Method + " " + req.RequestURI
		}
		io.WriteString(c, "HTTP/1.1 200 OK\r\nContent-Length: 2\r\nConnection: close\r\n\r\nok")
	}()
	upURL, _ := url.Parse("http://" + up.Addr().String())
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: func(Entry) {}, Upstream: upURL})
	resp, err := clientVia(addr).Get("http://intranet.x.com/a?b=1")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if s := <-got; s != "GET http://intranet.x.com/a?b=1" || string(b) != "ok" {
		t.Fatalf("upstream got %q, body %q", s, b)
	}
}

// Hosts the PC sends straight (Windows bypass list) skip the company proxy.
func TestUpstreamBypass(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "direto") }))
	defer srv.Close()
	upUsed := make(chan bool, 1)
	up, _ := net.Listen("tcp", "127.0.0.1:0")
	defer up.Close()
	go func() {
		if c, err := up.Accept(); err == nil {
			upUsed <- true
			c.Close()
		}
	}()
	upURL, _ := url.Parse("http://" + up.Addr().String())
	addr := startProxy(t, &Proxy{Rules: rulesFor(Rules{}), Record: func(Entry) {}, Upstream: upURL,
		Direct: func(h string) bool { return h == "site.test" }, Resolver: fakeResolver("127.0.0.1")})
	resp, err := clientVia(addr).Get(siteURL(srv, "http"))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "direto" {
		t.Fatalf("body %q", b)
	}
	select {
	case <-upUsed:
		t.Fatal("bypassed host went through the company proxy")
	default:
	}
}
