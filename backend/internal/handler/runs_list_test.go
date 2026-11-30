package handler

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/agentproto"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
)

func TestMigrationColumnsExist(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	var n int
	if err := testPool.QueryRow(context.Background(),
		`SELECT count(*) FROM information_schema.columns WHERE table_name = 'runs' AND column_name = 'dismissed_at'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("dismissed_at: %d %v", n, err)
	}
	if err := testPool.QueryRow(context.Background(), `SELECT count(*) FROM run_folders`).Scan(&n); err != nil {
		t.Fatalf("run_folders: %v", err)
	}
}

func finishRun(t *testing.T, c *client, token string) {
	t.Helper()
	var job agentproto.Job
	c.agent("GET", "/api/agent/next", token, nil, &job)
	p := "/api/agent/jobs/" + strconv.FormatInt(job.ID, 10) + "/result"
	c.agent("POST", p, token, agentproto.Result{Event: agentproto.EventStarted}, nil)
	c.agent("POST", p, token, agentproto.Result{Event: agentproto.EventFinished}, nil)
}

func TestActiveRunsAndDismiss(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	app := insertApp(t, filesPrepManifest())
	token := pairComputer(t, c, "PC")

	var run runJSON
	c.do("POST", appPath(app, "/runs"), map[string]string{"output_folder": `D:\Saida`}, &run)
	var active []activeRunJSON
	c.do("GET", "/api/runs/active", nil, &active)
	if len(active) != 1 || active[0].ID != run.ID || active[0].Status != "waiting" || active[0].AppName != "Eq. Research Files Prep" || active[0].AppFolder != `C:\apps\eq-research-files-prep` || active[0].OutputFolder != `D:\Saida` {
		t.Fatalf("ativa %+v", active)
	}
	finishRun(t, c, token)
	c.do("GET", "/api/runs/active", nil, &active)
	if len(active) != 1 || active[0].Status != "no_files" {
		t.Fatalf("terminada continua até dispensar %+v", active)
	}
	dismiss := "/api/runs/" + strconv.FormatInt(run.ID, 10) + "/dismiss"
	if code := c.do("POST", dismiss, nil, nil); code != http.StatusNoContent {
		t.Fatalf("dismiss %d", code)
	}
	if code := c.do("POST", dismiss, nil, nil); code != http.StatusNoContent {
		t.Fatalf("dismiss again %d", code)
	}
	c.do("GET", "/api/runs/active", nil, &active)
	if len(active) != 0 {
		t.Fatalf("dispensada voltou %+v", active)
	}
}

func TestDismissOnlyOwnRun(t *testing.T) {
	admin, _ := newPoolClient(t)
	setupAdmin(t, admin)
	app := insertApp(t, filesPrepManifest())
	pairComputer(t, admin, "PC")
	var run runJSON
	admin.do("POST", appPath(app, "/runs"), map[string]string{}, &run)

	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	ana := admin.fresh()
	loginAs(t, ana, "ana@exemplo.com")
	if code := ana.do("POST", "/api/runs/"+strconv.FormatInt(run.ID, 10)+"/dismiss", nil, nil); code != http.StatusNotFound {
		t.Fatalf("Ana dispensou a do Henry: %d", code)
	}
	if code := ana.do("POST", "/api/runs/999/dismiss", nil, nil); code != http.StatusNotFound {
		t.Fatalf("inexistente %d", code)
	}
	var active []activeRunJSON
	ana.do("GET", "/api/runs/active", nil, &active)
	if len(active) != 0 {
		t.Fatalf("Ana vê faixa do Henry %+v", active)
	}
	admin.do("GET", "/api/runs/active", nil, &active)
	if len(active) != 1 {
		t.Fatalf("faixa do Henry sumiu %+v", active)
	}
}

func TestListRunsScopesAndPages(t *testing.T) {
	admin, h := newPoolClient(t)
	setupAdmin(t, admin)
	h.runsPage = 2
	app := insertApp(t, filesPrepManifest())
	pairComputer(t, admin, "PC")
	for i := range 3 {
		// Separate folders: two apps at once never share one.
		admin.do("POST", appPath(app, "/runs"), map[string]string{"output_folder": `C:\Saida` + strconv.Itoa(i)}, nil)
	}
	var page runListJSON
	admin.do("GET", "/api/runs?scope=mine", nil, &page)
	if len(page.Items) != 2 || !page.More || page.Items[0].ID < page.Items[1].ID {
		t.Fatalf("página 1 %+v", page)
	}
	admin.do("GET", "/api/runs?scope=mine&before="+strconv.FormatInt(page.Items[1].ID, 10), nil, &page)
	if len(page.Items) != 1 || page.More {
		t.Fatalf("página 2 %+v", page)
	}

	createPersonAs(t, admin, "Ana", "ana@exemplo.com", "usuario")
	ana := admin.fresh()
	loginAs(t, ana, "ana@exemplo.com")
	if code := ana.do("GET", "/api/runs?scope=all", nil, &page); code != http.StatusOK || len(page.Items) != 0 {
		t.Fatalf("all para usuário %d %+v", code, page)
	}
	ana.do("GET", "/api/runs?scope=mine", nil, &page)
	if len(page.Items) != 0 {
		t.Fatalf("Ana vê do Henry %+v", page)
	}
	admin.do("GET", "/api/runs?scope=all", nil, &page)
	if len(page.Items) != 2 || page.Items[0].PersonName != "Henry" || page.Items[0].PersonID != 1 || page.Items[0].OutputFolder == "" {
		t.Fatalf("all admin %+v", page)
	}
	if code := admin.do("GET", "/api/runs?before=x", nil, nil); code != http.StatusBadRequest {
		t.Fatalf("before inválido %d", code)
	}
}

func TestMyRunsMixesSkillRuns(t *testing.T) {
	admin, h := newPoolClient(t)
	setupAdmin(t, admin)
	h.runsPage = 2
	pairComputer(t, admin, "PC")
	pc := computerID(t, "PC")
	app := insertApp(t, filesPrepManifest())
	skill := createSkill(t, admin, skillBody(reportSkillMD))
	ctx := context.Background()
	// Ids interleave: app, skill, app, skill.
	var ids []int64
	for i := range 2 {
		r, err := h.q.CreateRun(ctx, sqlc.CreateRunParams{AppID: app, PersonID: 1, ComputerID: pc, OutputFolder: `C:\R` + strconv.Itoa(i), Origin: "manual", Inputs: []byte(`{}`)})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, r.ID)
		ids = append(ids, seedSkillRun(t, h, skill.ID, 1, pc, `C:\S`+strconv.Itoa(i)))
	}
	var p1, p2 runListJSON
	admin.do("GET", "/api/runs", nil, &p1)
	if len(p1.Items) != 2 || !p1.More || p1.Items[0].ID != ids[3] || p1.Items[0].Kind != "skill" || p1.Items[0].AppName != skill.Name || p1.Items[0].AppID != skill.ID ||
		p1.Items[1].ID != ids[2] || p1.Items[1].Kind != "app" {
		t.Fatalf("page 1 %+v", p1)
	}
	admin.do("GET", "/api/runs?before="+itoa(p1.Items[1].ID), nil, &p2)
	if len(p2.Items) != 2 || p2.More || p2.Items[0].ID != ids[1] || p2.Items[0].Kind != "skill" || p2.Items[1].ID != ids[0] || p2.Items[1].Kind != "app" {
		t.Fatalf("page 2 (cursor crosses kinds) %+v", p2)
	}
	// The Home shows apps only, and still fills its page from apps.
	var home homeJSON
	admin.do("GET", "/api/home", nil, &home)
	for _, r := range home.Runs {
		if r.Kind != "app" {
			t.Fatalf("home shows %+v", r)
		}
	}
	if len(home.Runs) != 2 {
		t.Fatalf("home runs %+v", home.Runs)
	}
}

func TestSkillRunOfAnotherPersonViaSkillIds(t *testing.T) {
	admin, ana, bia, _ := skillTeam(t)
	h := admin.h
	pairComputer(t, bia, "PC-Bia")
	skill := createSkill(t, ana, skillBody(reportSkillMD)) // Ana (2) owns it
	exec(t, "UPDATE skills SET restricted = false WHERE id = $1", skill.ID)
	run := seedSkillRun(t, h, skill.ID, 3, computerID(t, "PC-Bia"), `C:\T`)
	var page runListJSON
	ana.do("GET", "/api/runs?scope=mine", nil, &page)
	if len(page.Items) != 0 {
		t.Fatalf("mine %+v", page)
	}
	ana.do("GET", "/api/runs?scope=all", nil, &page)
	if len(page.Items) != 1 || page.Items[0].ID != run || page.Items[0].PersonName != "Bia" || page.Items[0].Kind != "skill" {
		t.Fatalf("all as owner %+v", page)
	}
	// Query level: only SkillIds reaches another person's run.
	rows, err := h.q.ListRuns(context.Background(), sqlc.ListRunsParams{PersonID: 2, AppIds: []int64{}, WithSkills: true, SkillIds: []int64{}, Lim: 10})
	if err != nil || len(rows) != 0 {
		t.Fatalf("without skill ids %+v %v", rows, err)
	}
	rows, err = h.q.ListRuns(context.Background(), sqlc.ListRunsParams{PersonID: 2, AppIds: []int64{}, WithSkills: true, SkillIds: []int64{skill.ID}, Lim: 10})
	if err != nil || len(rows) != 1 || rows[0].ID != run {
		t.Fatalf("with skill ids %+v %v", rows, err)
	}
	// Bia is a plain member of nothing special: scope=all shows only her own.
	bia.do("GET", "/api/runs?scope=all", nil, &page)
	if len(page.Items) != 1 || page.Items[0].ID != run {
		t.Fatalf("bia %+v", page)
	}
}
