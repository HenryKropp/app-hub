package egress

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

// Entry is one connection an app opened (or tried to) through the proxy.
type Entry struct {
	Scope    string    `json:"scope"`
	Host     string    `json:"host"`
	Port     int       `json:"port"`
	Decision Decision  `json:"decision"`
	BytesOut int64     `json:"bytes_out"`
	BytesIn  int64     `json:"bytes_in"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	// Count is how many connections this line sums (0 = one); the Agente
	// sends sums, the porteiro one line per connection.
	Count int `json:"count,omitempty"`
}

const maxHeader = 8 << 10

// Proxy is an HTTP proxy (CONNECT and absolute http:// requests) that
// decides each destination with the caller's rules and records it.
type Proxy struct {
	// Rules says who is asking; !ok closes the connection without a reply.
	Rules  func(src net.Addr) (scope string, r Rules, ok bool)
	Record func(Entry)
	// BlockInternal refuses private, loopback and link-local destinations,
	// after resolving the name once (the connection uses that address).
	BlockInternal bool
	Ports         []int                  // destination ports allowed; empty = any
	Upstream      *url.URL               // a company proxy to chain to; nil = direct
	Direct        func(host string) bool // hosts that skip Upstream (the PC's bypass list)
	MaxPerScope   int                    // simultaneous connections per scope; 0 = no limit
	Idle          time.Duration
	Resolver      func(ctx context.Context, host string) ([]net.IP, error)

	mu   sync.Mutex
	open map[string]int
}

// Serve handles connections until l is closed.
func (p *Proxy) Serve(l net.Listener) error {
	for {
		c, err := l.Accept()
		if err != nil {
			return err
		}
		go p.handle(c)
	}
}

func (p *Proxy) idle() time.Duration {
	if p.Idle > 0 {
		return p.Idle
	}
	return 2 * time.Minute
}

func (p *Proxy) take(scope string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.open == nil {
		p.open = map[string]int{}
	}
	if p.MaxPerScope > 0 && p.open[scope] >= p.MaxPerScope {
		return false
	}
	p.open[scope]++
	return true
}

// Open is how many connections of scope are open now.
func (p *Proxy) Open(scope string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.open[scope]
}

func (p *Proxy) release(scope string) {
	p.mu.Lock()
	p.open[scope]--
	p.mu.Unlock()
}

// capReader errors once more than n bytes were read (the request header).
type capReader struct {
	r io.Reader
	n int64
}

var errHeaderTooLarge = errors.New("header too large")

func (c *capReader) Read(b []byte) (int, error) {
	if c.n <= 0 {
		return 0, errHeaderTooLarge
	}
	if int64(len(b)) > c.n {
		b = b[:c.n]
	}
	n, err := c.r.Read(b)
	c.n -= int64(n)
	return n, err
}

func reply(c net.Conn, code int, msg string) {
	fmt.Fprintf(c, "HTTP/1.1 %d %s\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Length: %d\r\nConnection: close\r\n\r\n%s",
		code, http.StatusText(code), len(msg), msg)
}

func (p *Proxy) handle(c net.Conn) {
	defer c.Close()
	scope, rules, ok := p.Rules(c.RemoteAddr())
	if !ok {
		return
	}
	_ = c.SetReadDeadline(time.Now().Add(30 * time.Second))
	cr := &capReader{r: c, n: maxHeader}
	br := bufio.NewReaderSize(cr, 4096)
	req, err := http.ReadRequest(br)
	if err != nil {
		if errors.Is(err, errHeaderTooLarge) {
			reply(c, 400, "Ziv: pedido grande demais\n")
		}
		return
	}
	cr.n = 1 << 62 // the header is in; the rest is the body or the tunnel
	_ = c.SetReadDeadline(time.Time{})

	hostport := req.Host
	if req.Method != http.MethodConnect {
		if req.URL == nil || req.URL.Scheme != "http" || req.URL.Host == "" {
			reply(c, 400, "Ziv: use o endereço completo (http://...) ou CONNECT\n")
			return
		}
		hostport = req.URL.Host
		if req.URL.Port() == "" {
			hostport = net.JoinHostPort(req.URL.Hostname(), "80")
		}
	}
	h, portStr, err := net.SplitHostPort(hostport)
	port, perr := strconv.Atoi(portStr)
	host, hok := Normalize(h)
	if err != nil || perr != nil || !hok || port <= 0 || port > 65535 {
		reply(c, 400, "Ziv: destino inválido\n")
		return
	}
	e := Entry{Scope: scope, Host: host, Port: port, Start: time.Now()}
	done := func(d Decision) {
		e.Decision, e.End = d, time.Now()
		if p.Record != nil {
			p.Record(e)
		}
	}
	refuse := func(d Decision, why string) {
		reply(c, 403, "Ziv: site "+host+" "+why+"\n")
		done(d)
	}
	if !p.portOK(port) {
		refuse(NotListed, "nesta porta não é permitido")
		return
	}
	switch d := rules.Decide(host); d {
	case Forbidden:
		refuse(d, "proibido pela empresa")
		return
	case NotListed:
		refuse(d, "não liberado para este app")
		return
	}
	if !p.take(scope) {
		reply(c, 429, "Ziv: conexões demais ao mesmo tempo\n")
		return
	}
	defer p.release(scope)

	dst, viaUp, d, err := p.dial(host, port, req.Method == http.MethodConnect)
	if err != nil {
		if d == Internal {
			refuse(d, "aponta para um endereço interno")
			return
		}
		reply(c, 502, "Ziv: não foi possível conectar a "+host+"\n")
		done(Passed)
		return
	}
	defer dst.Close()
	in := &counted{Conn: dst}
	out := &counted{Conn: c}
	if req.Method == http.MethodConnect {
		io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n")
		// Bytes the client already sent after the header go first.
		if n := br.Buffered(); n > 0 {
			b, _ := br.Peek(n)
			if m, err := dst.Write(b); err == nil {
				out.n.Add(int64(m))
			}
		}
		p.pipe(out, in)
	} else {
		for k := range req.Header {
			if len(k) > 6 && http.CanonicalHeaderKey(k)[:6] == "Proxy-" {
				req.Header.Del(k)
			}
		}
		req.Close = true
		cw := &countWriter{w: dst}
		var werr error
		if viaUp {
			werr = req.WriteProxy(cw)
		} else {
			werr = req.Write(cw)
		}
		out.n.Add(cw.n)
		if werr == nil {
			p.copyIdle(c, in, nil, &activity{})
		}
	}
	e.BytesOut, e.BytesIn = out.n.Load(), in.n.Load()
	done(Passed)
}

func (p *Proxy) portOK(port int) bool {
	if len(p.Ports) == 0 {
		return true
	}
	for _, x := range p.Ports {
		if x == port {
			return true
		}
	}
	return false
}

// dial connects to host:port. Through the upstream (unless Direct says the
// host skips it): a tunnel for CONNECT, or the bare upstream connection for
// plain http, which then gets the request in proxy form (viaUp). Otherwise
// it resolves once, refuses internal addresses (BlockInternal) and dials
// the checked IP.
func (p *Proxy) dial(host string, port int, tunnel bool) (c net.Conn, viaUp bool, d Decision, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	target := net.JoinHostPort(host, strconv.Itoa(port))
	if p.Upstream != nil && (p.Direct == nil || !p.Direct(host)) {
		up, err := (&net.Dialer{}).DialContext(ctx, "tcp", p.Upstream.Host)
		if err != nil {
			return nil, false, Passed, err
		}
		if !tunnel {
			return up, true, Passed, nil
		}
		fmt.Fprintf(up, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", target, target)
		br := bufio.NewReader(up)
		resp, err := http.ReadResponse(br, nil)
		if err != nil || resp.StatusCode != 200 {
			up.Close()
			return nil, false, Passed, fmt.Errorf("upstream: %v %v", resp, err)
		}
		return up, true, Passed, nil
	}
	c, d, err = p.dialDirect(ctx, host, port)
	return c, false, d, err
}

func (p *Proxy) dialDirect(ctx context.Context, host string, port int) (net.Conn, Decision, error) {
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		ips = []net.IP{ip}
	} else {
		resolve := p.Resolver
		if resolve == nil {
			resolve = func(ctx context.Context, h string) ([]net.IP, error) {
				addrs, err := net.DefaultResolver.LookupIPAddr(ctx, h)
				out := make([]net.IP, len(addrs))
				for i, a := range addrs {
					out[i] = a.IP
				}
				return out, err
			}
		}
		var err error
		if ips, err = resolve(ctx, host); err != nil {
			return nil, Passed, err
		}
	}
	var ok []net.IP
	for _, ip := range ips {
		if !p.BlockInternal || !InternalIP(ip) {
			ok = append(ok, ip)
		}
	}
	if len(ok) == 0 {
		if len(ips) > 0 {
			return nil, Internal, errors.New("internal address")
		}
		return nil, Passed, errors.New("no address")
	}
	var last error
	for _, ip := range ok {
		c, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), strconv.Itoa(port)))
		if err == nil {
			return c, Passed, nil
		}
		last = err
	}
	return nil, Passed, last
}

type counted struct {
	net.Conn
	n atomic.Int64 // bytes read from this side
}

func (c *counted) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.n.Add(int64(n))
	return n, err
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(b []byte) (int, error) {
	n, err := c.w.Write(b)
	c.n += int64(n)
	return n, err
}

// activity is the last time bytes moved, either way, in one connection.
type activity struct{ last atomic.Int64 }

func (a *activity) touch() { a.last.Store(time.Now().UnixNano()) }

func (a *activity) quiet(d time.Duration) bool {
	return time.Since(time.Unix(0, a.last.Load())) >= d
}

// copyIdle copies src→dst until src ends or the connection is quiet both
// ways for Idle: a download goes on while the client sends nothing.
func (p *Proxy) copyIdle(dst io.Writer, src *counted, wg *sync.WaitGroup, act *activity) {
	if wg != nil {
		defer wg.Done()
	}
	if act.last.Load() == 0 {
		act.touch()
	}
	buf := make([]byte, 32<<10)
	for {
		_ = src.SetReadDeadline(time.Now().Add(p.idle()))
		n, err := src.Read(buf)
		if n > 0 {
			act.touch()
			if _, werr := dst.Write(buf[:n]); werr != nil {
				return
			}
		}
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() && !act.quiet(p.idle()) {
				continue
			}
			return
		}
	}
}

// pipe copies both ways; when one side ends, both close.
func (p *Proxy) pipe(client, server *counted) {
	var wg sync.WaitGroup
	act := &activity{}
	act.touch()
	wg.Add(2)
	go func() { p.copyIdle(server.Conn, client, &wg, act); server.Close() }()
	go func() { p.copyIdle(client.Conn, server, &wg, act); client.Close() }()
	wg.Wait()
}
