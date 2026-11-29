package handler

import (
	"context"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var resetTokenRe = regexp.MustCompile(`/redefinir-senha#token=([A-Za-z0-9_-]+)`)

type forgotOut struct {
	Message string `json:"message"`
	Error   string `json:"error"`
}

func forgot(c *client, email string) (int, forgotOut) {
	var out forgotOut
	st := c.do("POST", "/api/auth/password/forgot", map[string]string{"email": email}, &out)
	return st, out
}

func lastResetToken(t *testing.T, fm *fakeMail) string {
	t.Helper()
	if len(fm.sent) == 0 {
		t.Fatal("no e-mail sent")
	}
	m := resetTokenRe.FindStringSubmatch(fm.sent[len(fm.sent)-1].text)
	if m == nil {
		t.Fatalf("no reset link in %q", fm.sent[len(fm.sent)-1].text)
	}
	return m[1]
}

func TestForgotPasswordSendsLink(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	st, out := forgot(ana, "ana@exemplo.com")
	if st != 200 || out.Message != forgotAnswer {
		t.Fatalf("forgot = %d %+v", st, out)
	}
	if len(fm.sent) != 1 || fm.sent[0].to != "ana@exemplo.com" {
		t.Fatalf("mail %+v", fm.sent)
	}
	if !strings.Contains(fm.sent[0].text, "http://hub.test/redefinir-senha#token=") {
		t.Fatalf("link not absolute: %q", fm.sent[0].text)
	}
	lastResetToken(t, fm)
	// Only the hash is stored.
	var n int
	if err := testPool.QueryRow(context.Background(), `SELECT count(*) FROM password_resets WHERE token=$1`, lastResetToken(t, fm)).Scan(&n); err != nil || n != 0 {
		t.Fatalf("raw token stored: %d %v", n, err)
	}
}

func TestForgotPasswordUnknownEmailSameAnswer(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	st1, out1 := forgot(ana, "ana@exemplo.com")
	st2, out2 := forgot(ana, "ninguem@exemplo.com")
	if st1 != st2 || out1 != out2 {
		t.Fatalf("answers differ: %d %+v vs %d %+v", st1, out1, st2, out2)
	}
	if len(fm.sent) != 1 {
		t.Fatalf("mail for unknown: %+v", fm.sent)
	}
}

func TestForgotPasswordNormalizesEmail(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	if st, _ := forgot(ana, "  Henry@Exemplo.com "); st != 200 {
		t.Fatalf("forgot = %d", st)
	}
	if len(fm.sent) != 1 || fm.sent[0].to != "henry@exemplo.com" {
		t.Fatalf("mail %+v", fm.sent)
	}
}

func TestResetPasswordSetsAndEndsSessions(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	other := ana.fresh()
	confirmLogin(t, other, fm, "ana@exemplo.com")
	if !loggedIn(other) || trustedCount(t) != 1 {
		t.Fatal("setup: other browser not signed in")
	}
	forgot(ana, "ana@exemplo.com")
	token := lastResetToken(t, fm)
	var p personJSON
	if st := ana.do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "senha-nova-22"}, &p); st != 200 || p.Email != "ana@exemplo.com" {
		t.Fatalf("reset = %d %+v", st, p)
	}
	if !loggedIn(ana) {
		t.Fatal("reset did not open a session")
	}
	if loggedIn(other) {
		t.Fatal("other browser still signed in")
	}
	if trustedCount(t) != 1 { // only the browser that used the link
		t.Fatalf("trusted browsers = %d", trustedCount(t))
	}
	notice := fm.sent[len(fm.sent)-1]
	if notice.to != "ana@exemplo.com" || !strings.Contains(notice.text, "Sua senha foi trocada") {
		t.Fatalf("notice %+v", notice)
	}
	// Old password fails; new one works (this browser is known: no code).
	third := ana.fresh()
	if st, _ := passwordLogin(third, "ana@exemplo.com"); st != 401 {
		t.Fatalf("old password = %d", st)
	}
	var out loginOut
	if st := ana.do("POST", "/api/auth/login", map[string]string{"email": "ana@exemplo.com", "password": "senha-nova-22"}, &out); st != 200 || out.NeedsCode || out.Email != "ana@exemplo.com" {
		t.Fatalf("new password = %d %+v", st, out)
	}
}

func TestResetPasswordRules(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	forgot(ana, "ana@exemplo.com")
	token := lastResetToken(t, fm)
	if st := ana.do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "curta"}, nil); st != 400 {
		t.Fatalf("short password = %d", st)
	}
	// A refused password does not burn the link.
	if st := ana.do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "senha-nova-22"}, nil); st != 200 {
		t.Fatalf("reset after short = %d", st)
	}
}

func TestResetTokenSingleUseAndExpires(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	forgot(ana, "ana@exemplo.com")
	token := lastResetToken(t, fm)
	body := map[string]string{"token": token, "password": "senha-nova-22"}
	if st := ana.do("POST", "/api/auth/password/reset", body, nil); st != 200 {
		t.Fatalf("first = %d", st)
	}
	var out forgotOut
	if st := ana.fresh().do("POST", "/api/auth/password/reset", body, &out); st != 400 || out.Error == "" {
		t.Fatalf("replay = %d %+v", st, out)
	}
	forgot(ana, "ana@exemplo.com")
	token = lastResetToken(t, fm)
	exec(t, `UPDATE password_resets SET expires_at = now() - interval '1 minute'`)
	if st := ana.fresh().do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "senha-nova-33"}, nil); st != 400 {
		t.Fatalf("expired = %d", st)
	}
}

func TestResetRefusedForDisabled(t *testing.T) {
	admin, ana, _, fm := codeTeam(t)
	forgot(ana, "ana@exemplo.com")
	token := lastResetToken(t, fm)
	exec(t, `UPDATE people SET disabled_at = now() WHERE email = 'ana@exemplo.com'`)
	if st := ana.do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "senha-nova-22"}, nil); st != 400 {
		t.Fatalf("disabled reset = %d", st)
	}
	if loggedIn(ana) {
		t.Fatal("disabled person signed in")
	}
	// A disabled person gets no link either.
	n := len(fm.sent)
	forgot(admin.fresh(), "ana@exemplo.com")
	if len(fm.sent) != n {
		t.Fatal("link sent to disabled person")
	}
}

func TestForgotLimitPerEmail(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	for i := 0; i < 4; i++ {
		if st, out := forgot(ana, "ana@exemplo.com"); st != 200 || out.Message != forgotAnswer {
			t.Fatalf("forgot %d = %d %+v", i, st, out)
		}
	}
	if len(fm.sent) != 3 {
		t.Fatalf("e-mails = %d", len(fm.sent))
	}
}

func TestForgotWithoutMail(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	h.mail = nil
	st, out := forgot(c.fresh(), "henry@exemplo.com")
	if st != 503 || out.Error != "O envio de e-mail não está ligado. Peça ao administrador da sua empresa." {
		t.Fatalf("forgot = %d %+v", st, out)
	}
	var e forgotOut
	if st := c.fresh().do("POST", "/api/entry/password/forgot", map[string]string{"email": "henry@exemplo.com"}, &e); st != 503 || e.Error != out.Error {
		t.Fatalf("entry forgot = %d %+v", st, e)
	}
}

func TestEntryForgotSingleCompany(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	var out forgotOut
	if st := ana.do("POST", "/api/entry/password/forgot", map[string]string{"email": "ana@exemplo.com"}, &out); st != 200 || out.Message != forgotAnswer {
		t.Fatalf("entry forgot = %d %+v", st, out)
	}
	lastResetToken(t, fm)
}

func TestChangePassword(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	confirmLogin(t, ana, fm, "ana@exemplo.com")
	other := ana.fresh()
	confirmLogin(t, other, fm, "ana@exemplo.com")
	if trustedCount(t) != 2 {
		t.Fatalf("trusted = %d", trustedCount(t))
	}
	var out forgotOut
	if st := ana.do("POST", "/api/me/password", map[string]string{"current": "errada-123", "password": "senha-nova-22"}, &out); st != 400 || out.Error == "" {
		t.Fatalf("wrong current = %d %+v", st, out)
	}
	if st := ana.do("POST", "/api/me/password", map[string]string{"current": "senha-forte-1", "password": "curta"}, nil); st != 400 {
		t.Fatalf("short new = %d", st)
	}
	n := len(fm.sent)
	if st := ana.do("POST", "/api/me/password", map[string]string{"current": "senha-forte-1", "password": "senha-nova-22"}, nil); st != 204 {
		t.Fatalf("change = %d", st)
	}
	if !loggedIn(ana) || loggedIn(other) {
		t.Fatal("current session must stay, other must end")
	}
	if trustedCount(t) != 1 {
		t.Fatalf("trusted after change = %d", trustedCount(t))
	}
	if len(fm.sent) != n+1 || !strings.Contains(fm.sent[n].text, "Sua senha foi trocada") {
		t.Fatalf("notice %+v", fm.sent)
	}
	var lo loginOut
	if st := ana.do("POST", "/api/auth/login", map[string]string{"email": "ana@exemplo.com", "password": "senha-nova-22"}, &lo); st != 200 || lo.NeedsCode {
		t.Fatalf("login with new = %d %+v", st, lo)
	}
	if st := ana.fresh().do("POST", "/api/me/password", map[string]string{"current": "x", "password": "senha-nova-33"}, nil); st != 401 {
		t.Fatalf("anonymous change = %d", st)
	}
}

func TestChangePasswordWithoutPassword(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	confirmLogin(t, ana, fm, "ana@exemplo.com")
	exec(t, `UPDATE people SET password_hash = '' WHERE email = 'ana@exemplo.com'`)
	var out forgotOut
	if st := ana.do("POST", "/api/me/password", map[string]string{"current": "", "password": "senha-nova-22"}, &out); st != 400 || out.Error != `Você ainda não tem senha. Use "Esqueci minha senha" para criar uma.` {
		t.Fatalf("no password = %d %+v", st, out)
	}
}

func TestSSOOnlyPersonCreatesPasswordByReset(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	exec(t, `UPDATE people SET password_hash = '' WHERE email = 'ana@exemplo.com'`)
	forgot(ana, "ana@exemplo.com")
	token := lastResetToken(t, fm)
	if st := ana.do("POST", "/api/auth/password/reset", map[string]string{"token": token, "password": "senha-nova-22"}, nil); st != 200 {
		t.Fatalf("reset = %d", st)
	}
	var lo loginOut
	if st := ana.do("POST", "/api/auth/login", map[string]string{"email": "ana@exemplo.com", "password": "senha-nova-22"}, &lo); st != 200 || lo.Email != "ana@exemplo.com" {
		t.Fatalf("login = %d %+v", st, lo)
	}
}

// slowMail takes its time, like a slow e-mail provider.
type slowMail struct {
	mu   sync.Mutex
	sent []string
}

func (s *slowMail) Send(_ context.Context, to, _, _ string) error {
	time.Sleep(500 * time.Millisecond)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, to)
	return nil
}

// The forgot answer must not wait for the e-mail: otherwise a real account
// answers slower than an unknown one and the timing reveals it.
func TestForgotDoesNotWaitForMail(t *testing.T) {
	_, ana, h, _ := codeTeam(t)
	sm := &slowMail{}
	h.mail = sm
	start := time.Now()
	resp, err := http.Post(ana.srv.URL+"/api/auth/password/forgot", "application/json", strings.NewReader(`{"email":"ana@exemplo.com"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if took := time.Since(start); resp.StatusCode != 200 || took > 300*time.Millisecond {
		t.Fatalf("forgot = %d in %v (must not wait for the e-mail)", resp.StatusCode, took)
	}
	h.WaitMail()
	sm.mu.Lock()
	defer sm.mu.Unlock()
	if len(sm.sent) != 1 || sm.sent[0] != "ana@exemplo.com" {
		t.Fatalf("mail %v", sm.sent)
	}
}
