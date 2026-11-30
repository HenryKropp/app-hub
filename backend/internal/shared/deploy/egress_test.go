package deploy_test

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
	"github.com/HenryKropp/app-hub/backend/internal/egress"
	"github.com/HenryKropp/app-hub/backend/internal/shared/deploy"
	"github.com/HenryKropp/app-hub/backend/internal/shared/deploy/deploytest"
	"github.com/HenryKropp/app-hub/backend/internal/shared/engine"
	"github.com/HenryKropp/app-hub/backend/internal/shared/porteiro"
)

func execSQL(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// withPorteiro is a service that writes porteiro rules into a temp folder;
// the company switch starts as given and goes back on after the test.
func withPorteiro(t *testing.T, block bool) (*deploytest.Env, string) {
	t.Helper()
	e := setup(t)
	execSQL(t, `UPDATE security_settings SET egress_block = $1, egress_test_new_sites = 'wait'`, block)
	t.Cleanup(func() {
		pool.Exec(context.Background(), `UPDATE security_settings SET egress_block = TRUE, egress_test_new_sites = 'wait'`)
	})
	execSQL(t, `DELETE FROM forbidden_sites`)
	dir := t.TempDir()
	e.S = e.NewServiceOpts(deploy.Options{PorteiroDir: dir})
	return e, dir
}

func allow(t *testing.T, appID int64, hosts ...string) {
	t.Helper()
	execSQL(t, `INSERT INTO app_security (app_id, external_domains) VALUES ($1, $2)
		ON CONFLICT (app_id) DO UPDATE SET external_domains = EXCLUDED.external_domains`, appID, hosts)
}

func liveEnv(t *testing.T, e *deploytest.Env, test bool) (map[string]string, *engine.Egress) {
	t.Helper()
	for _, c := range e.Eng.Containers {
		if strings.HasSuffix(c.Spec.Network, "-teste") == test && c.Running {
			return c.Spec.Env, c.Spec.Egress
		}
	}
	t.Fatal("no box")
	return nil, nil
}

func TestEgressBlockedBox(t *testing.T) {
	e, dir := withPorteiro(t, true)
	allow(t, e.App.ID, "api.x.com")
	execSQL(t, `INSERT INTO forbidden_sites (host) VALUES ('wetransfer.com')`)
	if d := e.Publish(t); d.Status != "live" {
		t.Fatalf("%s %s", d.Status, d.ErrorMessage)
	}
	env, eg := liveEnv(t, e, false)
	if eg == nil || !eg.Block {
		t.Fatalf("egress %+v", eg)
	}
	for _, k := range []string{"HTTPS_PROXY", "HTTP_PROXY", "https_proxy", "http_proxy"} {
		if env[k] != "http://10.0.0.2:3128" {
			t.Fatalf("%s=%q", k, env[k])
		}
	}
	if env["NODE_USE_ENV_PROXY"] != "1" || !strings.Contains(env["NO_PROXY"], "10.0.0.2") || env["NO_PROXY"] != env["no_proxy"] {
		t.Fatalf("env %v", env)
	}
	u, err := url.Parse(env["DATABASE_URL"])
	if err != nil || u.Host != "10.0.0.2:5433" {
		t.Fatalf("DATABASE_URL %q", env["DATABASE_URL"])
	}
	network := engine.AppNetwork("", e.App.ID)
	rules, _ := porteiro.LoadRules(dir)
	f, ok := rules[network]
	if !ok || !f.Block || f.Subnet != "10.0.0.0/24" || f.AppID != e.App.ID || f.Test ||
		!slices.Equal(f.Allowed, []string{"api.x.com"}) || !slices.Equal(f.Forbidden, []string{"wetransfer.com"}) {
		t.Fatalf("rules %+v", rules)
	}
}

func TestEgressOffKeepsDatabaseURL(t *testing.T) {
	e, dir := withPorteiro(t, false)
	if d := e.Publish(t); d.Status != "live" {
		t.Fatalf("%s %s", d.Status, d.ErrorMessage)
	}
	env, eg := liveEnv(t, e, false)
	db := e.Shared(t).DbName
	if env["DATABASE_URL"] != e.DBs.URL(db, e.DBs.DBs[db]) {
		t.Fatalf("DATABASE_URL %q", env["DATABASE_URL"])
	}
	if eg == nil || eg.Block || env["HTTPS_PROXY"] != "http://10.0.0.2:3128" {
		t.Fatalf("still logged through the porteiro: %+v %v", eg, env)
	}
	if rules, _ := porteiro.LoadRules(dir); rules[engine.AppNetwork("", e.App.ID)].Block {
		t.Fatal("rules say block")
	}
}

func TestEgressPorteiroDown(t *testing.T) {
	e, _ := withPorteiro(t, true)
	e.Eng.EgressErr = engine.ErrPorteiro
	d := e.Publish(t)
	if d.Status == "live" || !strings.Contains(d.ErrorMessage, "porteiro") {
		t.Fatalf("blocked company started without the porteiro: %s %q", d.Status, d.ErrorMessage)
	}
	// With the switch off the app still starts, straight to the internet.
	execSQL(t, `UPDATE security_settings SET egress_block = FALSE`)
	if d := e.Publish(t); d.Status != "live" {
		t.Fatalf("%s %s", d.Status, d.ErrorMessage)
	}
	env, eg := liveEnv(t, e, false)
	if eg != nil || env["HTTPS_PROXY"] != "" {
		t.Fatalf("%+v %v", eg, env)
	}
}

func TestEgressTestBoxNewSites(t *testing.T) {
	ctx := context.Background()
	e, dir := withPorteiro(t, true)
	allow(t, e.App.ID, "api.x.com")
	execSQL(t, `INSERT INTO forbidden_sites (host) VALUES ('wetransfer.com')`)
	e.M.Sites = []string{"novo.com", "wetransfer.com"}
	testRules := func() porteiro.RulesFile {
		t.Helper()
		d, err := e.S.Test(ctx, e.App, e.M, 1)
		if err != nil {
			t.Fatal(err)
		}
		if d = e.WaitDeployment(t, d.ID); d.Status != "ready" {
			t.Fatalf("%s %s", d.Status, d.ErrorMessage)
		}
		rules, _ := porteiro.LoadRules(dir)
		return rules[engine.AppTestNetwork("", e.App.ID)]
	}
	if f := testRules(); !f.Test || !slices.Equal(f.Allowed, []string{"api.x.com"}) {
		t.Fatalf("wait: %+v", f)
	}
	execSQL(t, `UPDATE security_settings SET egress_test_new_sites = 'pass'`)
	f := testRules()
	if !slices.Contains(f.Allowed, "novo.com") || slices.Contains(f.Allowed, "wetransfer.com") {
		t.Fatalf("pass: %+v", f)
	}
	if !e.Eng.Networks[engine.AppTestNetwork("", e.App.ID)] {
		t.Fatal("test box not on its own network")
	}
}

func TestRefreshRules(t *testing.T) {
	ctx := context.Background()
	e, dir := withPorteiro(t, true)
	e.Publish(t)
	allow(t, e.App.ID, "novo.com")
	execSQL(t, `INSERT INTO forbidden_sites (host) VALUES ('wetransfer.com')`)
	if err := e.S.RefreshRules(ctx, 0); err != nil {
		t.Fatal(err)
	}
	f := func() porteiro.RulesFile { r, _ := porteiro.LoadRules(dir); return r[engine.AppNetwork("", e.App.ID)] }()
	if !slices.Equal(f.Allowed, []string{"novo.com"}) || !slices.Equal(f.Forbidden, []string{"wetransfer.com"}) || f.Subnet == "" {
		t.Fatalf("%+v", f)
	}
}

func TestRecordSiteUse(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	now := time.Now()
	entries := []egress.Entry{
		{Host: "api.x.com", Port: 443, Decision: egress.Passed, BytesOut: 10, BytesIn: 100, Start: now, End: now},
		{Host: "api.x.com", Port: 443, Decision: egress.Passed, BytesOut: 5, BytesIn: 50, Start: now, End: now},
		{Host: "wetransfer.com", Port: 443, Decision: egress.Forbidden, Start: now, End: now},
		{Host: "wetransfer.com", Port: 443, Decision: egress.Forbidden, Start: now, End: now},
	}
	if err := deploy.RecordSiteUse(ctx, e.Q, e.App.ID, "servidor", 0, entries); err != nil {
		t.Fatal(err)
	}
	if err := deploy.RecordSiteUse(ctx, e.Q, e.App.ID, "servidor", 0, entries[2:]); err != nil {
		t.Fatal(err)
	}
	// The Agente sends sums: Count connections in one line.
	if err := deploy.RecordSiteUse(ctx, e.Q, e.App.ID, "pc", 7, []egress.Entry{{Host: "api.x.com", Port: 443, Decision: egress.Passed, Count: 4, Start: now, End: now}}); err != nil {
		t.Fatal(err)
	}
	var pcConns int64
	if err := pool.QueryRow(ctx, `SELECT connections FROM app_site_use WHERE app_id = $1 AND origin = 'pc'`, e.App.ID).Scan(&pcConns); err != nil || pcConns != 4 {
		t.Fatalf("pc connections %d %v", pcConns, err)
	}
	var conns, out, in int64
	if err := pool.QueryRow(ctx, `SELECT connections, bytes_out, bytes_in FROM app_site_use WHERE app_id = $1 AND host = 'api.x.com' AND origin = 'servidor'`, e.App.ID).Scan(&conns, &out, &in); err != nil {
		t.Fatal(err)
	}
	if conns != 2 || out != 15 || in != 150 {
		t.Fatalf("%d %d %d", conns, out, in)
	}
	var audits int
	pool.QueryRow(ctx, `SELECT count(*) FROM security_audit WHERE action LIKE '%wetransfer.com%'`).Scan(&audits)
	if audits != 1 {
		t.Fatalf("audits %d", audits)
	}
}

func TestSiteLogReadsBack(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	dir := t.TempDir()
	w := &porteiro.LogWriter{Dir: dir}
	now := time.Now()
	id := strconv.FormatInt(e.App.ID, 10)
	w.Write(egress.Entry{Scope: "ziv-apps-" + id, Host: "a.com", Port: 443, Decision: egress.Passed, Start: now, End: now})
	w.Write(egress.Entry{Scope: "ziv-apps-" + id + "-teste", Host: "b.com", Port: 443, Decision: egress.NotListed, Start: now, End: now})
	w.Write(egress.Entry{Scope: "ziv-apps-w0123456789a-" + id, Host: "c.com", Port: 443, Decision: egress.Passed, Start: now, End: now})
	sl := deploy.NewSiteLog(dir)
	sl.Add("", e.Q)
	if err := sl.Ingest(ctx); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	rows, _ := pool.Query(ctx, `SELECT host, origin FROM app_site_use WHERE app_id = $1`, e.App.ID)
	for rows.Next() {
		var h, o string
		rows.Scan(&h, &o)
		got[h] = o
	}
	rows.Close()
	if got["a.com"] != "servidor" || got["b.com"] != "teste" {
		t.Fatalf("%v", got)
	}
	if _, ok := got["c.com"]; ok {
		t.Fatal("another company's line landed here")
	}
}

// A database error must not lose the lines already read from the
// porteiro's log: they go in on the next round (review I-2).
func TestSiteLogKeepsLinesWhenTheDatabaseFails(t *testing.T) {
	ctx := context.Background()
	e := setup(t)
	dir := t.TempDir()
	now := time.Now()
	(&porteiro.LogWriter{Dir: dir}).Write(egress.Entry{Scope: "ziv-apps-" + strconv.FormatInt(e.App.ID, 10), Host: "volta.com", Port: 443, Decision: egress.Passed, Start: now, End: now})
	down, err := pgxpool.New(ctx, pool.Config().ConnString())
	if err != nil {
		t.Fatal(err)
	}
	down.Close()
	sl := deploy.NewSiteLog(dir)
	sl.Add("", sqlc.New(down))
	if err := sl.Ingest(ctx); err == nil {
		t.Fatal("a closed database should fail")
	}
	sl.Add("", e.Q)
	if err := sl.Ingest(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	pool.QueryRow(ctx, `SELECT count(*) FROM app_site_use WHERE app_id = $1 AND host = 'volta.com'`, e.App.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("rows %d", n)
	}
}
