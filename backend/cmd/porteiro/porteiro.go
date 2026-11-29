package main

import (
	"bufio"
	"context"
	"crypto/subtle"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/egress"
	"github.com/HenryKropp/app-hub/backend/internal/shared/porteiro"
)

// config is where the porteiro listens and what it reads.
type config struct {
	Dir       string        // the folder shared with the Ziv (rules, log)
	ProxyAddr string        // :3128, the apps' way out
	DBAddr    string        // :5433, the apps' way to the database
	EntryAddr string        // :3130, the Ziv's way in to the apps
	DBTarget  string        // the database the 5433 relay forwards to
	TokenFile string        // the secret the Ziv sends on the way in
	Reload    time.Duration // how often the rules are read again
	// MaxPerSource caps open connections from one address on the proxy
	// and the database relay together (0 = 256); the way in gets 512.
	MaxPerSource int
}

// metadataName is the cloud's metadata server, refused by name too: on GCP
// it answers on an internal address the proxy already refuses.
const metadataName = "metadata.google.internal"

// network is one app network the porteiro knows.
type network struct {
	name   string
	subnet *net.IPNet
	file   porteiro.RulesFile
}

// state is what the last reload found.
type state struct {
	networks []network
	token    []byte
}

type porter struct {
	cfg   config
	state atomic.Pointer[state]
}

func (p *porter) reload() {
	all, err := porteiro.LoadRules(p.cfg.Dir)
	if err != nil {
		log.Printf("porteiro: regras: %v", err)
		return
	}
	s := &state{}
	for name, f := range all {
		if _, n, err := net.ParseCIDR(f.Subnet); err == nil {
			s.networks = append(s.networks, network{name: name, subnet: n, file: f})
		}
	}
	if b, err := os.ReadFile(p.cfg.TokenFile); err == nil {
		s.token = []byte(strings.TrimSpace(string(b)))
	}
	p.state.Store(s)
}

// boxIP says whether ip is on an app network: the way in leads only there
// (during an update two boxes share the network, so any address on it).
func (s *state) boxIP(ip net.IP) bool {
	for _, n := range s.networks {
		if n.subnet.Contains(ip) {
			return true
		}
	}
	return false
}

// find says which app network an address belongs to.
func (p *porter) find(addr net.Addr) (network, bool) {
	s := p.state.Load()
	ta, ok := addr.(*net.TCPAddr)
	if s == nil || !ok {
		return network{}, false
	}
	for _, n := range s.networks {
		if n.subnet.Contains(ta.IP) {
			return n, true
		}
	}
	return network{}, false
}

func (p *porter) rules(src net.Addr) (string, egress.Rules, bool) {
	n, ok := p.find(src)
	if !ok {
		return "", egress.Rules{}, false
	}
	r := n.file.Rules()
	r.Forbidden = append(append([]string(nil), r.Forbidden...), metadataName)
	return n.name, r, true
}

// pipe copies both ways until either side ends.
func pipe(a, b net.Conn) {
	var wg sync.WaitGroup
	wg.Add(2)
	cp := func(dst, src net.Conn) {
		defer wg.Done()
		io.Copy(dst, src)
		if c, ok := dst.(interface{ CloseWrite() error }); ok {
			c.CloseWrite()
		} else {
			dst.Close()
		}
	}
	go cp(a, b)
	go cp(b, a)
	wg.Wait()
}

// relayDB forwards a known app's connection to the database.
func (p *porter) relayDB(c net.Conn) {
	defer c.Close()
	if _, ok := p.find(c.RemoteAddr()); !ok {
		return
	}
	d, err := net.DialTimeout("tcp", p.cfg.DBTarget, 10*time.Second)
	if err != nil {
		return
	}
	defer d.Close()
	pipe(c, d)
}

func deny(c net.Conn, code int) {
	io.WriteString(c, "HTTP/1.1 "+strconv.Itoa(code)+" "+http.StatusText(code)+"\r\nContent-Length: 0\r\nConnection: close\r\n\r\n")
}

// entry is the Ziv's way in: CONNECT <app ip>:<port> with the token.
func (p *porter) entry(c net.Conn) {
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReaderSize(io.LimitReader(c, 8<<10), 4096)
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	_ = c.SetReadDeadline(time.Time{})
	s := p.state.Load()
	got := []byte(req.Header.Get("X-Ziv-Token"))
	host, _, herr := net.SplitHostPort(req.Host)
	ip := net.ParseIP(host)
	if req.Method != http.MethodConnect || s == nil || len(s.token) == 0 ||
		subtle.ConstantTimeCompare(got, s.token) != 1 || herr != nil || ip == nil || !s.boxIP(ip) {
		deny(c, http.StatusForbidden)
		return
	}
	d, err := net.DialTimeout("tcp", req.Host, 10*time.Second)
	if err != nil {
		deny(c, http.StatusBadGateway)
		return
	}
	defer d.Close()
	io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n")
	if n := br.Buffered(); n > 0 {
		b, _ := br.Peek(n)
		d.Write(b)
	}
	pipe(c, d)
}

// perSource counts open connections by source address.
type perSource struct {
	mu  sync.Mutex
	max int
	n   map[string]int
}

func (s *perSource) take(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.n[ip] >= s.max {
		return false
	}
	s.n[ip]++
	return true
}

func (s *perSource) release(ip string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.n[ip]--; s.n[ip] <= 0 {
		delete(s.n, ip)
	}
}

// limitListener closes, as soon as they arrive, connections past the cap
// of their source address.
type limitListener struct {
	net.Listener
	lim *perSource
}

func (l limitListener) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		ip, _, _ := net.SplitHostPort(c.RemoteAddr().String())
		if !l.lim.take(ip) {
			c.Close()
			continue
		}
		return &limitedConn{Conn: c, release: func() { l.lim.release(ip) }}, nil
	}
}

type limitedConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *limitedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}

// CloseWrite keeps half-close working for the relays.
func (c *limitedConn) CloseWrite() error {
	if w, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return w.CloseWrite()
	}
	return c.Close()
}

func accept(l net.Listener, handle func(net.Conn)) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go handle(c)
	}
}

// serve runs the three doors on the given listeners until ctx ends.
func serve(ctx context.Context, cfg config, proxyL, dbL, entryL net.Listener) error {
	if cfg.Reload <= 0 {
		cfg.Reload = 2 * time.Second
	}
	p := &porter{cfg: cfg}
	p.reload()
	logw := &porteiro.LogWriter{Dir: cfg.Dir}
	px := &egress.Proxy{
		Rules:         p.rules,
		BlockInternal: true,
		Ports:         []int{80, 443},
		MaxPerScope:   64,
		Idle:          2 * time.Minute,
		Record: func(e egress.Entry) {
			if err := logw.Write(e); err != nil {
				log.Printf("porteiro: registro: %v", err)
			}
		},
	}
	if cfg.MaxPerSource <= 0 {
		cfg.MaxPerSource = 256
	}
	// The porteiro is shared by every company: one app holding thousands of
	// sockets must not take it down for the others.
	apps := &perSource{max: cfg.MaxPerSource, n: map[string]int{}}
	go px.Serve(limitListener{proxyL, apps})
	go accept(limitListener{dbL, apps}, p.relayDB)
	go accept(limitListener{entryL, &perSource{max: 512, n: map[string]int{}}}, p.entry)
	t := time.NewTicker(cfg.Reload)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			proxyL.Close()
			dbL.Close()
			entryL.Close()
			return nil
		case <-t.C:
			p.reload()
		}
	}
}

// run opens the three ports and serves.
func run(ctx context.Context, cfg config) error {
	var ls []net.Listener
	for _, a := range []string{cfg.ProxyAddr, cfg.DBAddr, cfg.EntryAddr} {
		l, err := net.Listen("tcp", a)
		if err != nil {
			for _, o := range ls {
				o.Close()
			}
			return errors.New("porteiro: " + err.Error())
		}
		ls = append(ls, l)
	}
	return serve(ctx, cfg, ls[0], ls[1], ls[2])
}
