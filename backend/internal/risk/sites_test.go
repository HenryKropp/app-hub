package risk

import (
	"reflect"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/manifest"
)

func TestRiskIncludesFichaSites(t *testing.T) {
	s := Of(manifest.Manifest{Sites: []string{"api.x.com", "*.y.com"}}, map[string][]byte{"a.py": []byte(`requests.get("https://b.com/")`)})
	if !reflect.DeepEqual(s.Domains, []string{"*.y.com", "api.x.com", "b.com"}) {
		t.Fatalf("domains %v", s.Domains)
	}
	// A ficha-only change (nil files) still knows the ficha's sites.
	if s := Of(manifest.Manifest{Sites: []string{"api.x.com"}}, nil); !reflect.DeepEqual(s.Domains, []string{"api.x.com"}) {
		t.Fatalf("ficha only %v", s.Domains)
	}
}

func TestRiskKnownLibraries(t *testing.T) {
	cases := map[string][]string{
		"import yfinance as yf\n":                       {"fc.yahoo.com", "query1.finance.yahoo.com", "query2.finance.yahoo.com"},
		"from openai import OpenAI\n":                   {"api.openai.com"},
		"const OpenAI = require(\"openai\")\n":          {"api.openai.com"},
		"import Anthropic from \"@anthropic-ai/sdk\"\n": {"api.anthropic.com"},
		"import anthropic\n":                            {"api.anthropic.com"},
		"# yfinance is nice\nx = 1\n":                   nil,
	}
	for code, want := range cases {
		s := Of(manifest.Manifest{}, map[string][]byte{"main.py": []byte(code)})
		if len(want) == 0 && len(s.Domains) == 0 {
			continue
		}
		if !reflect.DeepEqual(s.Domains, want) {
			t.Errorf("%q → %v, want %v", code, s.Domains, want)
		}
	}
}

func TestMergeKeepsFichaSites(t *testing.T) {
	prev := Set{Domains: []string{"b.com"}}
	got := Merge(Of(manifest.Manifest{Sites: []string{"api.x.com"}}, nil), prev)
	if !reflect.DeepEqual(got.Domains, []string{"api.x.com", "b.com"}) {
		t.Fatalf("merge %v", got.Domains)
	}
	if added := got.Added(prev); !reflect.DeepEqual(added, []string{"site: api.x.com"}) {
		t.Fatalf("added %v", added)
	}
}
