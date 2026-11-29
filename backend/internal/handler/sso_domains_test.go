package handler

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/sso"
	"github.com/HenryKropp/app-hub/backend/internal/sso/ssotest"
)

// testProvider starts a fake provider of kind and builds the matching
// sso.Provider pointed at it.
func testProvider(t *testing.T, kind string) (*ssotest.Server, *sso.Provider) {
	t.Helper()
	srv := ssotest.New(kind, "cliente-ziv")
	t.Cleanup(srv.Close)
	p, err := sso.NewForTest(context.Background(), kind, srv.URL, "cliente-ziv", "segredo", "http://hub.test/api/sso/callback")
	if err != nil {
		t.Fatal(err)
	}
	return srv, p
}

type ssoSettingsJSON struct {
	Providers []string `json:"providers"`
	Domains   []struct {
		Domain   string    `json:"domain"`
		Provider string    `json:"provider"`
		Required bool      `json:"required"`
		LinkedAt time.Time `json:"linked_at"`
	} `json:"domains"`
}

func linkDomainRow(t *testing.T, domain, provider string) {
	t.Helper()
	exec(t, `INSERT INTO sso_domains (domain, provider, tenant_id) VALUES ($1, $2, 'tid-1')`, domain, provider)
}

func TestSSOSettingsNeedManagePeople(t *testing.T) {
	admin, h := newPoolClient(t)
	_, ms := testProvider(t, "microsoft")
	h.SetSSOProviders(map[string]*sso.Provider{"microsoft": ms})
	setupAdmin(t, admin)
	linkDomainRow(t, "exemplo.com", "microsoft")
	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	ana := admin.fresh()
	loginAs(t, ana, "ana@exemplo.com")

	calls := []struct {
		method, path string
		body         any
	}{
		{"GET", "/api/security/sso", nil},
		{"POST", "/api/security/sso/link", map[string]string{"domain": "outra.com", "provider": "microsoft"}},
		{"PUT", "/api/security/sso/domains/exemplo.com", map[string]bool{"required": true}},
		{"DELETE", "/api/security/sso/domains/exemplo.com", nil},
	}
	for _, c := range calls {
		if st := ana.do(c.method, c.path, c.body, nil); st != http.StatusForbidden {
			t.Errorf("%s %s as usuario = %d", c.method, c.path, st)
		}
		if st := admin.fresh().do(c.method, c.path, c.body, nil); st != http.StatusUnauthorized {
			t.Errorf("%s %s anonymous = %d", c.method, c.path, st)
		}
	}
	var n int
	if err := testPool.QueryRow(context.Background(), `SELECT count(*) FROM sso_domains WHERE domain='exemplo.com' AND NOT required`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("domain changed by someone without permission: n=%d err=%v", n, err)
	}
}

func TestSSOListsConfiguredProvidersOnly(t *testing.T) {
	admin, h := newPoolClient(t)
	setupAdmin(t, admin)

	var out ssoSettingsJSON
	if st := admin.do("GET", "/api/security/sso", nil, &out); st != http.StatusOK {
		t.Fatalf("get = %d", st)
	}
	if out.Providers == nil || len(out.Providers) != 0 || out.Domains == nil || len(out.Domains) != 0 {
		t.Fatalf("no keys should list nothing (as empty lists): %+v", out)
	}

	_, gp := testProvider(t, "google")
	h.SetSSOProviders(map[string]*sso.Provider{"google": gp})
	linkDomainRow(t, "exemplo.com", "google")
	out = ssoSettingsJSON{}
	if st := admin.do("GET", "/api/security/sso", nil, &out); st != http.StatusOK {
		t.Fatalf("get = %d", st)
	}
	if len(out.Providers) != 1 || out.Providers[0] != "google" {
		t.Fatalf("providers %v", out.Providers)
	}
	if len(out.Domains) != 1 || out.Domains[0].Domain != "exemplo.com" || out.Domains[0].Provider != "google" || out.Domains[0].Required || out.Domains[0].LinkedAt.IsZero() {
		t.Fatalf("domains %+v", out.Domains)
	}
	// A provider without keys cannot be used to link.
	if st := admin.do("POST", "/api/security/sso/link", map[string]string{"domain": "outra.com", "provider": "microsoft"}, nil); st != http.StatusBadRequest {
		t.Fatalf("link with unconfigured provider = %d", st)
	}
}

func TestSSOLinkReturnsStartURL(t *testing.T) {
	admin, h := newPoolClient(t)
	fake, ms := testProvider(t, "microsoft")
	h.SetSSOProviders(map[string]*sso.Provider{"microsoft": ms})
	me := setupAdmin(t, admin)

	var out struct {
		URL string `json:"url"`
	}
	if st := admin.do("POST", "/api/security/sso/link", map[string]string{"domain": "  @Empresa.COM.br ", "provider": "microsoft"}, &out); st != http.StatusOK {
		t.Fatalf("link = %d", st)
	}
	if !strings.HasPrefix(out.URL, fake.URL+"/") {
		t.Fatalf("url %q does not go to the provider", out.URL)
	}
	u, err := url.Parse(out.URL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	state := q.Get("state")
	if state == "" || q.Get("nonce") == "" || q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256" {
		t.Fatalf("url lacks state/nonce/PKCE: %s", out.URL)
	}
	if q.Get("redirect_uri") != "http://hub.test/api/sso/callback" {
		t.Fatalf("redirect %q", q.Get("redirect_uri"))
	}

	var purpose, company, domain, provider, nonce string
	var personID int64
	var expires time.Time
	err = testPool.QueryRow(context.Background(),
		`SELECT purpose, company, domain, provider, nonce, person_id, expires_at FROM sso_requests WHERE state=$1 AND used_at IS NULL`, sso.Hash(state)).
		Scan(&purpose, &company, &domain, &provider, &nonce, &personID, &expires)
	if err != nil {
		t.Fatalf("request row: %v", err)
	}
	if purpose != "link" || company != "principal" || domain != "empresa.com.br" || provider != "microsoft" || nonce != q.Get("nonce") || personID != me.ID {
		t.Fatalf("row purpose=%q company=%q domain=%q provider=%q person=%d", purpose, company, domain, provider, personID)
	}
	if d := time.Until(expires); d < 9*time.Minute || d > 11*time.Minute {
		t.Fatalf("expires in %v", d)
	}
	// The raw state is never stored.
	var raw int
	_ = testPool.QueryRow(context.Background(), `SELECT count(*) FROM sso_requests WHERE state=$1`, state).Scan(&raw)
	if raw != 0 {
		t.Fatal("raw state stored")
	}
	// The browser keeps the state in a short cookie for the callback.
	cb, _ := url.Parse(admin.srv.URL + "/api/sso/callback")
	found := false
	for _, c := range admin.c.Jar.Cookies(cb) {
		if c.Name == "hub_sso_state" && c.Value == state {
			found = true
		}
	}
	if !found {
		t.Fatal("hub_sso_state cookie not set")
	}

	// Personal e-mail domains and malformed ones are refused.
	for _, bad := range []string{"gmail.com", "Outlook.com", "hotmail.com", "live.com", "yahoo.com", "icloud.com", "semponto", "a@b.com", "", "ex ample.com", ".exemplo.com"} {
		if st := admin.do("POST", "/api/security/sso/link", map[string]string{"domain": bad, "provider": "microsoft"}, nil); st != http.StatusBadRequest {
			t.Errorf("domain %q = %d", bad, st)
		}
	}
}

func TestSSORequireDropsPasswordSessions(t *testing.T) {
	admin, h := newPoolClient(t)
	_, ms := testProvider(t, "microsoft")
	h.SetSSOProviders(map[string]*sso.Provider{"microsoft": ms})
	setupAdmin(t, admin) // Henry@exemplo.com manages people
	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	createPersonAs(t, admin, "Bia", "bia@fora.com", "usuario")
	createPersonAs(t, admin, "Caio", "caio@subexemplo.com", "usuario")
	linkDomainRow(t, "exemplo.com", "microsoft")

	login := map[string]string{"email": "Ana@Exemplo.com", "password": "senha-forte-1"}
	anaPwd, anaSSO := admin.fresh(), admin.fresh()
	if st := anaPwd.doUA("Senha", "POST", "/api/auth/login", login, nil); st != 200 {
		t.Fatalf("ana login %d", st)
	}
	if st := anaSSO.doUA("Microsoft", "POST", "/api/auth/login", login, nil); st != 200 {
		t.Fatalf("ana login %d", st)
	}
	anaInvite := admin.fresh()
	if st := anaInvite.doUA("Convite", "POST", "/api/auth/login", login, nil); st != 200 {
		t.Fatalf("ana login %d", st)
	}
	exec(t, `UPDATE sessions SET method='microsoft' WHERE user_agent='Microsoft'`)
	exec(t, `UPDATE sessions SET method='invite' WHERE user_agent='Convite'`)
	bia, caio := admin.fresh(), admin.fresh()
	loginAs(t, bia, "bia@fora.com")
	loginAs(t, caio, "caio@subexemplo.com")

	if st := admin.do("PUT", "/api/security/sso/domains/Exemplo.com", map[string]bool{"required": true}, nil); st != http.StatusNoContent {
		t.Fatalf("require = %d", st)
	}
	if loggedIn(anaPwd) {
		t.Fatal("ana's password session should end")
	}
	if loggedIn(anaInvite) {
		t.Fatal("ana's invitation session should end too (only SSO sessions stay)")
	}
	if !loggedIn(anaSSO) {
		t.Fatal("ana's Microsoft session should stay")
	}
	if !loggedIn(admin) {
		t.Fatal("the manager keeps the password session")
	}
	if !loggedIn(bia) || !loggedIn(caio) {
		t.Fatal("people outside the domain keep their sessions")
	}
	var out ssoSettingsJSON
	admin.do("GET", "/api/security/sso", nil, &out)
	if len(out.Domains) != 1 || !out.Domains[0].Required {
		t.Fatalf("domains %+v", out.Domains)
	}
	// Turning it off ends nothing, and the password works again.
	if st := admin.do("PUT", "/api/security/sso/domains/exemplo.com", map[string]bool{"required": false}, nil); st != http.StatusNoContent {
		t.Fatalf("unrequire = %d", st)
	}
	if !loggedIn(anaSSO) {
		t.Fatal("turning off should not end sessions")
	}
	loginAs(t, anaPwd, "ana@exemplo.com")
	if st := admin.do("PUT", "/api/security/sso/domains/nao-ligado.com", map[string]bool{"required": true}, nil); st != http.StatusNotFound {
		t.Fatalf("unknown domain = %d", st)
	}
}

func TestSSOUnlinkDomain(t *testing.T) {
	admin, _ := newPoolClient(t)
	setupAdmin(t, admin)
	linkDomainRow(t, "exemplo.com", "microsoft")
	linkDomainRow(t, "outra.com", "google")

	if st := admin.do("DELETE", "/api/security/sso/domains/EXEMPLO.com", nil, nil); st != http.StatusNoContent {
		t.Fatalf("unlink = %d", st)
	}
	var out ssoSettingsJSON
	admin.do("GET", "/api/security/sso", nil, &out)
	if len(out.Domains) != 1 || out.Domains[0].Domain != "outra.com" {
		t.Fatalf("domains %+v", out.Domains)
	}
	if st := admin.do("DELETE", "/api/security/sso/domains/exemplo.com", nil, nil); st != http.StatusNotFound {
		t.Fatalf("unlink twice = %d", st)
	}
}

func TestAuthStatusListsSSOProviders(t *testing.T) {
	c, h := newPoolClient(t)
	var out struct {
		SSOProviders []string `json:"sso_providers"`
	}
	if st := c.do("GET", "/api/auth/status", nil, &out); st != http.StatusOK {
		t.Fatalf("status = %d", st)
	}
	if out.SSOProviders == nil || len(out.SSOProviders) != 0 {
		t.Fatalf("no keys should answer an empty list: %#v", out.SSOProviders)
	}
	_, ms := testProvider(t, "microsoft")
	_, gp := testProvider(t, "google")
	h.SetSSOProviders(map[string]*sso.Provider{"microsoft": ms, "google": gp})
	out.SSOProviders = nil
	c.do("GET", "/api/auth/status", nil, &out)
	if len(out.SSOProviders) != 2 || out.SSOProviders[0] != "google" || out.SSOProviders[1] != "microsoft" {
		t.Fatalf("providers %v", out.SSOProviders)
	}
}

func TestInvitationPreviewSaysSSO(t *testing.T) {
	admin, h, _, _ := ssoTeam(t)
	invite := func(email string) string {
		var inv struct {
			URL string `json:"url"`
		}
		if st := admin.do("POST", "/api/membership/invitations", map[string]any{"email": email, "role_id": roleIDOf(t, "usuario")}, &inv); st != http.StatusCreated {
			t.Fatalf("invite %s = %d", email, st)
		}
		return inv.URL[strings.Index(inv.URL, "#token=")+len("#token="):]
	}
	type preview struct {
		Email       string `json:"email"`
		SSOProvider string `json:"sso_provider"`
		SSORequired bool   `json:"sso_required"`
	}
	var p preview
	if st := admin.fresh().do("POST", "/api/entry/invitations/preview", map[string]string{"token": invite("nova@exemplo.com")}, &p); st != http.StatusOK {
		t.Fatalf("preview = %d", st)
	}
	if p.SSOProvider != "microsoft" || p.SSORequired {
		t.Fatalf("linked domain preview %+v", p)
	}
	exec(t, `UPDATE sso_domains SET required=true WHERE domain='exemplo.com'`)
	p = preview{}
	admin.fresh().do("POST", "/api/entry/invitations/preview", map[string]string{"token": invite("bia@exemplo.com")}, &p)
	if p.SSOProvider != "microsoft" || !p.SSORequired {
		t.Fatalf("required domain preview %+v", p)
	}
	p = preview{}
	admin.fresh().do("POST", "/api/entry/invitations/preview", map[string]string{"token": invite("caio@fora.com")}, &p)
	if p.SSOProvider != "" || p.SSORequired {
		t.Fatalf("outside domain preview %+v", p)
	}
	// A linked domain whose provider has no keys on this server: password only.
	h.SetSSOProviders(nil)
	p = preview{}
	admin.fresh().do("POST", "/api/entry/invitations/preview", map[string]string{"token": invite("dani@exemplo.com")}, &p)
	if p.SSOProvider != "" || p.SSORequired {
		t.Fatalf("provider without keys preview %+v", p)
	}
}
