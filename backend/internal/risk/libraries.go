package risk

import (
	"regexp"
	"sort"
)

// librarySites: libraries that reach a site without its address in the
// app's code. Their import counts as if the address were written (ADR 049).
var librarySites = map[string][]string{
	"openai":            {"api.openai.com"},
	"anthropic":         {"api.anthropic.com"},
	"@anthropic-ai/sdk": {"api.anthropic.com"},
	"yfinance":          {"query1.finance.yahoo.com", "query2.finance.yahoo.com", "fc.yahoo.com"},
	"resend":            {"api.resend.com"},
	"sendgrid":          {"api.sendgrid.com"},
	"@sendgrid/mail":    {"api.sendgrid.com"},
}

var libraryRes = func() map[string]*regexp.Regexp {
	out := map[string]*regexp.Regexp{}
	for name := range librarySites {
		q := regexp.QuoteMeta(name)
		out[name] = regexp.MustCompile(`(?m)^\s*(?:import|from)\s+` + q + `(?:\s|\.|$)|require\(\s*["']` + q + `["']\s*\)|from\s+["']` + q + `["']`)
	}
	return out
}()

// librarySitesIn lists the sites of the known libraries b imports.
func librarySitesIn(b []byte) []string {
	var out []string
	names := make([]string, 0, len(libraryRes))
	for n := range libraryRes {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if libraryRes[n].Match(b) {
			out = append(out, librarySites[n]...)
		}
	}
	return out
}
