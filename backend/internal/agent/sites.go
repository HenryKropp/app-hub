package agent

import (
	"log"
	"net"
	"net/url"
	"os"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/agentproto"
	"github.com/HenryKropp/app-hub/backend/internal/egress"
)

// pacNote is the run's note when the PC picks its proxy with a script: the
// Agente cannot follow that, so the app keeps going straight.
const pacNote = "sites não anotados: o PC usa configuração automática de proxy"

// readProxySettings reads the PC's own proxy: the server line, the
// automatic configuration address and whether the proxy is switched on.
// Swapped in tests.
var readProxySettings = systemProxySettings

// readProxyBypass reads the hosts the PC sends past its proxy. Swapped in tests.
var readProxyBypass = systemProxyBypass

// bypassMatcher turns a bypass list (Windows' ProxyOverride or NO_PROXY:
// entries split by ";" or ",", "*" wildcards, "<local>" = names without a
// dot) into a test for a host.
func bypassMatcher(list string) func(host string) bool {
	var pats []string
	local := false
	for _, f := range strings.FieldsFunc(strings.ToLower(list), func(r rune) bool { return r == ';' || r == ',' }) {
		f = strings.TrimSpace(f)
		switch {
		case f == "":
		case f == "<local>":
			local = true
		default:
			pats = append(pats, strings.TrimPrefix(f, "."))
		}
	}
	return func(host string) bool {
		host = strings.ToLower(host)
		if local && !strings.Contains(host, ".") {
			return true
		}
		for _, p := range pats {
			if ok, _ := path.Match(p, host); ok || host == p || (!strings.Contains(p, "*") && strings.HasSuffix(host, "."+p)) {
				return true
			}
		}
		return false
	}
}

// upstreamProxy is the proxy this PC already uses, which the Agente's proxy
// chains to. pac = the PC uses automatic configuration (no chaining).
func upstreamProxy() (u *url.URL, pac bool) {
	for _, k := range []string{"HTTPS_PROXY", "https_proxy"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if u := proxyURL(v); u != nil {
				return u, false
			}
		}
	}
	server, auto, enabled := readProxySettings()
	if strings.TrimSpace(auto) != "" {
		return nil, true
	}
	if !enabled || strings.TrimSpace(server) == "" {
		return nil, false
	}
	pick := server
	if strings.Contains(server, "=") { // "http=a:1;https=b:2"
		byScheme := map[string]string{}
		for _, part := range strings.Split(server, ";") {
			if k, v, ok := strings.Cut(part, "="); ok {
				byScheme[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
			}
		}
		if pick = byScheme["https"]; pick == "" {
			pick = byScheme["http"]
		}
	}
	return proxyURL(pick), false
}

func proxyURL(v string) *url.URL {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	if !strings.Contains(v, "://") {
		v = "http://" + v
	}
	u, err := url.Parse(v)
	if err != nil || u.Scheme != "http" || u.Host == "" {
		return nil
	}
	return u
}

// startSiteProxy runs a proxy on 127.0.0.1 for one run: it refuses the
// company's forbidden sites, lets every other site through (chained to the
// PC's own proxy) and sums each site. env points the app at it; finish
// stops it and returns the sums, or a note when nothing could be noted.
func startSiteProxy(forbidden []string) (env []string, finish func() ([]egress.Entry, string), err error) {
	up, pac := upstreamProxy()
	if pac {
		return nil, func() ([]egress.Entry, string) { return nil, pacNote }, nil
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	type key struct {
		host     string
		port     int
		decision egress.Decision
	}
	var mu sync.Mutex
	sums := map[key]*egress.Entry{}
	rules := egress.Rules{Forbidden: forbidden}
	p := &egress.Proxy{
		Rules: func(net.Addr) (string, egress.Rules, bool) { return "pc", rules, true },
		Record: func(e egress.Entry) {
			mu.Lock()
			defer mu.Unlock()
			k := key{e.Host, e.Port, e.Decision}
			s, ok := sums[k]
			if !ok {
				e.Scope, e.Count = "", 0
				s = &e
				sums[k] = s
			}
			s.Count++
			if ok {
				s.BytesOut += e.BytesOut
				s.BytesIn += e.BytesIn
				if e.Start.Before(s.Start) {
					s.Start = e.Start
				}
				if e.End.After(s.End) {
					s.End = e.End
				}
			}
		},
		Upstream: up,
		// What the PC already sends straight keeps going straight.
		Direct: bypassMatcher(readProxyBypass() + ";" + os.Getenv("NO_PROXY") + ";" + os.Getenv("no_proxy")),
		Idle:   2 * time.Minute,
	}
	go func() {
		if err := p.Serve(l); err != nil && !strings.Contains(err.Error(), "closed") {
			log.Printf("proxy de sites: %v", err)
		}
	}()
	addr := "http://" + l.Addr().String()
	noProxy := "localhost,127.0.0.1"
	if old := strings.TrimSpace(os.Getenv("NO_PROXY")); old != "" {
		noProxy = old + "," + noProxy
	}
	env = []string{"HTTPS_PROXY=" + addr, "HTTP_PROXY=" + addr, "https_proxy=" + addr, "http_proxy=" + addr,
		"NO_PROXY=" + noProxy, "no_proxy=" + noProxy, "NODE_USE_ENV_PROXY=1"}
	finish = func() ([]egress.Entry, string) {
		l.Close()
		// The app is closed; let the last connections write their line.
		for wait := time.Now().Add(2 * time.Second); p.Open("pc") > 0 && time.Now().Before(wait); {
			time.Sleep(20 * time.Millisecond)
		}
		mu.Lock()
		defer mu.Unlock()
		out := make([]egress.Entry, 0, len(sums))
		for _, s := range sums {
			out = append(out, *s)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Start.Before(out[j].Start) })
		if len(out) > maxSiteLines {
			out = out[:maxSiteLines]
		}
		return out, ""
	}
	return env, finish, nil
}

// maxSiteLines caps what one run sends back.
const maxSiteLines = 500

// withSites runs fn with the site proxy on and puts what it noted on the
// result. A proxy that does not start never stops the app.
func withSites(forbidden []string, fn func(env []string) agentproto.Result) agentproto.Result {
	env, finish, err := startSiteProxy(forbidden)
	if err != nil {
		res := fn(nil)
		res.SitesNote = "sites não anotados: o Agente não conseguiu abrir o proxy local"
		return res
	}
	res := fn(env)
	res.Sites, res.SitesNote = finish()
	return res
}
