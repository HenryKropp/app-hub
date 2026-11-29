package egress

import (
	"net"
	"testing"
)

func TestDecide(t *testing.T) {
	r := Rules{Allowed: []string{"api.x.com", "*.exemplo.com", "1.2.3.4"}, Forbidden: []string{"wetransfer.com"}}
	block := r
	block.Block = true
	cases := []struct {
		rules Rules
		host  string
		want  Decision
	}{
		{r, "wetransfer.com", Forbidden},
		{r, "www.wetransfer.com", Forbidden},
		{r, "WWW.WeTransfer.com.", Forbidden},
		{r, "www.wetransfer.com:443", Forbidden},
		{r, "notwetransfer.com", Passed},
		{block, "notwetransfer.com", NotListed},
		{block, "api.x.com", Passed},
		{block, "API.X.COM.", Passed},
		{block, "a.api.x.com", NotListed},
		{block, "a.exemplo.com", Passed},
		{block, "a.b.exemplo.com", Passed},
		{block, "exemplo.com", NotListed},
		{block, "xexemplo.com", NotListed},
		{block, "1.2.3.4", Passed},
		{block, "1.2.3.5", NotListed},
		{block, "", NotListed},
		{r, "", NotListed},
	}
	for _, c := range cases {
		if got := c.rules.Decide(c.host); got != c.want {
			t.Errorf("Decide(%q) block=%v = %q, want %q", c.host, c.rules.Block, got, c.want)
		}
	}
}

func TestForbiddenBeatsAllowed(t *testing.T) {
	r := Rules{Allowed: []string{"www.wetransfer.com"}, Forbidden: []string{"wetransfer.com"}, Block: true}
	if got := r.Decide("www.wetransfer.com"); got != Forbidden {
		t.Fatalf("got %q", got)
	}
	if !IsForbidden("A.WeTransfer.com", []string{"wetransfer.com"}) || IsForbidden("x.com", []string{"wetransfer.com"}) {
		t.Fatal("IsForbidden")
	}
}

func TestInternalIP(t *testing.T) {
	for _, s := range []string{"169.254.169.254", "10.0.0.1", "172.16.5.4", "192.168.1.1", "127.0.0.1", "::1", "fd00::1", "fe80::1", "100.64.0.1", "0.0.0.0", "::", "224.0.0.1", "::ffff:10.0.0.1"} {
		if !InternalIP(net.ParseIP(s)) {
			t.Errorf("%s should be internal", s)
		}
	}
	for _, s := range []string{"8.8.8.8", "2607:f8b0::1", "172.32.0.1"} {
		if InternalIP(net.ParseIP(s)) {
			t.Errorf("%s should not be internal", s)
		}
	}
	if !InternalIP(nil) {
		t.Error("nil should count as internal")
	}
}

func TestValidEntry(t *testing.T) {
	for _, s := range []string{"api.x.com", "*.x.com", "query1.finance.yahoo.com", "1.2.3.4", "a-b.x.com"} {
		if !ValidEntry(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range []string{"", "https://x.com", "x.com/a", "x.com:443", "*.com", "a*.x.com", "*.*.x.com", "x", "x..com", "-x.com", "x com", "X.com"} {
		if ValidEntry(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}

func TestNormalize(t *testing.T) {
	for in, want := range map[string]string{"WWW.X.com.": "www.x.com", "x.com:443": "x.com", "[::1]:80": "::1", "1.2.3.4:443": "1.2.3.4"} {
		got, ok := Normalize(in)
		if !ok || got != want {
			t.Errorf("Normalize(%q) = %q,%v want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "a b", "x.com/a", "x@y.com"} {
		if _, ok := Normalize(in); ok {
			t.Errorf("Normalize(%q) should fail", in)
		}
	}
}
