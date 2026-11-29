package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"
)

type brokenMail struct{}

func (brokenMail) Send(context.Context, string, string, string) error { return errors.New("resend fora") }


type loginOut struct {
	NeedsCode bool   `json:"needs_code"`
	Challenge string `json:"challenge"`
	EmailHint string `json:"email_hint"`
	Email     string `json:"email"`
	Error     string `json:"error"`
}

// codeTeam: admin Henry and usuária Ana, mail on; returns a fresh browser for Ana.
func codeTeam(t *testing.T) (admin, ana *client, h *Handler, fm *fakeMail) {
	t.Helper()
	admin, h = newPoolClient(t)
	setupAdmin(t, admin)
	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	fm = &fakeMail{}
	h.mail = fm
	return admin, admin.fresh(), h, fm
}

func passwordLogin(c *client, email string) (int, loginOut) {
	var out loginOut
	st := c.do("POST", "/api/auth/login", map[string]string{"email": email, "password": "senha-forte-1"}, &out)
	return st, out
}

func lastCode(t *testing.T, fm *fakeMail) string {
	t.Helper()
	if len(fm.sent) == 0 {
		t.Fatal("no e-mail sent")
	}
	code := sixDigits.FindString(fm.sent[len(fm.sent)-1].text)
	if code == "" {
		t.Fatalf("no code in %q", fm.sent[len(fm.sent)-1].text)
	}
	return code
}

func wrongCode(code string) string {
	if code == "000000" {
		return "111111"
	}
	return "000000"
}

func TestLoginAsksCodeOnNewBrowser(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	st, out := passwordLogin(ana, "ana@exemplo.com")
	if st != 200 || !out.NeedsCode || out.Challenge == "" || out.EmailHint == "" || out.EmailHint == "ana@exemplo.com" {
		t.Fatalf("login = %d %+v", st, out)
	}
	if loggedIn(ana) {
		t.Fatal("session opened before the code")
	}
	if len(fm.sent) != 1 || fm.sent[0].to != "ana@exemplo.com" {
		t.Fatalf("mail %+v", fm.sent)
	}
	lastCode(t, fm)
}

func TestLoginCodeOpensSessionAndRemembersBrowser(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	_, out := passwordLogin(ana, "ana@exemplo.com")
	var p personJSON
	if st := ana.do("POST", "/api/auth/login/code", map[string]string{"challenge": out.Challenge, "code": lastCode(t, fm)}, &p); st != 200 || p.Email != "ana@exemplo.com" {
		t.Fatalf("confirm = %d %+v", st, p)
	}
	if !loggedIn(ana) {
		t.Fatal("no session after the code")
	}
	ana.do("POST", "/api/auth/logout", nil, nil)
	st, again := passwordLogin(ana, "ana@exemplo.com")
	if st != 200 || again.NeedsCode || again.Email != "ana@exemplo.com" {
		t.Fatalf("known browser asked again: %d %+v", st, again)
	}
	if len(fm.sent) != 1 {
		t.Fatalf("known browser got another e-mail: %d", len(fm.sent))
	}
	// Another browser is asked.
	if _, other := passwordLogin(ana.fresh(), "ana@exemplo.com"); !other.NeedsCode {
		t.Fatal("new browser not asked")
	}
}

func TestLoginCodeWrongFiveTimesBlocks(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	_, out := passwordLogin(ana, "ana@exemplo.com")
	code := lastCode(t, fm)
	for i := 0; i < 5; i++ {
		if st := ana.do("POST", "/api/auth/login/code", map[string]string{"challenge": out.Challenge, "code": wrongCode(code)}, nil); st != http.StatusUnauthorized {
			t.Fatalf("wrong try %d = %d", i, st)
		}
	}
	if st := ana.do("POST", "/api/auth/login/code", map[string]string{"challenge": out.Challenge, "code": code}, nil); st != http.StatusUnauthorized {
		t.Fatalf("right code after 5 wrong = %d", st)
	}
	if loggedIn(ana) {
		t.Fatal("signed in after 5 wrong tries")
	}
}

func TestLoginCodeExpires(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	_, out := passwordLogin(ana, "ana@exemplo.com")
	exec(t, `UPDATE login_challenges SET expires_at = now() - interval '1 minute'`)
	if st := ana.do("POST", "/api/auth/login/code", map[string]string{"challenge": out.Challenge, "code": lastCode(t, fm)}, nil); st != http.StatusUnauthorized {
		t.Fatalf("expired = %d", st)
	}
}

func TestLoginCodeSingleUse(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	_, out := passwordLogin(ana, "ana@exemplo.com")
	body := map[string]string{"challenge": out.Challenge, "code": lastCode(t, fm)}
	if st := ana.do("POST", "/api/auth/login/code", body, nil); st != 200 {
		t.Fatalf("first = %d", st)
	}
	if st := ana.fresh().do("POST", "/api/auth/login/code", body, nil); st != http.StatusUnauthorized {
		t.Fatalf("replay = %d", st)
	}
}

func TestLoginCodeRefusedWhenDisabledMeanwhile(t *testing.T) {
	admin, ana, _, fm := codeTeam(t)
	_, out := passwordLogin(ana, "ana@exemplo.com")
	if st := admin.do("POST", fmt.Sprintf("/api/people/%d/disable", personID(t, "ana@exemplo.com")), nil, nil); st != 200 {
		t.Fatalf("disable = %d", st)
	}
	if st := ana.do("POST", "/api/auth/login/code", map[string]string{"challenge": out.Challenge, "code": lastCode(t, fm)}, nil); st != http.StatusUnauthorized {
		t.Fatalf("disabled confirm = %d", st)
	}
	if loggedIn(ana) {
		t.Fatal("disabled person signed in")
	}
}

func TestLoginWithoutMailSkipsCode(t *testing.T) {
	_, ana, h, _ := codeTeam(t)
	h.mail = nil
	st, out := passwordLogin(ana, "ana@exemplo.com")
	if st != 200 || out.NeedsCode || !loggedIn(ana) {
		t.Fatalf("login without mail = %d %+v", st, out)
	}
}

func TestLoginMailFailureNoSession(t *testing.T) {
	_, ana, h, _ := codeTeam(t)
	h.mail = brokenMail{}
	st, out := passwordLogin(ana, "ana@exemplo.com")
	if st != http.StatusBadGateway || out.Error != "Não consegui enviar o código. Tente de novo." || loggedIn(ana) {
		t.Fatalf("broken mail = %d %+v", st, out)
	}
}

func TestResendCodeLimit(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	_, out := passwordLogin(ana, "ana@exemplo.com")
	first := lastCode(t, fm)
	for i := 0; i < 5; i++ {
		if st := ana.do("POST", "/api/auth/login/code/resend", map[string]string{"challenge": out.Challenge}, nil); st != http.StatusNoContent {
			t.Fatalf("resend %d = %d", i, st)
		}
	}
	if st := ana.do("POST", "/api/auth/login/code/resend", map[string]string{"challenge": out.Challenge}, nil); st != http.StatusTooManyRequests {
		t.Fatalf("6th resend = %d", st)
	}
	latest := lastCode(t, fm)
	if latest != first {
		if st := ana.do("POST", "/api/auth/login/code", map[string]string{"challenge": out.Challenge, "code": first}, nil); st != http.StatusUnauthorized {
			t.Fatalf("old code after resend = %d", st)
		}
	}
	if st := ana.do("POST", "/api/auth/login/code", map[string]string{"challenge": out.Challenge, "code": latest}, nil); st != 200 {
		t.Fatalf("latest code = %d", st)
	}
}

func trustedCount(t *testing.T) int {
	t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(), `SELECT count(*) FROM trusted_browsers`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func confirmLogin(t *testing.T, c *client, fm *fakeMail, email string) {
	t.Helper()
	_, out := passwordLogin(c, email)
	if !out.NeedsCode {
		t.Fatalf("expected code step: %+v", out)
	}
	if st := c.do("POST", "/api/auth/login/code", map[string]string{"challenge": out.Challenge, "code": lastCode(t, fm)}, nil); st != 200 {
		t.Fatalf("confirm = %d", st)
	}
}

func TestForgetBrowsersOnDisableAndEndSessions(t *testing.T) {
	admin, ana, _, fm := codeTeam(t)
	confirmLogin(t, ana, fm, "ana@exemplo.com")
	if trustedCount(t) != 1 {
		t.Fatal("browser not remembered")
	}
	id := personID(t, "ana@exemplo.com")
	if st := admin.do("POST", fmt.Sprintf("/api/people/%d/sessions/end", id), nil, nil); st != http.StatusNoContent {
		t.Fatalf("end = %d", st)
	}
	if trustedCount(t) != 0 {
		t.Fatal("ending all sessions kept the known browser")
	}
	confirmLogin(t, ana, fm, "ana@exemplo.com")
	admin.do("POST", fmt.Sprintf("/api/people/%d/disable", id), nil, nil)
	if trustedCount(t) != 0 {
		t.Fatal("disable kept the known browser")
	}
}

func TestEndOtherSessionsForgetsOtherBrowsers(t *testing.T) {
	_, ana, _, fm := codeTeam(t)
	confirmLogin(t, ana, fm, "ana@exemplo.com")
	other := ana.fresh()
	confirmLogin(t, other, fm, "ana@exemplo.com")
	if st := ana.do("POST", "/api/me/sessions/others/end", nil, nil); st != http.StatusNoContent {
		t.Fatalf("end others = %d", st)
	}
	other.do("POST", "/api/auth/logout", nil, nil)
	if _, out := passwordLogin(other, "ana@exemplo.com"); !out.NeedsCode {
		t.Fatal("the other browser stayed known")
	}
	ana.do("POST", "/api/auth/logout", nil, nil)
	if _, out := passwordLogin(ana, "ana@exemplo.com"); out.NeedsCode {
		t.Fatal("this browser was forgotten")
	}
}

func TestAuthStatusMailEnabled(t *testing.T) {
	admin, _, h, _ := codeTeam(t)
	var st struct {
		MailEnabled bool `json:"mail_enabled"`
	}
	admin.do("GET", "/api/auth/status", nil, &st)
	if !st.MailEnabled {
		t.Fatal("mail_enabled false with a sender")
	}
	h.mail = nil
	admin.do("GET", "/api/auth/status", nil, &st)
	if st.MailEnabled {
		t.Fatal("mail_enabled true without a sender")
	}
}
