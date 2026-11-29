package handler

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"
)

// fakeEgress records what the API asked the server to refresh.
type fakeEgress struct {
	refreshed []int64
	restarts  int
}

func (f *fakeEgress) RefreshRules(_ context.Context, appID int64) error {
	f.refreshed = append(f.refreshed, appID)
	return nil
}
func (f *fakeEgress) RestartCompany(context.Context) error { f.restarts++; return nil }

type sitesPage struct {
	Block        bool   `json:"block"`
	TestNewSites string `json:"test_new_sites"`
	Forbidden    []struct {
		Host string `json:"host"`
		Note string `json:"note"`
	} `json:"forbidden"`
	Undecided []struct {
		AppID   int64  `json:"app_id"`
		AppName string `json:"app_name"`
		Host    string `json:"host"`
	} `json:"undecided"`
}

type appSite struct {
	Host     string     `json:"host"`
	Status   string     `json:"status"`
	Origins  []string   `json:"origins"`
	LastAt   *time.Time `json:"last_at"`
	BytesOut int64      `json:"bytes_out"`
	BytesIn  int64      `json:"bytes_in"`
	Blocked  int64      `json:"blocked"`
}

func allowedSites(t *testing.T, id int64) []string {
	t.Helper()
	var out []string
	if err := testPool.QueryRow(context.Background(), `SELECT COALESCE((SELECT external_domains FROM app_security WHERE app_id=$1), '{}')`, id).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func auditHas(t *testing.T, action string) bool {
	t.Helper()
	var n int
	_ = testPool.QueryRow(context.Background(), `SELECT count(*) FROM security_audit WHERE action = $1`, action).Scan(&n)
	return n > 0
}

func useSite(t *testing.T, id int64, host, origin, decision string) {
	t.Helper()
	exec(t, `INSERT INTO app_site_use (app_id, host, port, origin, day, decision, connections, bytes_out, bytes_in, first_at, last_at)
		VALUES ($1, $2, 443, $3, current_date, $4, 2, 100, 900, now(), now())`, id, host, origin, decision)
}

func TestSitesNeedPermission(t *testing.T) {
	_, _, ana, _, _ := govTeam(t)
	if code := ana.do("GET", "/api/governance/sites", nil, nil); code != http.StatusForbidden {
		t.Fatalf("get %d", code)
	}
	if code := ana.do("POST", "/api/governance/sites/forbidden", map[string]string{"host": "wetransfer.com"}, nil); code != http.StatusForbidden {
		t.Fatalf("forbid %d", code)
	}
	if code := ana.do("PUT", "/api/governance/sites/settings", map[string]any{"block": true, "test_new_sites": "wait"}, nil); code != http.StatusForbidden {
		t.Fatalf("settings %d", code)
	}
}

func TestSitesForbidAndSettings(t *testing.T) {
	h, admin, _, _, _ := govTeam(t)
	f := &fakeEgress{}
	h.SetEgress(f)
	if code := admin.do("POST", "/api/governance/sites/forbidden", map[string]string{"host": "WeTransfer.com", "note": "envio de arquivos"}, nil); code != http.StatusOK {
		t.Fatalf("forbid %d", code)
	}
	if code := admin.do("POST", "/api/governance/sites/forbidden", map[string]string{"host": "https://x.com/a"}, nil); code != http.StatusBadRequest {
		t.Fatalf("bad host %d", code)
	}
	var p sitesPage
	admin.do("GET", "/api/governance/sites", nil, &p)
	if len(p.Forbidden) != 1 || p.Forbidden[0].Host != "wetransfer.com" || p.Forbidden[0].Note != "envio de arquivos" {
		t.Fatalf("%+v", p)
	}
	if !auditHas(t, "site proibido: wetransfer.com") || !slices.Contains(f.refreshed, 0) {
		t.Fatalf("audit or refresh missing %+v", f)
	}
	if code := admin.do("DELETE", "/api/governance/sites/forbidden/wetransfer.com", nil, nil); code != http.StatusOK {
		t.Fatalf("remove %d", code)
	}
	admin.do("GET", "/api/governance/sites", nil, &p)
	if len(p.Forbidden) != 0 || !auditHas(t, "site não é mais proibido: wetransfer.com") {
		t.Fatalf("%+v", p)
	}
	// The company switch: a new company starts blocked.
	if !p.Block || p.TestNewSites != "wait" {
		t.Fatalf("defaults %+v", p)
	}
	if code := admin.do("PUT", "/api/governance/sites/settings", map[string]any{"block": false, "test_new_sites": "pass"}, nil); code != http.StatusOK {
		t.Fatalf("settings %d", code)
	}
	admin.do("GET", "/api/governance/sites", nil, &p)
	if p.Block || p.TestNewSites != "pass" || f.restarts != 1 || !auditHas(t, "trava de sites desligada") {
		t.Fatalf("%+v %+v", p, f)
	}
	if code := admin.do("PUT", "/api/governance/sites/settings", map[string]any{"block": false, "test_new_sites": "talvez"}, nil); code != http.StatusBadRequest {
		t.Fatalf("bad choice %d", code)
	}
}

func TestSitesITCanWriteWhenOn(t *testing.T) {
	_, admin, _, bia, _ := govTeam(t)
	setRole(t, "usuario", "approve_it")
	if code := bia.do("POST", "/api/governance/sites/forbidden", map[string]string{"host": "wetransfer.com"}, nil); code != http.StatusForbidden {
		t.Fatalf("TI off %d", code)
	}
	exec(t, "UPDATE security_settings SET it_approval = TRUE")
	if code := bia.do("POST", "/api/governance/sites/forbidden", map[string]string{"host": "wetransfer.com"}, nil); code != http.StatusOK {
		t.Fatalf("TI on %d", code)
	}
	_ = admin
}

func TestAppSitesThreeStates(t *testing.T) {
	h, admin, ana, _, leo := govTeam(t)
	h.SetEgress(&fakeEgress{})
	id := importFiles(t, ana, map[string]string{"main.py": "print(1)"})
	leo.do("POST", approvalPath(approvals(t, leo)[0].ID, "approve"), areaOnly, nil)
	exec(t, `INSERT INTO forbidden_sites (host) VALUES ('wetransfer.com')`)
	useSite(t, id, "api.x.com", "servidor", "passou")
	useSite(t, id, "www.wetransfer.com", "pc", "barrado_proibido")
	useSite(t, id, "novo.com", "teste", "barrado_fora_da_lista")
	if code := admin.do("POST", appPath(id, "/sites/allow"), map[string]string{"host": "api.x.com"}, nil); code != http.StatusOK {
		t.Fatalf("allow %d", code)
	}
	admin.do("POST", appPath(id, "/sites/allow"), map[string]string{"host": "nunca-usado.com"}, nil)
	if code := admin.do("POST", appPath(id, "/sites/allow"), map[string]string{"host": "www.wetransfer.com"}, nil); code != http.StatusUnprocessableEntity {
		t.Fatalf("allow forbidden %d", code)
	}
	var page struct {
		Sites []appSite `json:"sites"`
	}
	if code := ana.do("GET", appPath(id, "/sites"), nil, &page); code != http.StatusOK {
		t.Fatalf("owner get %d", code)
	}
	list := page.Sites
	got := map[string]appSite{}
	for _, s := range list {
		got[s.Host] = s
	}
	if got["api.x.com"].Status != "liberado" || got["api.x.com"].BytesIn != 900 || got["api.x.com"].LastAt == nil {
		t.Fatalf("api %+v", got["api.x.com"])
	}
	if got["www.wetransfer.com"].Status != "proibido" || got["www.wetransfer.com"].Blocked != 2 || !slices.Equal(got["www.wetransfer.com"].Origins, []string{"pc"}) {
		t.Fatalf("wetransfer %+v", got["www.wetransfer.com"])
	}
	if got["novo.com"].Status != "sem_decisao" {
		t.Fatalf("novo %+v", got["novo.com"])
	}
	if s, ok := got["nunca-usado.com"]; !ok || s.Status != "liberado" || s.LastAt != nil {
		t.Fatalf("never used %+v", s)
	}
	if !auditHas(t, "site liberado para Soma: api.x.com") {
		t.Fatal("audit")
	}
	// TI's page lists what no one decided yet.
	var p sitesPage
	admin.do("GET", "/api/governance/sites", nil, &p)
	if len(p.Undecided) != 1 || p.Undecided[0].Host != "novo.com" || p.Undecided[0].AppName != "Soma" {
		t.Fatalf("undecided %+v", p.Undecided)
	}
}

func TestApprovedRequestAllowsSites(t *testing.T) {
	h, _, ana, _, leo := govTeam(t)
	f := &fakeEgress{}
	h.SetEgress(f)
	id := importFiles(t, ana, map[string]string{"main.py": "import requests\nrequests.get('https://api.x.com/v1')\n"})
	if code := leo.do("POST", approvalPath(approvals(t, leo)[0].ID, "approve"), areaOnly, nil); code != http.StatusOK {
		t.Fatalf("approve %d", code)
	}
	if got := allowedSites(t, id); !slices.Contains(got, "api.x.com") {
		t.Fatalf("allowed %v", got)
	}
	if !slices.Contains(f.refreshed, id) {
		t.Fatalf("refresh %+v", f)
	}
}

func TestAutoRequestDoesNotAllowSites(t *testing.T) {
	_, _, ana, _, leo := govTeam(t)
	id := importFiles(t, ana, map[string]string{"main.py": "print(1)"})
	leo.do("POST", approvalPath(approvals(t, leo)[0].ID, "approve"), areaOnly, nil)
	exec(t, "UPDATE security_settings SET version_rule = 'first'")
	if code, out := send(t, ana, id, map[string]string{"main.py": "import requests\nrequests.get('https://novo.com')\n"}, nil); code != http.StatusOK || out.Version != 2 {
		t.Fatalf("send %d %+v", code, out)
	}
	if got := allowedSites(t, id); slices.Contains(got, "novo.com") {
		t.Fatalf("auto request allowed %v", got)
	}
}

func TestSecurityAppAcceptsWildcard(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	eg := &fakeEgress{}
	h.SetEgress(eg)
	id := importFiles(t, c, map[string]string{"main.py": "print(1)"})
	body := map[string]any{"classification": "internal", "purpose": "x", "domains": []string{"*.exemplo.com"}, "approved": false, "suspended": false}
	if code := c.do("PUT", "/api/security/apps/"+strconv.FormatInt(id, 10), body, nil); code != http.StatusOK {
		t.Fatalf("wildcard %d", code)
	}
	// The sites changed: the porteiro gets the new rules now (review I-7).
	if !slices.Contains(eg.refreshed, id) {
		t.Fatalf("rules not refreshed: %v", eg.refreshed)
	}
}
