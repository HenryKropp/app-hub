package manifest

import (
	"fmt"
	"strings"
	"testing"
)

func sitesProblems(sites []string) []string {
	m := Manifest{Name: "x", Kind: KindReference, Owner: &PersonRef{Email: "a@b.com"}, Sites: sites}
	var out []string
	for _, e := range m.Validate() {
		if strings.Contains(e, "sites") {
			out = append(out, e)
		}
	}
	return out
}

func TestSitesValidation(t *testing.T) {
	if p := sitesProblems([]string{"api.x.com", "*.y.com"}); len(p) != 0 {
		t.Fatalf("valid sites refused: %v", p)
	}
	for _, bad := range []string{"https://x.com", "x.com/a", "x.com:443", "*.com", "a*.x.com", "X.com"} {
		if p := sitesProblems([]string{bad}); len(p) != 1 || p[0] != SitesProblem {
			t.Errorf("%q: %v", bad, p)
		}
	}
	many := make([]string, 51)
	for i := range many {
		many[i] = fmt.Sprintf("s%d.x.com", i)
	}
	if p := sitesProblems(many); len(p) != 1 {
		t.Fatalf("51 sites: %v", p)
	}
}
