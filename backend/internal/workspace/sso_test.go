package workspace

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"testing"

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

	if h, err := p.ssoCompany(ctx, "alfa.com.br"); err != nil || h != alfa.h {
		t.Fatalf("alfa.com.br -> %p (alfa %p), err %v", h, alfa.h, err)
	}
	if h, err := p.ssoCompany(ctx, "x.com"); err != nil || h != principal.h {
		t.Fatalf("x.com -> %p (principal %p), err %v", h, principal.h, err)
	}
	if h, err := p.ssoCompany(ctx, "ninguem.com"); err != nil || h != nil {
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
