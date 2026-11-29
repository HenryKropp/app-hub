package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

// doUA is c.do with a chosen User-Agent, to tell browsers apart.
func (c *client) doUA(ua, method, path string, body, out any) int {
	c.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req, err := http.NewRequest(method, c.srv.URL+path, &buf)
	if err != nil {
		c.t.Fatal(err)
	}
	req.Header.Set("User-Agent", ua)
	resp, err := c.c.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

type deviceJSON struct {
	ID        int64  `json:"id"`
	UserAgent string `json:"user_agent"`
	IP        string `json:"ip"`
	Method    string `json:"method"`
	Current   bool   `json:"current"`
}

func loggedIn(c *client) bool {
	var st struct {
		Person *personJSON `json:"person"`
	}
	c.do("GET", "/api/auth/status", nil, &st)
	return st.Person != nil
}

func TestMySessionsListsDevices(t *testing.T) {
	c := newClient(t, false)
	setupAdmin(t, c)
	createPersonAs(t, c, "Ana", "ana@exemplo.com", "usuario")
	a1, a2 := c.fresh(), c.fresh()
	login := map[string]string{"email": "ana@exemplo.com", "password": "senha-forte-1"}
	if st := a1.doUA("Firefox-Teste", "POST", "/api/auth/login", login, nil); st != 200 {
		t.Fatalf("login 1 = %d", st)
	}
	if st := a2.doUA("Chrome-Teste", "POST", "/api/auth/login", login, nil); st != 200 {
		t.Fatalf("login 2 = %d", st)
	}
	var list []deviceJSON
	if st := a1.do("GET", "/api/me/sessions", nil, &list); st != 200 {
		t.Fatalf("list = %d", st)
	}
	if len(list) != 2 {
		t.Fatalf("got %d sessions: %+v", len(list), list)
	}
	current := 0
	agents := map[string]bool{}
	for _, d := range list {
		if d.Current {
			current++
			if d.UserAgent != "Firefox-Teste" {
				t.Fatalf("current is %q", d.UserAgent)
			}
		}
		if d.Method != "password" {
			t.Fatalf("method %q", d.Method)
		}
		agents[d.UserAgent] = true
	}
	if current != 1 || !agents["Chrome-Teste"] {
		t.Fatalf("list %+v", list)
	}
}

func TestEndOneOfMySessions(t *testing.T) {
	c := newClient(t, false)
	setupAdmin(t, c)
	createPersonAs(t, c, "Ana", "ana@exemplo.com", "usuario")
	a1, a2 := c.fresh(), c.fresh()
	loginAs(t, a1, "ana@exemplo.com")
	loginAs(t, a2, "ana@exemplo.com")
	var list []deviceJSON
	a1.do("GET", "/api/me/sessions", nil, &list)
	var other, adminSession int64
	for _, d := range list {
		if !d.Current {
			other = d.ID
		}
	}
	var adminList []deviceJSON
	c.do("GET", "/api/me/sessions", nil, &adminList)
	adminSession = adminList[0].ID
	if st := a1.do("DELETE", fmt.Sprintf("/api/me/sessions/%d", adminSession), nil, nil); st != http.StatusNotFound {
		t.Fatalf("ending someone else's session = %d", st)
	}
	if !loggedIn(c) {
		t.Fatal("admin lost the session")
	}
	if st := a1.do("DELETE", fmt.Sprintf("/api/me/sessions/%d", other), nil, nil); st != http.StatusNoContent {
		t.Fatalf("end = %d", st)
	}
	if loggedIn(a2) {
		t.Fatal("ended browser still signed in")
	}
	if !loggedIn(a1) {
		t.Fatal("current browser lost its session")
	}
}

func TestEndOtherSessionsKeepsCurrent(t *testing.T) {
	c := newClient(t, false)
	setupAdmin(t, c)
	b := c.fresh()
	loginAs(t, b, "henry@exemplo.com")
	if st := c.do("POST", "/api/me/sessions/others/end", nil, nil); st != http.StatusNoContent {
		t.Fatalf("end others = %d", st)
	}
	if loggedIn(b) || !loggedIn(c) {
		t.Fatal("wrong sessions ended")
	}
}

func TestAdminEndsPersonSessions(t *testing.T) {
	c := newClient(t, false)
	setupAdmin(t, c)
	createPersonAs(t, c, "Ana", "ana@exemplo.com", "usuario")
	createPersonAs(t, c, "Bia", "bia@exemplo.com", "usuario")
	ana, bia := c.fresh(), c.fresh()
	loginAs(t, ana, "ana@exemplo.com")
	loginAs(t, bia, "bia@exemplo.com")
	if st := bia.do("POST", "/api/people/2/sessions/end", nil, nil); st != http.StatusForbidden {
		t.Fatalf("non-manager = %d", st)
	}
	if st := c.do("POST", "/api/people/2/sessions/end", nil, nil); st != http.StatusNoContent {
		t.Fatalf("admin end = %d", st)
	}
	if loggedIn(ana) {
		t.Fatal("Ana still signed in")
	}
	if !loggedIn(bia) || !loggedIn(c) {
		t.Fatal("others lost their sessions")
	}
}

func TestRoleChangeDropsSessions(t *testing.T) {
	c := newClient(t, false)
	setupAdmin(t, c)
	createPersonAs(t, c, "Ana", "ana@exemplo.com", "usuario")
	createPersonAs(t, c, "Caio", "caio@exemplo.com", "admin")
	ana := c.fresh()
	loginAs(t, ana, "ana@exemplo.com")
	if st := c.do("PUT", "/api/people/2", map[string]any{"role_id": 2}, nil); st != 200 {
		t.Fatalf("role change = %d", st)
	}
	if loggedIn(ana) {
		t.Fatal("session kept after role change")
	}
	// Changing one's own role keeps the current session.
	if st := c.do("PUT", "/api/people/1", map[string]any{"role_id": 2}, nil); st != 200 {
		t.Fatalf("own role change = %d", st)
	}
	if !loggedIn(c) {
		t.Fatal("own session dropped on own role change")
	}
}

func TestRoleUnchangedKeepsSessions(t *testing.T) {
	c := newClient(t, false)
	setupAdmin(t, c)
	createPersonAs(t, c, "Ana", "ana@exemplo.com", "usuario")
	ana := c.fresh()
	loginAs(t, ana, "ana@exemplo.com")
	if st := c.do("PUT", "/api/people/2", map[string]any{"role_id": 3}, nil); st != 200 {
		t.Fatalf("same role = %d", st)
	}
	if !loggedIn(ana) {
		t.Fatal("session dropped although the role did not change")
	}
}

func TestLastLoginAtSet(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	var set bool
	if err := testPool.QueryRow(context.Background(), `SELECT last_login_at IS NOT NULL FROM people WHERE id=1`).Scan(&set); err != nil {
		t.Fatal(err)
	}
	if !set {
		t.Fatal("last_login_at not written")
	}
}

// A manager cannot sign out someone with more permissions.
func TestEndSessionsRefusedForBiggerRole(t *testing.T) {
	c, _ := newPoolClient(t) // setRole writes through the pool
	setupAdmin(t, c)
	setRole(t, "criador", "manage_people")
	createPersonAs(t, c, "Bia", "bia@exemplo.com", "criador")
	createPersonAs(t, c, "Ana", "ana@exemplo.com", "usuario")
	bia, ana := c.fresh(), c.fresh()
	loginAs(t, bia, "bia@exemplo.com")
	loginAs(t, ana, "ana@exemplo.com")
	var out struct {
		Error string `json:"error"`
	}
	if st := bia.do("POST", fmt.Sprintf("/api/people/%d/sessions/end", personID(t, "henry@exemplo.com")), nil, &out); st != http.StatusForbidden || out.Error != "Você não pode encerrar as sessões de quem tem mais permissões que você." {
		t.Fatalf("end bigger = %d %q", st, out.Error)
	}
	if !loggedIn(c) {
		t.Fatal("the admin was signed out")
	}
	if st := bia.do("POST", fmt.Sprintf("/api/people/%d/sessions/end", personID(t, "ana@exemplo.com")), nil, nil); st != http.StatusNoContent {
		t.Fatalf("end ana = %d", st)
	}
	if loggedIn(ana) {
		t.Fatal("Ana still signed in")
	}
}
