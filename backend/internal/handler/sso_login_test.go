package handler

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/sso"
	"github.com/HenryKropp/app-hub/backend/internal/sso/ssotest"
)

// ssoTeam: admin Henry@exemplo.com, usuária Ana (ana@exemplo.com), both
// providers configured, exemplo.com linked to Microsoft (tenant tid-1).
func ssoTeam(t *testing.T) (admin *client, h *Handler, ms, gs *ssotest.Server) {
	t.Helper()
	admin, h = newPoolClient(t)
	ms, mp := testProvider(t, "microsoft")
	gs, gp := testProvider(t, "google")
	h.SetSSOProviders(map[string]*sso.Provider{"microsoft": mp, "google": gp})
	setupAdmin(t, admin)
	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	linkDomainRow(t, "exemplo.com", "microsoft")
	return admin, h, ms, gs
}

func msClaims(email, oid string) map[string]any {
	return map[string]any{"tid": "tid-1", "oid": oid, "preferred_username": email, "name": "Pessoa " + oid}
}

func googleClaims(email, sub, hd string) map[string]any {
	return map[string]any{"sub": sub, "email": email, "email_verified": true, "hd": hd, "name": "Pessoa " + sub}
}

// getNoFollow GETs path with c's cookies and does not follow a redirect.
func getNoFollow(t *testing.T, c *client, path string) (int, string) {
	t.Helper()
	hc := &http.Client{Jar: c.c.Jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := hc.Get(c.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode, resp.Header.Get("Location")
}

// ssoStart opens the start route and returns the provider address.
func ssoStart(t *testing.T, c *client, path string) string {
	t.Helper()
	st, loc := getNoFollow(t, c, path)
	if st != http.StatusFound {
		t.Fatalf("start %s = %d (%s)", path, st, loc)
	}
	return loc
}

func stateOf(t *testing.T, authURL string) string {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("state")
}

// ssoFinish signs in at the fake provider with claims and calls the
// callback; it returns where the browser is sent.
func ssoFinish(t *testing.T, c *client, srv *ssotest.Server, authURL string, claims map[string]any) string {
	t.Helper()
	code, err := srv.Authorize(authURL, claims)
	if err != nil {
		t.Fatal(err)
	}
	st, loc := getNoFollow(t, c, "/api/sso/callback?state="+url.QueryEscape(stateOf(t, authURL))+"&code="+url.QueryEscape(code))
	if st != http.StatusFound {
		t.Fatalf("callback = %d", st)
	}
	return loc
}

func ssoLogin(t *testing.T, c *client, srv *ssotest.Server, claims map[string]any) string {
	t.Helper()
	return ssoFinish(t, c, srv, ssoStart(t, c, "/api/sso/"+srv.Kind+"/start?purpose=login"), claims)
}

func TestSSOLoginExistingPerson(t *testing.T) {
	admin, h, ms, _ := ssoTeam(t)
	fm := &fakeMail{}
	h.mail = fm
	ana := admin.fresh()

	if loc := ssoLogin(t, ana, ms, msClaims("ana@exemplo.com", "oid-ana")); loc != "/" {
		t.Fatalf("redirect %q", loc)
	}
	if !loggedIn(ana) {
		t.Fatal("ana should be signed in")
	}
	if len(fm.sent) != 0 {
		t.Fatalf("SSO must not ask the e-mail code: %+v", fm.sent)
	}
	if n := countRows(t, `SELECT count(*) FROM sessions s JOIN people p ON p.id=s.person_id WHERE p.email='ana@exemplo.com' AND s.method='microsoft'`); n != 1 {
		t.Fatalf("microsoft sessions = %d", n)
	}
	if n := countRows(t, `SELECT count(*) FROM people WHERE email='ana@exemplo.com' AND sso_subject='microsoft:tid-1:oid-ana'`); n != 1 {
		t.Fatal("subject not stored")
	}
	// The state cookie is cleared after use.
	cb, _ := url.Parse(ana.srv.URL + "/api/sso/callback")
	for _, c := range ana.c.Jar.Cookies(cb) {
		if c.Name == ssoStateCookie {
			t.Fatal("state cookie kept")
		}
	}
	// Only login and invite may start from a link; unknown providers go back with an error.
	if st, loc := getNoFollow(t, ana, "/api/sso/microsoft/start?purpose=link"); st != http.StatusFound || loc != "/acesso?sso=erro" {
		t.Fatalf("purpose=link start = %d %q", st, loc)
	}
	if st, loc := getNoFollow(t, ana, "/api/sso/facebook/start?purpose=login"); st != http.StatusFound || loc != "/acesso?sso=erro" {
		t.Fatalf("unknown provider = %d %q", st, loc)
	}
}

func TestSSOEmailCaseInsensitive(t *testing.T) {
	admin, _, ms, gs := ssoTeam(t)
	// An older account saved with capitals still matches.
	exec(t, `UPDATE people SET email='Ana.Souza@Exemplo.com' WHERE email='ana@exemplo.com'`)
	ana := admin.fresh()
	if loc := ssoLogin(t, ana, ms, msClaims("  ANA.SOUZA@EXEMPLO.COM ", "oid-ana")); loc != "/" {
		t.Fatalf("redirect %q", loc)
	}
	if !loggedIn(ana) {
		t.Fatal("ana should be signed in")
	}
	if n := countRows(t, `SELECT count(*) FROM people`); n != 2 {
		t.Fatalf("a second person was created: %d", n)
	}

	// Google: e-mail and hd in capitals.
	linkDomainRow(t, "gexemplo.com", "google")
	createPersonAs(t, admin, "Bia", "bia@gexemplo.com", "usuario")
	bia := admin.fresh()
	if loc := ssoLogin(t, bia, gs, googleClaims("Bia@GExemplo.com", "g-bia", "GExemplo.com")); loc != "/" {
		t.Fatalf("google redirect %q", loc)
	}
	if !loggedIn(bia) {
		t.Fatal("bia should be signed in")
	}
}

func TestSSOStateReplayRefused(t *testing.T) {
	admin, _, ms, _ := ssoTeam(t)
	ana := admin.fresh()
	authURL := ssoStart(t, ana, "/api/sso/microsoft/start?purpose=login")
	if loc := ssoFinish(t, ana, ms, authURL, msClaims("ana@exemplo.com", "oid-ana")); loc != "/" {
		t.Fatalf("first use %q", loc)
	}
	before := countRows(t, `SELECT count(*) FROM sessions`)

	// Same state again, with the cookie put back and a fresh code.
	other := admin.fresh()
	u, _ := url.Parse(other.srv.URL + "/api/sso/")
	other.c.Jar.SetCookies(u, []*http.Cookie{{Name: ssoStateCookie, Value: stateOf(t, authURL), Path: "/api/sso/"}})
	if loc := ssoFinish(t, other, ms, authURL, msClaims("ana@exemplo.com", "oid-ana")); loc != "/acesso?sso=expirado" {
		t.Fatalf("replay %q", loc)
	}
	if loggedIn(other) || countRows(t, `SELECT count(*) FROM sessions`) != before {
		t.Fatal("replay opened a session")
	}
}

func TestSSOStateCookieMismatchRefused(t *testing.T) {
	admin, _, ms, _ := ssoTeam(t)
	victim, attacker := admin.fresh(), admin.fresh()
	authURL := ssoStart(t, attacker, "/api/sso/microsoft/start?purpose=login")

	// Without the cookie (link sent to someone else).
	if loc := ssoFinish(t, victim, ms, authURL, msClaims("ana@exemplo.com", "oid-ana")); loc != "/acesso?sso=expirado" {
		t.Fatalf("no cookie %q", loc)
	}
	// With a cookie of another sign-in.
	ssoStart(t, victim, "/api/sso/microsoft/start?purpose=login")
	if loc := ssoFinish(t, victim, ms, authURL, msClaims("ana@exemplo.com", "oid-ana")); loc != "/acesso?sso=expirado" {
		t.Fatalf("other cookie %q", loc)
	}
	if loggedIn(victim) {
		t.Fatal("mismatched cookie opened a session")
	}
	// A refused attempt does not burn the real browser's sign-in.
	if loc := ssoFinish(t, attacker, ms, authURL, msClaims("ana@exemplo.com", "oid-ana")); loc != "/" {
		t.Fatalf("owner %q", loc)
	}
	// An expired request is refused.
	authURL = ssoStart(t, victim, "/api/sso/microsoft/start?purpose=login")
	exec(t, `UPDATE sso_requests SET expires_at = now() - interval '1 second' WHERE state=$1`, sso.Hash(stateOf(t, authURL)))
	if loc := ssoFinish(t, victim, ms, authURL, msClaims("ana@exemplo.com", "oid-ana")); loc != "/acesso?sso=expirado" {
		t.Fatalf("expired %q", loc)
	}
}

func TestSSOUnknownDomain(t *testing.T) {
	admin, _, ms, gs := ssoTeam(t)
	c := admin.fresh()
	if loc := ssoLogin(t, c, ms, map[string]any{"tid": "tid-9", "oid": "o1", "preferred_username": "ze@desconhecida.com", "name": "Zé"}); loc != "/acesso?sso=sem-empresa" {
		t.Fatalf("unknown domain %q", loc)
	}
	// A personal Google account (no hd).
	if loc := ssoLogin(t, c, gs, map[string]any{"sub": "g1", "email": "ze@gmail.com", "email_verified": true}); loc != "/acesso?sso=sem-empresa" {
		t.Fatalf("personal account %q", loc)
	}
	if loggedIn(c) || countRows(t, `SELECT count(*) FROM membership_requests`) != 0 {
		t.Fatal("unknown domain must not sign in nor create a request")
	}
}

func TestSSOWrongTenantRefused(t *testing.T) {
	admin, _, ms, _ := ssoTeam(t)
	c := admin.fresh()
	claims := msClaims("ana@exemplo.com", "oid-ana")
	claims["tid"] = "tid-outro"
	if loc := ssoLogin(t, c, ms, claims); loc != "/acesso?sso=sem-empresa" {
		t.Fatalf("wrong tenant %q", loc)
	}
	if loggedIn(c) {
		t.Fatal("wrong tenant signed in")
	}
}

func TestSSOWrongProviderRefused(t *testing.T) {
	admin, _, _, gs := ssoTeam(t)
	c := admin.fresh()
	if loc := ssoLogin(t, c, gs, googleClaims("ana@exemplo.com", "g-ana", "exemplo.com")); loc != "/acesso?sso=sem-empresa" {
		t.Fatalf("wrong provider %q", loc)
	}
	if loggedIn(c) {
		t.Fatal("wrong provider signed in")
	}
}

func TestSSODisabledPersonRefused(t *testing.T) {
	admin, _, ms, _ := ssoTeam(t)
	ana := admin.fresh()
	authURL := ssoStart(t, ana, "/api/sso/microsoft/start?purpose=login")
	// Disabled after the sign-in started.
	if st := admin.do("POST", fmt.Sprintf("/api/people/%d/disable", personID(t, "ana@exemplo.com")), nil, nil); st != http.StatusOK {
		t.Fatalf("disable = %d", st)
	}
	if loc := ssoFinish(t, ana, ms, authURL, msClaims("ana@exemplo.com", "oid-ana")); loc != "/acesso?sso=desativado" {
		t.Fatalf("disabled %q", loc)
	}
	if loggedIn(ana) {
		t.Fatal("disabled person signed in")
	}
}

func TestSSOSubjectBinding(t *testing.T) {
	admin, _, ms, _ := ssoTeam(t)
	ana1, ana2 := admin.fresh(), admin.fresh()
	if loc := ssoLogin(t, ana1, ms, msClaims("ana@exemplo.com", "oid-1")); loc != "/" {
		t.Fatalf("first %q", loc)
	}
	// Another account of the company reusing the e-mail.
	if loc := ssoLogin(t, ana2, ms, msClaims("ana@exemplo.com", "oid-2")); loc != "/acesso?sso=outra-identidade" {
		t.Fatalf("second identity %q", loc)
	}
	if loggedIn(ana2) {
		t.Fatal("second identity signed in")
	}
	id := personID(t, "ana@exemplo.com")
	release := fmt.Sprintf("/api/people/%d/sso/release", id)
	if st := ana1.do("POST", release, nil, nil); st != http.StatusForbidden {
		t.Fatalf("release as usuario = %d", st)
	}
	if st := admin.do("POST", "/api/people/9999/sso/release", nil, nil); st != http.StatusNotFound {
		t.Fatalf("release unknown = %d", st)
	}
	if st := admin.do("POST", release, nil, nil); st != http.StatusNoContent {
		t.Fatalf("release = %d", st)
	}
	if loggedIn(ana1) {
		t.Fatal("release should end ana's sessions")
	}
	if n := countRows(t, `SELECT count(*) FROM people WHERE id=$1 AND sso_subject IS NULL`, id); n != 1 {
		t.Fatal("subject not cleared")
	}
	var people []struct {
		Email     string `json:"email"`
		SSOLinked bool   `json:"sso_linked"`
	}
	if loc := ssoLogin(t, ana2, ms, msClaims("ana@exemplo.com", "oid-2")); loc != "/" {
		t.Fatalf("after release %q", loc)
	}
	admin.do("GET", "/api/people", nil, &people)
	for _, p := range people {
		if p.Email == "ana@exemplo.com" && !p.SSOLinked {
			t.Fatal("people list should say ana is linked")
		}
	}
}

func roleIDOf(t *testing.T, key string) int64 {
	t.Helper()
	var id int64
	if err := testPool.QueryRow(context.Background(), `SELECT id FROM roles WHERE key=$1`, key).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSSOInviteCreatesPersonWithRoleAndAreas(t *testing.T) {
	admin, h, ms, _ := ssoTeam(t)
	fm := &fakeMail{}
	h.mail = fm
	criador := roleIDOf(t, "criador")

	if st := admin.do("POST", "/api/membership/invitations", map[string]any{"email": "nova@exemplo.com", "role_id": criador, "area_ids": []int64{1, 99}}, nil); st != http.StatusBadRequest {
		t.Fatalf("unknown area = %d", st)
	}
	var inv struct {
		URL string `json:"url"`
	}
	if st := admin.do("POST", "/api/membership/invitations", map[string]any{"email": "Nova@Exemplo.com", "role_id": criador, "area_ids": []int64{1, 2}}, &inv); st != http.StatusCreated {
		t.Fatalf("invite = %d", st)
	}
	if len(fm.sent) != 1 || fm.sent[0].to != "nova@exemplo.com" || !strings.Contains(fm.sent[0].text, inv.URL) {
		t.Fatalf("invite e-mail %+v (url %s)", fm.sent, inv.URL)
	}
	token := inv.URL[strings.Index(inv.URL, "#token=")+len("#token="):]

	nova := admin.fresh()
	authURL := ssoStart(t, nova, "/api/sso/microsoft/start?purpose=invite&convite="+url.QueryEscape(token))
	if loc := ssoFinish(t, nova, ms, authURL, msClaims("nova@exemplo.com", "oid-nova")); loc != "/" {
		t.Fatalf("invite redirect %q", loc)
	}
	var st struct {
		Person *personJSON `json:"person"`
	}
	nova.do("GET", "/api/auth/status", nil, &st)
	if st.Person == nil || st.Person.RoleID != criador || len(st.Person.Areas) != 2 || st.Person.Name != "Pessoa oid-nova" {
		t.Fatalf("person %+v", st.Person)
	}
	if n := countRows(t, `SELECT count(*) FROM people WHERE email='nova@exemplo.com' AND password_hash='' AND sso_subject='microsoft:tid-1:oid-nova'`); n != 1 {
		t.Fatal("person not created without password and with subject")
	}
	if n := countRows(t, `SELECT count(*) FROM membership_invitations WHERE email='nova@exemplo.com' AND accepted_at IS NOT NULL`); n != 1 {
		t.Fatal("invitation not accepted")
	}

	// The password path of an invitation also places the person in the areas.
	inv.URL = ""
	if st := admin.do("POST", "/api/membership/invitations", map[string]any{"email": "bia@fora.com", "role_id": criador, "area_ids": []int64{2}}, &inv); st != http.StatusCreated {
		t.Fatalf("invite bia = %d", st)
	}
	token = inv.URL[strings.Index(inv.URL, "#token=")+len("#token="):]
	if st := admin.fresh().do("POST", "/api/entry/invitations/accept", map[string]string{"token": token, "name": "Bia", "password": "senha-forte-1"}, nil); st != http.StatusCreated {
		t.Fatalf("accept = %d", st)
	}
	if n := countRows(t, `SELECT count(*) FROM area_members m JOIN people p ON p.id=m.person_id WHERE p.email='bia@fora.com' AND m.area_id=2`); n != 1 {
		t.Fatal("password invitation lost the area")
	}
}

func TestSSOWithoutInviteCreatesRequest(t *testing.T) {
	admin, _, ms, _ := ssoTeam(t)
	c := admin.fresh()
	for i := 0; i < 2; i++ {
		if loc := ssoLogin(t, c, ms, map[string]any{"tid": "tid-1", "oid": "oid-novo", "preferred_username": "novo@exemplo.com", "name": "Novo Fulano"}); loc != "/acesso?sso=pedido" {
			t.Fatalf("request redirect %q", loc)
		}
	}
	if loggedIn(c) {
		t.Fatal("a request must not sign in")
	}
	if n := countRows(t, `SELECT count(*) FROM membership_requests WHERE email='novo@exemplo.com' AND name='Novo Fulano' AND via_sso='microsoft' AND status='pending'`); n != 1 {
		t.Fatalf("pending sso requests = %d", n)
	}
	if n := countRows(t, `SELECT count(*) FROM people WHERE email='novo@exemplo.com'`); n != 0 {
		t.Fatal("person created without approval")
	}
}

func TestApproveSSORequestCreatesPerson(t *testing.T) {
	admin, h, ms, _ := ssoTeam(t)
	fm := &fakeMail{}
	h.mail = fm
	c := admin.fresh()
	if loc := ssoLogin(t, c, ms, map[string]any{"tid": "tid-1", "oid": "oid-novo", "preferred_username": "novo@exemplo.com", "name": "Novo Fulano"}); loc != "/acesso?sso=pedido" {
		t.Fatalf("request %q", loc)
	}
	var reqID int64
	if err := testPool.QueryRow(context.Background(), `SELECT id FROM membership_requests WHERE email='novo@exemplo.com'`).Scan(&reqID); err != nil {
		t.Fatal(err)
	}
	usuario := roleIDOf(t, "usuario")
	var out struct {
		Created bool   `json:"created"`
		ID      int64  `json:"id"`
		URL     string `json:"url"`
	}
	if st := admin.do("POST", fmt.Sprintf("/api/membership/requests/%d/approve", reqID), map[string]any{"role_id": usuario, "area_ids": []int64{2}}, &out); st != http.StatusCreated {
		t.Fatalf("approve = %d", st)
	}
	if !out.Created || out.ID == 0 || out.URL != "" {
		t.Fatalf("approve answer %+v", out)
	}
	if n := countRows(t, `SELECT count(*) FROM people p JOIN area_members m ON m.person_id=p.id WHERE p.id=$1 AND p.name='Novo Fulano' AND p.role_id=$2 AND p.password_hash='' AND m.area_id=2`, out.ID, usuario); n != 1 {
		t.Fatal("person not created with role and area")
	}
	if n := countRows(t, `SELECT count(*) FROM membership_invitations`); n != 0 {
		t.Fatal("an SSO approval must not create an invitation")
	}
	if n := countRows(t, `SELECT count(*) FROM membership_requests WHERE id=$1 AND status='approved'`, reqID); n != 1 {
		t.Fatal("request not approved")
	}
	if len(fm.sent) != 1 || fm.sent[0].to != "novo@exemplo.com" || fm.sent[0].subject != "Seu acesso ao Ziv foi aprovado" {
		t.Fatalf("approval e-mail %+v", fm.sent)
	}
	if loc := ssoLogin(t, c, ms, map[string]any{"tid": "tid-1", "oid": "oid-novo", "preferred_username": "novo@exemplo.com"}); loc != "/" || !loggedIn(c) {
		t.Fatalf("after approval %q", loc)
	}

	// A request from the old form still produces an invitation.
	if st := admin.fresh().do("POST", "/api/entry/requests", map[string]string{"name": "Form", "email": "form@fora.com"}, nil); st != http.StatusOK {
		t.Fatalf("form request = %d", st)
	}
	if err := testPool.QueryRow(context.Background(), `SELECT id FROM membership_requests WHERE email='form@fora.com'`).Scan(&reqID); err != nil {
		t.Fatal(err)
	}
	out = struct {
		Created bool   `json:"created"`
		ID      int64  `json:"id"`
		URL     string `json:"url"`
	}{}
	if st := admin.do("POST", fmt.Sprintf("/api/membership/requests/%d/approve", reqID), map[string]any{"role_id": usuario}, &out); st != http.StatusCreated || out.URL == "" || out.Created {
		t.Fatalf("form approve = %d %+v", st, out)
	}
}

func TestSSORequiredBlocksPasswordLogin(t *testing.T) {
	admin, _, _, _ := ssoTeam(t)
	createPersonAs(t, admin, "Bia", "bia@fora.com", "usuario")
	linkDomainRow(t, "gexemplo.com", "google")
	createPersonAs(t, admin, "Caio", "caio@gexemplo.com", "usuario")
	exec(t, `UPDATE sso_domains SET required=TRUE`)

	var out struct {
		Error string `json:"error"`
	}
	if st := admin.fresh().do("POST", "/api/auth/login", map[string]string{"email": "Ana@Exemplo.com", "password": "senha-forte-1"}, &out); st != http.StatusForbidden || out.Error != "Sua empresa pede para entrar com Microsoft." {
		t.Fatalf("ana password login = %d %q", st, out.Error)
	}
	out.Error = ""
	if st := admin.fresh().do("POST", "/api/auth/login", map[string]string{"email": "caio@gexemplo.com", "password": "senha-forte-1"}, &out); st != http.StatusForbidden || out.Error != "Sua empresa pede para entrar com Google." {
		t.Fatalf("caio password login = %d %q", st, out.Error)
	}
	// A wrong password still answers the usual 401 (nothing revealed).
	if st := admin.fresh().do("POST", "/api/auth/login", map[string]string{"email": "ana@exemplo.com", "password": "errada-123"}, nil); st != http.StatusUnauthorized {
		t.Fatalf("wrong password = %d", st)
	}
	// The manager and the outsider keep the password.
	loginAs(t, admin.fresh(), "henry@exemplo.com")
	loginAs(t, admin.fresh(), "bia@fora.com")
}

func TestSSORequiredBlocksReset(t *testing.T) {
	admin, h, _, _ := ssoTeam(t)
	fm := &fakeMail{}
	h.mail = fm
	forgot := func(email string) {
		t.Helper()
		if st := admin.fresh().do("POST", "/api/auth/password/forgot", map[string]string{"email": email}, nil); st != http.StatusOK {
			t.Fatalf("forgot %s = %d", email, st)
		}
	}
	// A link asked before the domain became required stops working.
	forgot("ana@exemplo.com")
	if len(fm.sent) != 1 {
		t.Fatalf("e-mails %d", len(fm.sent))
	}
	text := fm.sent[0].text
	token := text[strings.Index(text, "#token=")+len("#token="):]
	token = strings.Fields(token)[0]
	exec(t, `UPDATE sso_domains SET required=TRUE`)
	if st := admin.fresh().do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "nova-senha-1"}, nil); st != http.StatusBadRequest {
		t.Fatalf("old link after required = %d", st)
	}
	forgot("ana@exemplo.com")
	if len(fm.sent) != 1 {
		t.Fatal("required person got a reset e-mail")
	}
	forgot("henry@exemplo.com")
	if len(fm.sent) != 2 {
		t.Fatal("the manager must still get a reset e-mail")
	}
}

func TestSSOVoltaOnlyInternal(t *testing.T) {
	admin, _, ms, _ := ssoTeam(t)
	cases := map[string]string{
		"/apps/3?aba=x":    "/apps/3?aba=x",
		"//evil.com":       "/",
		"https://evil.com": "/",
		"/\\evil.com":      "/",
		"apps":             "/",
	}
	for volta, want := range cases {
		c := admin.fresh()
		authURL := ssoStart(t, c, "/api/sso/microsoft/start?purpose=login&volta="+url.QueryEscape(volta))
		if loc := ssoFinish(t, c, ms, authURL, msClaims("ana@exemplo.com", "oid-ana")); loc != want {
			t.Errorf("volta %q → %q, want %q", volta, loc, want)
		}
	}
}

func TestSSOLinkFlow(t *testing.T) {
	admin, h, ms, _ := ssoTeam(t)
	me := personID(t, "henry@exemplo.com")
	link := func(domain string) string {
		t.Helper()
		var out struct {
			URL string `json:"url"`
		}
		if st := admin.do("POST", "/api/security/sso/link", map[string]string{"domain": domain, "provider": "microsoft"}, &out); st != http.StatusOK {
			t.Fatalf("link %s = %d", domain, st)
		}
		return out.URL
	}
	henry := func(email string) map[string]any {
		return map[string]any{"tid": "tid-nova", "oid": "oid-henry", "preferred_username": email, "name": "Henry"}
	}

	if loc := ssoFinish(t, admin, ms, link("nova.com.br"), henry("Henry@Nova.com.br")); loc != "/admin?sso=ligado" {
		t.Fatalf("link %q", loc)
	}
	if n := countRows(t, `SELECT count(*) FROM sso_domains WHERE domain='nova.com.br' AND provider='microsoft' AND tenant_id='tid-nova' AND linked_by=$1`, me); n != 1 {
		t.Fatal("domain not linked with tenant")
	}

	if loc := ssoFinish(t, admin, ms, link("outra.com.br"), henry("henry@nova.com.br")); loc != "/admin?sso=dominio-diferente" {
		t.Fatalf("mismatch %q", loc)
	}
	if n := countRows(t, `SELECT count(*) FROM sso_domains WHERE domain='outra.com.br'`); n != 0 {
		t.Fatal("mismatched domain linked")
	}

	// Another company takes the domain while the manager is at the provider.
	authURL := link("ocupado.com")
	other := New(h.q, h.cfg)
	h.SetWorkspace(WorkspaceOptions{Slug: "principal", SSOCompany: func(ctx context.Context, d string, _ bool) (*Handler, error) {
		if d == "ocupado.com" {
			return other, nil
		}
		if _, ok, err := h.LinkedDomain(ctx, d); err != nil || !ok {
			return nil, err
		}
		return h, nil
	}})
	if loc := ssoFinish(t, admin, ms, authURL, henry("henry@ocupado.com")); loc != "/admin?sso=dominio-ocupado" {
		t.Fatalf("taken %q", loc)
	}
	if n := countRows(t, `SELECT count(*) FROM sso_domains WHERE domain='ocupado.com'`); n != 0 {
		t.Fatal("taken domain linked")
	}
}

func TestSSOCallbackAudited(t *testing.T) {
	admin, _, ms, _ := ssoTeam(t)
	exec(t, `DELETE FROM security_audit WHERE action LIKE 'sso.%'`)
	c := admin.fresh()
	ssoLogin(t, c, ms, msClaims("ana@exemplo.com", "oid-ana"))
	ssoLogin(t, admin.fresh(), ms, map[string]any{"tid": "tid-9", "oid": "o", "preferred_username": "ze@desconhecida.com"})
	if n := countRows(t, `SELECT count(*) FROM security_audit WHERE action='sso.ok' AND actor_id=$1 AND route='GET /api/sso/callback' AND status=302`, personID(t, "ana@exemplo.com")); n != 1 {
		t.Fatalf("sso.ok rows = %d", n)
	}
	if n := countRows(t, `SELECT count(*) FROM security_audit WHERE action='sso.sem-empresa' AND actor_id IS NULL AND status=302`); n != 1 {
		t.Fatalf("sso.sem-empresa rows = %d", n)
	}
}

func TestCreateWorkspaceWithoutPassword(t *testing.T) {
	admin, h := newPoolClient(t)
	setupAdmin(t, admin)
	h.SetWorkspace(WorkspaceOptions{Slug: "principal", Create: func(context.Context, string, string, sqlc.Person, bool) (string, error) {
		t.Fatal("company created without a password")
		return "", nil
	}})
	exec(t, `UPDATE people SET password_hash=''`)
	var out struct {
		Error string `json:"error"`
	}
	if st := admin.do("POST", "/api/workspaces", map[string]string{"name": "Nova", "slug": "nova-empresa", "password": ""}, &out); st != http.StatusBadRequest ||
		out.Error != "Para criar outra empresa, crie uma senha antes (Esqueci minha senha) ou use o cadastro na entrada principal." {
		t.Fatalf("create = %d %q", st, out.Error)
	}
}

// inviteToken invites email with the role key and answers the raw token.
func inviteToken(t *testing.T, admin *client, email, role string) string {
	t.Helper()
	var inv struct {
		URL string `json:"url"`
	}
	if st := admin.do("POST", "/api/membership/invitations", map[string]any{"email": email, "role_id": roleIDOf(t, role)}, &inv); st != http.StatusCreated {
		t.Fatalf("invite %s = %d", email, st)
	}
	return inv.URL[strings.Index(inv.URL, "#token=")+len("#token="):]
}

// A required domain also closes the password path of an invitation, except
// for a role that manages people; e-mails outside the domain still accept.
func TestAcceptInvitationRespectsRequiredSSO(t *testing.T) {
	admin, _, _, _ := ssoTeam(t)
	linkDomainRow(t, "gexemplo.com", "google")
	exec(t, `UPDATE sso_domains SET required=TRUE`)
	accept := func(token string) (int, string) {
		var out struct {
			Error string `json:"error"`
		}
		st := admin.fresh().do("POST", "/api/entry/invitations/accept", map[string]string{"token": token, "name": "Nova", "password": "senha-forte-1"}, &out)
		return st, out.Error
	}
	if st, msg := accept(inviteToken(t, admin, "nova@exemplo.com", "usuario")); st != http.StatusForbidden || msg != "Sua empresa pede para aceitar o convite com Microsoft." {
		t.Fatalf("required microsoft accept = %d %q", st, msg)
	}
	if st, msg := accept(inviteToken(t, admin, "gil@gexemplo.com", "usuario")); st != http.StatusForbidden || msg != "Sua empresa pede para aceitar o convite com Google." {
		t.Fatalf("required google accept = %d %q", st, msg)
	}
	if n := countRows(t, `SELECT count(*) FROM people WHERE email IN ('nova@exemplo.com','gil@gexemplo.com')`); n != 0 {
		t.Fatal("refused invitation created a person")
	}
	if st, msg := accept(inviteToken(t, admin, "chefe@exemplo.com", "admin")); st != http.StatusCreated {
		t.Fatalf("manager accept = %d %q", st, msg)
	}
	if st, msg := accept(inviteToken(t, admin, "bia@fora.com", "usuario")); st != http.StatusCreated {
		t.Fatalf("outsider accept = %d %q", st, msg)
	}
}

// A manager cannot release the company account of someone with more
// permissions.
func TestSSOReleaseRefusedForBiggerRole(t *testing.T) {
	admin, _, _, _ := ssoTeam(t)
	setRole(t, "criador", "manage_people")
	createPersonAs(t, admin, "Bia", "bia@exemplo.com", "criador")
	bia := admin.fresh()
	loginAs(t, bia, "bia@exemplo.com")
	henry := personID(t, "henry@exemplo.com")
	exec(t, `UPDATE people SET sso_subject='microsoft:tid-1:oid-henry' WHERE id=$1`, henry)
	var out struct {
		Error string `json:"error"`
	}
	if st := bia.do("POST", fmt.Sprintf("/api/people/%d/sso/release", henry), nil, &out); st != http.StatusForbidden || out.Error != "Você não pode liberar a conta de quem tem mais permissões que você." {
		t.Fatalf("release bigger = %d %q", st, out.Error)
	}
	if n := countRows(t, `SELECT count(*) FROM people WHERE id=$1 AND sso_subject IS NOT NULL`, henry); n != 1 {
		t.Fatal("subject released")
	}
	if !loggedIn(admin) {
		t.Fatal("henry signed out")
	}
	ana := personID(t, "ana@exemplo.com")
	if st := bia.do("POST", fmt.Sprintf("/api/people/%d/sso/release", ana), nil, nil); st != http.StatusNoContent {
		t.Fatalf("release ana = %d", st)
	}
}

// Linking a domain takes a lock on the domain in the principal database,
// so two companies linking it at once cannot both pass the check.
func TestSSOLinkDomainWaitsForDomainLock(t *testing.T) {
	_, h, _, _ := ssoTeam(t)
	ctx := context.Background()
	conn, err := testPool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext('sso_domain:'||$1))`, "nova.com.br"); err != nil {
		t.Fatal(err)
	}
	locked := true
	defer func() {
		if locked {
			conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtext('sso_domain:'||$1))`, "nova.com.br")
		}
	}()
	done := make(chan string, 1)
	go func() {
		done <- h.ssoLinkDomain(ctx, sso.Identity{Provider: "microsoft", TenantID: "tid-nova", Domain: "nova.com.br", Email: "henry@nova.com.br"},
			ssoRequest{Purpose: "link", Domain: "nova.com.br", PersonID: personID(t, "henry@exemplo.com")})
	}()
	select {
	case got := <-done:
		t.Fatalf("link finished (%s) while another link held the domain", got)
	case <-time.After(400 * time.Millisecond):
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_unlock(hashtext('sso_domain:'||$1))`, "nova.com.br"); err != nil {
		t.Fatal(err)
	}
	locked = false
	select {
	case got := <-done:
		if got != ssoLinked {
			t.Fatalf("link = %s", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("link never finished")
	}
}
