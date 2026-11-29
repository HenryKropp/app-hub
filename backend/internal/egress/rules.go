// Package egress decides which sites an app may reach and records each
// access (ADR 049). The porteiro (server) and the Agente (PC) share it.
package egress

import (
	"net"
	"strings"
)

// Decision is what happened to one connection. The values are stored.
type Decision string

const (
	Passed    Decision = "passou"
	Forbidden Decision = "barrado_proibido"
	NotListed Decision = "barrado_fora_da_lista"
	Internal  Decision = "barrado_interno"
)

// Rules are one app's lists. Allowed holds exact hosts or "*.domain"
// (subdomains only); Forbidden holds hosts that also forbid every
// subdomain. Block bars hosts on neither list.
type Rules struct {
	Allowed   []string `json:"allowed"`
	Forbidden []string `json:"forbidden"`
	Block     bool     `json:"block"`
}

// Normalize lower-cases a host, drops a trailing dot, a port and IPv6
// brackets. It fails on anything that is not a bare host name or IP.
func Normalize(host string) (string, bool) {
	h := strings.TrimSpace(host)
	if strings.HasPrefix(h, "[") {
		if i := strings.Index(h, "]"); i > 0 {
			h = h[1:i]
		}
	} else if i := strings.LastIndex(h, ":"); i >= 0 && strings.Count(h, ":") == 1 {
		h = h[:i]
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	if h == "" {
		return "", false
	}
	if net.ParseIP(h) != nil {
		return h, true
	}
	for _, c := range h {
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-' || c == '.') {
			return "", false
		}
	}
	return h, true
}

// ValidEntry: a list entry as people write it — a host name with at least
// one dot (or an IP), optionally "*." in front of a name with a dot.
// Already lower case; no scheme, path or port.
func ValidEntry(s string) bool {
	name := strings.TrimPrefix(s, "*.")
	wild := name != s
	if net.ParseIP(name) != nil {
		return !wild && !strings.Contains(name, ":")
	}
	if len(name) > 253 || !strings.Contains(name, ".") {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

// IsForbidden: host equals an entry or sits under it.
func IsForbidden(host string, forbidden []string) bool {
	h, ok := Normalize(host)
	if !ok {
		return false
	}
	for _, f := range forbidden {
		f = strings.TrimPrefix(strings.ToLower(f), "*.")
		if f != "" && (h == f || strings.HasSuffix(h, "."+f)) {
			return true
		}
	}
	return false
}

func allowed(h string, list []string) bool {
	for _, a := range list {
		a = strings.ToLower(a)
		if rest, ok := strings.CutPrefix(a, "*."); ok {
			if strings.HasSuffix(h, "."+rest) {
				return true
			}
		} else if h == a {
			return true
		}
	}
	return false
}

// Decide: forbidden wins, then allowed, then Block decides.
func (r Rules) Decide(host string) Decision {
	h, ok := Normalize(host)
	if !ok {
		return NotListed
	}
	if IsForbidden(h, r.Forbidden) {
		return Forbidden
	}
	if allowed(h, r.Allowed) || !r.Block {
		return Passed
	}
	return NotListed
}

var internalNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4", "::/128", "::1/128", "fc00::/7", "fe80::/10", "ff00::/8"} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

// InternalIP: an address an app must never reach through the porteiro
// (the server itself, private networks, cloud metadata). nil counts.
func InternalIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	for _, n := range internalNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
