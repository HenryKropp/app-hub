package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/HenryKropp/app-hub/backend/internal/agentproto"
	"github.com/HenryKropp/app-hub/backend/internal/egress"
)

// The Agente gets the company's forbidden sites with the run and sends back
// what the app reached; the Ziv records it as origin "pc" (ADR 051).
func TestRunResultRecordsPCSites(t *testing.T) {
	ctx := context.Background()
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	app := insertApp(t, filesPrepManifest())
	token := pairComputer(t, c, "PC")
	if _, err := testPool.Exec(ctx, `INSERT INTO forbidden_sites (host) VALUES ('wetransfer.com') ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	run := func(res agentproto.Result) (int64, agentproto.RunPayload) {
		t.Helper()
		var r runJSON
		c.do("POST", appPath(app, "/runs"), map[string]string{"output_folder": `D:\Saida`}, &r)
		var job agentproto.Job
		c.agent("GET", "/api/agent/next", token, nil, &job)
		var p agentproto.RunPayload
		if err := json.Unmarshal(job.Payload, &p); err != nil {
			t.Fatal(err)
		}
		path := "/api/agent/jobs/" + strconv.FormatInt(job.ID, 10) + "/result"
		c.agent("POST", path, token, agentproto.Result{Event: agentproto.EventStarted}, nil)
		if code := c.agent("POST", path, token, res, nil); code != http.StatusNoContent {
			t.Fatalf("result %d", code)
		}
		return r.ID, p
	}

	now := time.Now()
	runID, p := run(agentproto.Result{Event: agentproto.EventFinished, Sites: []egress.Entry{
		{Host: "api.x.com", Port: 443, Decision: egress.Passed, Count: 3, BytesOut: 10, BytesIn: 20, Start: now, End: now},
		{Host: "wetransfer.com", Port: 443, Decision: egress.Forbidden, Count: 1, Start: now, End: now},
		{Host: "não é um site!", Port: 443, Decision: egress.Passed, Count: 1, Start: now, End: now},
		{Host: "inventado.com", Port: 443, Decision: "inventado", Count: 1, Start: now, End: now},
		{Host: "porta.com", Port: 70000, Decision: egress.Passed, Count: 1, Start: now, End: now},
	}})
	if !slices.Contains(p.ForbiddenSites, "wetransfer.com") {
		t.Fatalf("payload forbidden %v", p.ForbiddenSites)
	}
	var conns, out, in, gotRun int64
	var origin string
	if err := testPool.QueryRow(ctx, `SELECT connections, bytes_out, bytes_in, origin, run_id FROM app_site_use WHERE app_id = $1 AND host = 'api.x.com'`, app).
		Scan(&conns, &out, &in, &origin, &gotRun); err != nil {
		t.Fatal(err)
	}
	if conns != 3 || out != 10 || in != 20 || origin != "pc" || gotRun != runID {
		t.Fatalf("%d %d %d %s %d (run %d)", conns, out, in, origin, gotRun, runID)
	}
	var hosts []string
	rows, _ := testPool.Query(ctx, `SELECT host FROM app_site_use WHERE app_id = $1 ORDER BY host`, app)
	for rows.Next() {
		var h string
		rows.Scan(&h)
		hosts = append(hosts, h)
	}
	rows.Close()
	if !slices.Equal(hosts, []string{"api.x.com", "wetransfer.com"}) {
		t.Fatalf("hosts %v", hosts)
	}

	// A PC that could not note sites says why, and the app's sites say it
	// too (review I-4).
	run(agentproto.Result{Event: agentproto.EventFinished, SitesNote: "sites não anotados: o PC usa configuração automática de proxy"})
	var page struct {
		Sites  []appSite  `json:"sites"`
		PCNote string     `json:"pc_note"`
		PCAt   *time.Time `json:"pc_note_at"`
	}
	if code := c.do("GET", appPath(app, "/sites"), nil, &page); code != http.StatusOK || len(page.Sites) != 2 ||
		page.PCNote != "sites não anotados: o PC usa configuração automática de proxy" || page.PCAt == nil {
		t.Fatalf("%d %+v", code, page)
	}

	// A result without sites (an older Agente) still finishes the run.
	runID, _ = run(agentproto.Result{Event: agentproto.EventFinished})
	var status string
	if err := testPool.QueryRow(ctx, `SELECT status FROM runs WHERE id = $1`, runID).Scan(&status); err != nil || status != "no_files" {
		t.Fatalf("status %q %v", status, err)
	}
}

// A request shows every site the version uses, and the sites the app already
// reached that no one decided on yet (ADR 051).
func TestRequestShowsSites(t *testing.T) {
	_, _, ana, _, leo := govTeam(t)
	id := importFiles(t, ana, map[string]string{"main.py": "import requests\nrequests.get('https://api.x.com/v1')\n"})
	exec(t, `INSERT INTO app_site_use (app_id, host, port, origin, day, decision, connections, first_at, last_at)
		VALUES ($1, 'usado.com', 443, 'pc', current_date, 'passou', 1, now(), now()),
		       ($1, 'api.x.com', 443, 'pc', current_date, 'passou', 1, now(), now())`, id)
	var got []struct {
		ItemID     int64    `json:"item_id"`
		Sites      []string `json:"sites"`
		SitesInUse []string `json:"sites_in_use"`
	}
	if code := leo.do("GET", "/api/approvals", nil, &got); code != http.StatusOK || len(got) != 1 {
		t.Fatalf("approvals %d %+v", code, got)
	}
	r := got[0]
	if r.ItemID != id || !slices.Equal(r.Sites, []string{"api.x.com"}) || !slices.Equal(r.SitesInUse, []string{"usado.com"}) {
		t.Fatalf("%+v", r)
	}
}
