package workspace

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/sso"
	"github.com/HenryKropp/app-hub/backend/internal/sso/ssotest"
	"golang.org/x/crypto/bcrypt"
)

// The company that owns a domain is found across every company; a domain
// owned by one company cannot be linked by another; a company's link flow
// is stored in the principal, where the callback lands.
func TestSSOCompanyFindsOwner(t *testing.T) {
	p, pool, srv := testPortal(t)
	ctx := context.Background()
	b := browser(t, srv.URL)
	b.want("POST", "/api/auth/setup", map[string]any{"name": "Chefe", "email": "chefe@x.com", "password": "senha-chefe-123"}, 201)
	hash, err := bcrypt.GenerateFromPassword([]byte("senha-dona-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, slug, email string }{{"Alfa", "alfa", "ana@alfa.com.br"}, {"Bravo", "bravo", "bia@bravo.com.br"}} {
		if _, err := p.create(ctx, c.name, c.slug, sqlc.Person{Name: "Dona", Email: c.email, PasswordHash: string(hash)}, false); err != nil {
			t.Fatal(err)
		}
	}
	fake := ssotest.New("microsoft", "cliente-ziv")
	t.Cleanup(fake.Close)
	ms, err := sso.NewForTest(ctx, "microsoft", fake.URL, "cliente-ziv", "segredo", "http://localhost/api/sso/callback")
	if err != nil {
		t.Fatal(err)
	}
	p.mu.RLock()
	alfa, principal := p.entries["alfa"], p.entries["principal"]
	for _, e := range p.entries {
		e.h.SetSSOProviders(map[string]*sso.Provider{"microsoft": ms})
	}
	p.mu.RUnlock()
	if _, err := alfa.pool.Exec(ctx, `INSERT INTO sso_domains (domain, provider, tenant_id) VALUES ('alfa.com.br','microsoft','tid-alfa')`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO sso_domains (domain, provider) VALUES ('x.com','google')`); err != nil {
		t.Fatal(err)
	}

	if h, err := p.ssoCompany(ctx, "alfa.com.br", true); err != nil || h != alfa.h {
		t.Fatalf("alfa.com.br -> %p (alfa %p), err %v", h, alfa.h, err)
	}
	if h, err := p.ssoCompany(ctx, "x.com", true); err != nil || h != principal.h {
		t.Fatalf("x.com -> %p (principal %p), err %v", h, principal.h, err)
	}
	if h, err := p.ssoCompany(ctx, "ninguem.com", true); err != nil || h != nil {
		t.Fatalf("unknown domain -> %p, %v", h, err)
	}
	if d, ok, err := alfa.h.LinkedDomain(ctx, "alfa.com.br"); err != nil || !ok || d.TenantID != "tid-alfa" {
		t.Fatalf("LinkedDomain %+v %v %v", d, ok, err)
	}

	// Bravo cannot link Alfa's domain.
	bia := browser(t, srv.URL)
	bia.want("POST", "/w/bravo/api/auth/login", map[string]string{"email": "bia@bravo.com.br", "password": "senha-dona-123"}, 200)
	raw := bia.want("POST", "/w/bravo/api/security/sso/link", map[string]string{"domain": "Alfa.com.br", "provider": "microsoft"}, 409)
	if !strings.Contains(string(raw), "Esse domínio já está ligado a outra empresa no Ziv. Fale com o suporte da Ziv.") {
		t.Fatalf("message %s", raw)
	}

	// Bravo links its own domain: the request lives in the principal.
	var out struct {
		URL string `json:"url"`
	}
	raw = bia.want("POST", "/w/bravo/api/security/sso/link", map[string]string{"domain": "bravo.com.br", "provider": "microsoft"}, 200)
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(out.URL)
	if err != nil {
		t.Fatal(err)
	}
	state := u.Query().Get("state")
	var company, domain string
	if err := pool.QueryRow(ctx, `SELECT company, domain FROM public.sso_requests WHERE state=$1 AND purpose='link'`, sso.Hash(state)).Scan(&company, &domain); err != nil {
		t.Fatalf("request not in the principal: %v", err)
	}
	if company != "bravo" || domain != "bravo.com.br" {
		t.Fatalf("company %q domain %q", company, domain)
	}
	p.mu.RLock()
	bravo := p.entries["bravo"]
	p.mu.RUnlock()
	var n int
	if err := bravo.pool.QueryRow(ctx, `SELECT count(*) FROM sso_requests`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("bravo's own sso_requests has %d rows (%v)", n, err)
	}
}

// noFollow GETs path and answers the status and Location (no redirect followed).
func (b *testBrowser) noFollow(path string) (int, string) {
	b.t.Helper()
	c := &http.Client{Jar: b.c.Jar, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := c.Get(b.base + path)
	if err != nil {
		b.t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

// A sign-in started anywhere lands, through the principal's callback, in
// the company that owns the e-mail domain; a link finishes in the company
// that started it.
func TestSSOLoginLandsInOwningCompany(t *testing.T) {
	p, _, srv := testPortal(t)
	ctx := context.Background()
	browser(t, srv.URL).want("POST", "/api/auth/setup", map[string]any{"name": "Chefe", "email": "chefe@x.com", "password": "senha-chefe-123"}, 201)
	hash, err := bcrypt.GenerateFromPassword([]byte("senha-dona-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, slug, email string }{{"Alfa", "alfa", "ana@alfa.com.br"}, {"Bravo", "bravo", "bia@bravo.com.br"}} {
		if _, err := p.create(ctx, c.name, c.slug, sqlc.Person{Name: "Dona", Email: c.email, PasswordHash: string(hash)}, false); err != nil {
			t.Fatal(err)
		}
	}
	fake := ssotest.New("microsoft", "cliente-ziv")
	t.Cleanup(fake.Close)
	ms, err := sso.NewForTest(ctx, "microsoft", fake.URL, "cliente-ziv", "segredo", srv.URL+"/api/sso/callback")
	if err != nil {
		t.Fatal(err)
	}
	p.mu.RLock()
	alfa, bravo := p.entries["alfa"], p.entries["bravo"]
	for _, e := range p.entries {
		e.h.SetSSOProviders(map[string]*sso.Provider{"microsoft": ms})
	}
	p.mu.RUnlock()
	if _, err := alfa.pool.Exec(ctx, `INSERT INTO sso_domains (domain, provider, tenant_id) VALUES ('alfa.com.br','microsoft','tid-alfa')`); err != nil {
		t.Fatal(err)
	}

	finish := func(b *testBrowser, authURL string, claims map[string]any) string {
		t.Helper()
		code, err := fake.Authorize(authURL, claims)
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(authURL)
		st, loc := b.noFollow("/api/sso/callback?state=" + url.QueryEscape(u.Query().Get("state")) + "&code=" + url.QueryEscape(code))
		if st != http.StatusFound {
			t.Fatalf("callback = %d", st)
		}
		return loc
	}

	// Started at the main entry, it opens Alfa's session (Alfa's cookie path).
	ana := browser(t, srv.URL)
	st, authURL := ana.noFollow("/api/sso/microsoft/start?purpose=login&volta=/apps")
	if st != http.StatusFound {
		t.Fatalf("start = %d", st)
	}
	if loc := finish(ana, authURL, map[string]any{"tid": "tid-alfa", "oid": "o-ana", "preferred_username": "Ana@Alfa.com.br", "name": "Ana"}); loc != "/w/alfa/" {
		t.Fatalf("redirect %q", loc)
	}
	var status struct {
		Person *struct {
			Email string `json:"email"`
		} `json:"person"`
	}
	if err := json.Unmarshal(ana.want("GET", "/w/alfa/api/auth/status", nil, 200), &status); err != nil || status.Person == nil || status.Person.Email != "ana@alfa.com.br" {
		t.Fatalf("alfa status %+v %v", status.Person, err)
	}
	status.Person = nil
	_ = json.Unmarshal(ana.want("GET", "/api/auth/status", nil, 200), &status)
	if status.Person != nil {
		t.Fatal("the principal must not get Alfa's session")
	}

	// Errors go back to the page of the company that started.
	other := browser(t, srv.URL)
	_, authURL = other.noFollow("/w/bravo/api/sso/microsoft/start?purpose=login")
	if loc := finish(other, authURL, map[string]any{"tid": "t9", "oid": "o", "preferred_username": "ze@ninguem.com"}); loc != "/w/bravo/entrar?sso=sem-empresa" {
		t.Fatalf("error redirect %q", loc)
	}

	// Bravo links its domain; the callback finishes it in Bravo.
	bia := browser(t, srv.URL)
	bia.want("POST", "/w/bravo/api/auth/login", map[string]string{"email": "bia@bravo.com.br", "password": "senha-dona-123"}, 200)
	var out struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(bia.want("POST", "/w/bravo/api/security/sso/link", map[string]string{"domain": "bravo.com.br", "provider": "microsoft"}, 200), &out); err != nil {
		t.Fatal(err)
	}
	if loc := finish(bia, out.URL, map[string]any{"tid": "tid-bravo", "oid": "o-bia", "preferred_username": "bia@bravo.com.br"}); loc != "/w/bravo/admin?sso=ligado" {
		t.Fatalf("link redirect %q", loc)
	}
	if d, ok, err := bravo.h.LinkedDomain(ctx, "bravo.com.br"); err != nil || !ok || d.TenantID != "tid-bravo" {
		t.Fatalf("bravo link %+v %v %v", d, ok, err)
	}

	// The callback lives only at the main address.
	if st, _ := bia.noFollow("/w/bravo/api/sso/callback?state=x&code=y"); st != http.StatusNotFound {
		t.Fatalf("company callback = %d", st)
	}
}

// A company that fails to load must not block Microsoft/Google sign-in for
// the others; linking a domain still stops on it (it might own the domain).
func TestSSOLoginSkipsBrokenCompany(t *testing.T) {
	p, pool, srv := testPortal(t)
	ctx := context.Background()
	browser(t, srv.URL).want("POST", "/api/auth/setup", map[string]any{"name": "Chefe", "email": "chefe@x.com", "password": "senha-chefe-123"}, 201)
	hash, err := bcrypt.GenerateFromPassword([]byte("senha-dona-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.create(ctx, "Bravo", "bravo", sqlc.Person{Name: "Bia", Email: "bia@bravo.com.br", PasswordHash: string(hash)}, false); err != nil {
		t.Fatal(err)
	}
	// Ordered before bravo, and impossible to load.
	if _, err := pool.Exec(ctx, `INSERT INTO public.workspace_registry(slug,name,schema_name,ready) VALUES('aaa-quebrada','Quebrada','quebrada',TRUE)`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(context.Background(), `DELETE FROM public.workspace_registry WHERE slug='aaa-quebrada'`)
	})
	fake := ssotest.New("microsoft", "cliente-ziv")
	t.Cleanup(fake.Close)
	ms, err := sso.NewForTest(ctx, "microsoft", fake.URL, "cliente-ziv", "segredo", srv.URL+"/api/sso/callback")
	if err != nil {
		t.Fatal(err)
	}
	p.mu.RLock()
	bravo := p.entries["bravo"]
	for _, e := range p.entries {
		e.h.SetSSOProviders(map[string]*sso.Provider{"microsoft": ms})
	}
	p.mu.RUnlock()
	if _, err := bravo.pool.Exec(ctx, `INSERT INTO sso_domains (domain, provider, tenant_id) VALUES ('bravo.com.br','microsoft','tid-bravo')`); err != nil {
		t.Fatal(err)
	}

	bia := browser(t, srv.URL)
	st, authURL := bia.noFollow("/api/sso/microsoft/start?purpose=login")
	if st != http.StatusFound {
		t.Fatalf("start = %d", st)
	}
	code, err := fake.Authorize(authURL, map[string]any{"tid": "tid-bravo", "oid": "o-bia", "preferred_username": "bia@bravo.com.br", "name": "Bia"})
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(authURL)
	if _, loc := bia.noFollow("/api/sso/callback?state=" + url.QueryEscape(u.Query().Get("state")) + "&code=" + url.QueryEscape(code)); loc != "/w/bravo/" {
		t.Fatalf("login with a broken company = %q", loc)
	}

	// Linking a domain no loaded company holds cannot be sure: it refuses.
	bia.want("POST", "/w/bravo/api/auth/login", map[string]string{"email": "bia@bravo.com.br", "password": "senha-dona-123"}, 200)
	bia.want("POST", "/w/bravo/api/security/sso/link", map[string]string{"domain": "nova.com.br", "provider": "microsoft"}, 500)
}

// Two companies that started linking the same domain: the first to finish
// keeps it, the second is told it is taken.
func TestSSOSecondCompanyCannotLinkSameDomain(t *testing.T) {
	p, _, srv := testPortal(t)
	ctx := context.Background()
	browser(t, srv.URL).want("POST", "/api/auth/setup", map[string]any{"name": "Chefe", "email": "chefe@x.com", "password": "senha-chefe-123"}, 201)
	hash, err := bcrypt.GenerateFromPassword([]byte("senha-dona-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, slug, email string }{{"Alfa", "alfa", "ana@alfa.com.br"}, {"Bravo", "bravo", "bia@bravo.com.br"}} {
		if _, err := p.create(ctx, c.name, c.slug, sqlc.Person{Name: "Dona", Email: c.email, PasswordHash: string(hash)}, false); err != nil {
			t.Fatal(err)
		}
	}
	fake := ssotest.New("microsoft", "cliente-ziv")
	t.Cleanup(fake.Close)
	ms, err := sso.NewForTest(ctx, "microsoft", fake.URL, "cliente-ziv", "segredo", srv.URL+"/api/sso/callback")
	if err != nil {
		t.Fatal(err)
	}
	p.mu.RLock()
	alfa, bravo := p.entries["alfa"], p.entries["bravo"]
	for _, e := range p.entries {
		e.h.SetSSOProviders(map[string]*sso.Provider{"microsoft": ms})
	}
	p.mu.RUnlock()
	start := func(slug, email string) (*testBrowser, string) {
		b := browser(t, srv.URL)
		b.want("POST", "/w/"+slug+"/api/auth/login", map[string]string{"email": email, "password": "senha-dona-123"}, 200)
		var out struct {
			URL string `json:"url"`
		}
		if err := json.Unmarshal(b.want("POST", "/w/"+slug+"/api/security/sso/link", map[string]string{"domain": "dupla.com.br", "provider": "microsoft"}, 200), &out); err != nil {
			t.Fatal(err)
		}
		return b, out.URL
	}
	finish := func(b *testBrowser, authURL string) string {
		code, err := fake.Authorize(authURL, map[string]any{"tid": "tid-dupla", "oid": "o-x", "preferred_username": "ti@dupla.com.br"})
		if err != nil {
			t.Fatal(err)
		}
		u, _ := url.Parse(authURL)
		_, loc := b.noFollow("/api/sso/callback?state=" + url.QueryEscape(u.Query().Get("state")) + "&code=" + url.QueryEscape(code))
		return loc
	}
	ana, anaURL := start("alfa", "ana@alfa.com.br")
	bia, biaURL := start("bravo", "bia@bravo.com.br")
	if loc := finish(ana, anaURL); loc != "/w/alfa/admin?sso=ligado" {
		t.Fatalf("first link %q", loc)
	}
	if loc := finish(bia, biaURL); loc != "/w/bravo/admin?sso=dominio-ocupado" {
		t.Fatalf("second link %q", loc)
	}
	if _, ok, err := alfa.h.LinkedDomain(ctx, "dupla.com.br"); err != nil || !ok {
		t.Fatalf("alfa lost the domain: %v %v", ok, err)
	}
	if _, ok, _ := bravo.h.LinkedDomain(ctx, "dupla.com.br"); ok {
		t.Fatal("bravo linked a domain alfa holds")
	}
}
