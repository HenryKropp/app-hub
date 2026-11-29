package handler

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

type reviewPersonJSON struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	RoleName    string  `json:"role_name"`
	Login       string  `json:"login"`
	LastLoginAt *string `json:"last_login_at"`
	Decision    *string `json:"decision"`
}

type reviewStateJSON struct {
	Due            bool    `json:"due"`
	DueAt          string  `json:"due_at"`
	LastFinishedAt *string `json:"last_finished_at"`
	Open           *struct {
		ID     int64              `json:"id"`
		People []reviewPersonJSON `json:"people"`
	} `json:"open"`
}

func reviewState(t *testing.T, c *client) reviewStateJSON {
	t.Helper()
	var s reviewStateJSON
	if st := c.do("GET", "/api/access-review", nil, &s); st != http.StatusOK {
		t.Fatalf("GET access-review = %d", st)
	}
	return s
}

func startReview(t *testing.T, c *client) int64 {
	t.Helper()
	var out struct {
		ID int64 `json:"id"`
	}
	if st := c.do("POST", "/api/access-review", nil, &out); st != http.StatusCreated {
		t.Fatalf("start review = %d", st)
	}
	return out.ID
}

func decide(c *client, review, person int64, decision string) (int, string) {
	var out struct {
		Error string `json:"error"`
	}
	st := c.do("PUT", fmt.Sprintf("/api/access-review/%d/people/%d", review, person), map[string]string{"decision": decision}, &out)
	return st, out.Error
}

func TestAccessReviewDueAfter90Days(t *testing.T) {
	admin, _ := newPoolClient(t)
	setupAdmin(t, admin)
	if s := reviewState(t, admin); s.Due || s.Open != nil || s.LastFinishedAt != nil {
		t.Fatalf("new company must not be due: %+v", s)
	}
	exec(t, `UPDATE people SET created_at = now() - interval '91 days'`)
	s := reviewState(t, admin)
	if !s.Due {
		t.Fatalf("company created 91 days ago must be due: %+v", s)
	}
	due, err := time.Parse(time.RFC3339Nano, s.DueAt)
	if err != nil || time.Since(due) < 23*time.Hour {
		t.Fatalf("due_at = %q (%v)", s.DueAt, err)
	}
}

func TestAccessReviewFlow(t *testing.T) {
	admin, _ := newPoolClient(t)
	setupAdmin(t, admin)
	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	createPersonAs(t, admin, "Bia", "bia@exemplo.com", "usuario")
	bia := admin.fresh()
	loginAs(t, bia, "bia@exemplo.com")
	ana := admin.fresh()
	exec(t, `UPDATE people SET created_at = now() - interval '91 days'`)

	id := startReview(t, admin)
	if st := admin.do("POST", "/api/access-review", nil, nil); st != http.StatusConflict {
		t.Fatalf("second start = %d, want 409", st)
	}
	s := reviewState(t, admin)
	if s.Open == nil || s.Open.ID != id || len(s.Open.People) != 3 {
		t.Fatalf("open review: %+v", s.Open)
	}
	for _, p := range s.Open.People {
		if p.Login != "senha" || p.Decision != nil || p.RoleName == "" {
			t.Fatalf("person row: %+v", p)
		}
		if p.Email == "bia@exemplo.com" && p.LastLoginAt == nil {
			t.Fatal("Bia logged in: last_login_at must be set")
		}
	}

	henryID, anaID, biaID := personID(t, "henry@exemplo.com"), personID(t, "ana@exemplo.com"), personID(t, "bia@exemplo.com")
	if st, msg := decide(admin, id, henryID, "talvez"); st != http.StatusBadRequest {
		t.Fatalf("bad decision = %d %q", st, msg)
	}
	// A "remover" by mistake is undone by "continua": the person signs in again.
	if st, msg := decide(admin, id, anaID, "remove"); st != http.StatusOK {
		t.Fatalf("remove Ana = %d %q", st, msg)
	}
	if st, msg := decide(admin, id, anaID, "keep"); st != http.StatusOK {
		t.Fatalf("keep Ana = %d %q", st, msg)
	}
	loginAs(t, ana, "ana@exemplo.com")
	if st, msg := decide(admin, id, henryID, "keep"); st != http.StatusOK {
		t.Fatalf("keep Henry = %d %q", st, msg)
	}
	if st, msg := decide(admin, id, biaID, "remove"); st != http.StatusOK {
		t.Fatalf("remove Bia = %d %q", st, msg)
	}
	if loggedIn(bia) {
		t.Fatal("removed person must lose her session")
	}
	// Bia stays in the open review with her decision although now disabled.
	s = reviewState(t, admin)
	if len(s.Open.People) != 3 {
		t.Fatalf("people after remove: %+v", s.Open.People)
	}
	if st := admin.do("POST", fmt.Sprintf("/api/access-review/%d/finish", id), nil, nil); st != http.StatusOK {
		t.Fatalf("finish = %d", st)
	}
	s = reviewState(t, admin)
	if s.Due || s.Open != nil || s.LastFinishedAt == nil {
		t.Fatalf("after finish: %+v", s)
	}
	if st, _ := decide(admin, id, anaID, "remove"); st != http.StatusConflict {
		t.Fatalf("decide on finished review = %d, want 409", st)
	}
	if st := admin.fresh().do("POST", "/api/auth/login", map[string]string{"email": "bia@exemplo.com", "password": "senha-forte-1"}, nil); st != http.StatusUnauthorized {
		t.Fatalf("removed person login = %d", st)
	}
}

func TestAccessReviewFinishNeedsAllDecisions(t *testing.T) {
	admin, _ := newPoolClient(t)
	setupAdmin(t, admin)
	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	createPersonAs(t, admin, "Bia", "bia@exemplo.com", "usuario")
	id := startReview(t, admin)
	if st, _ := decide(admin, id, personID(t, "ana@exemplo.com"), "keep"); st != http.StatusOK {
		t.Fatalf("keep = %d", st)
	}
	var out struct {
		Error string `json:"error"`
	}
	if st := admin.do("POST", fmt.Sprintf("/api/access-review/%d/finish", id), nil, &out); st != http.StatusBadRequest || out.Error != "Falta decidir sobre 2 pessoas." {
		t.Fatalf("finish = %d %q", st, out.Error)
	}
	if s := reviewState(t, admin); s.Open == nil {
		t.Fatal("review must stay open")
	}
	// Nobody loses access for lack of a decision.
	loginAs(t, admin.fresh(), "bia@exemplo.com")
}

func TestAccessReviewCannotRemoveSelf(t *testing.T) {
	admin, _ := newPoolClient(t)
	setupAdmin(t, admin)
	id := startReview(t, admin)
	st, msg := decide(admin, id, personID(t, "henry@exemplo.com"), "remove")
	if st != http.StatusBadRequest || msg == "" {
		t.Fatalf("remove self = %d %q", st, msg)
	}
	if !loggedIn(admin) {
		t.Fatal("admin must stay signed in")
	}
}

func TestAccessReviewExportCSV(t *testing.T) {
	admin, _ := newPoolClient(t)
	setupAdmin(t, admin)
	createPersonAs(t, admin, "Bia", "bia@exemplo.com", "usuario")
	id := startReview(t, admin)
	decide(admin, id, personID(t, "henry@exemplo.com"), "keep")
	decide(admin, id, personID(t, "bia@exemplo.com"), "remove")
	if st := admin.do("POST", fmt.Sprintf("/api/access-review/%d/finish", id), nil, nil); st != http.StatusOK {
		t.Fatalf("finish = %d", st)
	}
	st, hdr, body := admin.getContent(fmt.Sprintf("/api/access-review/%d/export", id))
	if st != http.StatusOK || !strings.HasPrefix(hdr.Get("Content-Type"), "text/csv") || !strings.Contains(hdr.Get("Content-Disposition"), "attachment") {
		t.Fatalf("export = %d %v", st, hdr)
	}
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if strings.TrimSpace(lines[0]) != "nome,email,cargo,decisao,decidido_por,decidido_em" || len(lines) != 3 {
		t.Fatalf("csv:\n%s", body)
	}
	if !strings.Contains(body, "Bia,bia@exemplo.com,Usuário,remover,Henry,") || !strings.Contains(body, "Henry,henry@exemplo.com,Administrador,continua,Henry,") {
		t.Fatalf("csv rows:\n%s", body)
	}
	if st, _, _ := admin.getContent("/api/access-review/999/export"); st != http.StatusNotFound {
		t.Fatalf("missing review export = %d", st)
	}
}

func TestAccessReviewNeedsManagePeople(t *testing.T) {
	admin, _ := newPoolClient(t)
	setupAdmin(t, admin)
	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	id := startReview(t, admin)
	ana := admin.fresh()
	loginAs(t, ana, "ana@exemplo.com")
	if st := ana.do("GET", "/api/access-review", nil, nil); st != http.StatusForbidden {
		t.Fatalf("GET = %d", st)
	}
	if st := ana.do("POST", "/api/access-review", nil, nil); st != http.StatusForbidden {
		t.Fatalf("POST = %d", st)
	}
	if st, _ := decide(ana, id, personID(t, "henry@exemplo.com"), "remove"); st != http.StatusForbidden {
		t.Fatalf("PUT = %d", st)
	}
	if st := ana.do("POST", fmt.Sprintf("/api/access-review/%d/finish", id), nil, nil); st != http.StatusForbidden {
		t.Fatalf("finish = %d", st)
	}
	if st, _, _ := ana.getContent(fmt.Sprintf("/api/access-review/%d/export", id)); st != http.StatusForbidden {
		t.Fatalf("export = %d", st)
	}
}

func TestRemindAccessReviewOnce(t *testing.T) {
	admin, h := newPoolClient(t)
	setupAdmin(t, admin)
	createPersonAs(t, admin, "Caio", "caio@exemplo.com", "admin")
	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	ctx := context.Background()

	// No mail sender: nothing happens and nothing breaks.
	exec(t, `UPDATE people SET created_at = now() - interval '91 days'`)
	h.remindAccessReview(ctx, time.Now())

	fm := &fakeMail{}
	h.mail = fm
	exec(t, `UPDATE people SET created_at = now()`)
	h.remindAccessReview(ctx, time.Now())
	if len(fm.sent) != 0 {
		t.Fatalf("not due yet, sent %d", len(fm.sent))
	}
	exec(t, `UPDATE people SET created_at = now() - interval '91 days'`)
	h.remindAccessReview(ctx, time.Now())
	h.remindAccessReview(ctx, time.Now())
	if len(fm.sent) != 2 {
		t.Fatalf("want one e-mail per manager, got %+v", fm.sent)
	}
	to := map[string]bool{}
	for _, m := range fm.sent {
		to[m.to] = true
		if !strings.Contains(m.subject, "revisão de acessos") {
			t.Fatalf("subject %q", m.subject)
		}
	}
	if !to["henry@exemplo.com"] || !to["caio@exemplo.com"] {
		t.Fatalf("recipients %v", to)
	}
}
