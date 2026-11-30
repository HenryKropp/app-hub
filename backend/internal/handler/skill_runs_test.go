package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/agentproto"
	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
)

func TestSkillRunSharesRunIDs(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	pairComputer(t, c, "PC")
	ctx := context.Background()
	var me int64
	if err := testPool.QueryRow(ctx, "SELECT id FROM people ORDER BY id LIMIT 1").Scan(&me); err != nil {
		t.Fatal(err)
	}
	pc := computerID(t, "PC")
	skill := createSkill(t, c, skillBody(skillMD))
	appID := insertApp(t, filesPrepManifest())

	appRun, err := h.q.CreateRun(ctx, sqlc.CreateRunParams{AppID: appID, PersonID: me, ComputerID: pc, OutputFolder: `C:\R`, Origin: "manual", Inputs: []byte(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	skillRun, err := h.q.CreateSkillRun(ctx, sqlc.CreateSkillRunParams{SkillID: skill.ID, Version: 1, PersonID: me, ComputerID: pc, Folder: `C:\S`, Mode: "window"})
	if err != nil {
		t.Fatal(err)
	}
	if appRun.ID == skillRun.ID {
		t.Fatalf("ids equal: %d", appRun.ID)
	}
	rows, err := h.q.ListRuns(ctx, sqlc.ListRunsParams{PersonID: me, AppIds: []int64{}, SkillIds: []int64{}, Lim: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d", len(rows))
	}
	newest, older := skillRun.ID, appRun.ID
	if appRun.ID > skillRun.ID {
		newest, older = appRun.ID, skillRun.ID
	}
	if rows[0].ID != newest || rows[1].ID != older {
		t.Fatalf("order %d,%d want %d,%d", rows[0].ID, rows[1].ID, newest, older)
	}
	kinds := map[int64]string{rows[0].ID: rows[0].Kind, rows[1].ID: rows[1].Kind}
	if kinds[appRun.ID] != "app" || kinds[skillRun.ID] != "skill" {
		t.Fatalf("kinds %v", kinds)
	}
	if rows[0].Kind == "skill" && (rows[0].AppID != skill.ID || rows[0].AppName != skill.Name || rows[0].Origin != "manual") {
		t.Fatalf("skill row %+v", rows[0])
	}
}

const reportSkillMD = "---\nname: Relatório diário\ndescription: Monta o relatório\n---\nPasso 1."

func TestStartSkillRunQueuesJob(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	token := pairComputer(t, c, "PC")
	c.agent("POST", "/api/agent/hello", token, agentproto.Hello{Name: "PC", Version: agentproto.Version}, nil)
	skill := createSkill(t, c, skillBody(reportSkillMD))

	var f map[string]string
	if code := c.do("GET", skillPath(skill.ID, "/run-folder"), nil, &f); code != http.StatusOK || f["folder"] != "" {
		t.Fatalf("empty folder %d %v", code, f)
	}
	var out skillRunJSON
	body := map[string]any{"folder": `C:\Trabalho`, "extra": "foque em ontem"}
	if code := c.do("POST", skillPath(skill.ID, "/runs"), body, &out); code != http.StatusCreated || out.Status != "waiting" || out.Mode != "window" {
		t.Fatalf("start %d %+v", code, out)
	}
	var job agentproto.Job
	c.agent("GET", "/api/agent/next", token, nil, &job)
	if job.Kind != agentproto.KindClaude {
		t.Fatalf("kind %q", job.Kind)
	}
	var p agentproto.ClaudePayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		t.Fatal(err)
	}
	if p.Slug != "relatorio-diario" || p.Extra != "foque em ontem" || p.Folder != `C:\Trabalho` || p.Mode != "window" || p.SkillRunID != out.ID ||
		!strings.Contains(p.Files["SKILL.md"], "name: ziv-relatorio-diario") {
		t.Fatalf("payload %+v", p)
	}
	var n int
	if err := testPool.QueryRow(context.Background(), "SELECT count(*) FROM skill_uses WHERE skill_id = $1 AND channel = 'agente'", skill.ID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("uses %d %v", n, err)
	}
	if c.do("GET", skillPath(skill.ID, "/run-folder"), nil, &f); f["folder"] != `C:\Trabalho` {
		t.Fatalf("folder %v", f)
	}
}

func TestStartSkillRunRefusals(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	skill := createSkill(t, c, skillBody(reportSkillMD))
	path := skillPath(skill.ID, "/runs")
	try := func(body map[string]any, status int, code string) {
		t.Helper()
		var out map[string]string
		if got := c.do("POST", path, body, &out); got != status || out["code"] != code {
			t.Fatalf("want %d %s, got %d %v", status, code, got, out)
		}
	}
	ok := map[string]any{"folder": `C:\Trabalho`}
	try(ok, http.StatusConflict, "no_computer")

	token := pairComputer(t, c, "PC")
	c.agent("POST", "/api/agent/hello", token, agentproto.Hello{Name: "PC", Version: "0.3.4"}, nil)
	try(ok, http.StatusConflict, "agent_outdated")
	c.agent("POST", "/api/agent/hello", token, agentproto.Hello{Name: "PC", Version: agentproto.Version}, nil)

	try(map[string]any{"folder": "  "}, http.StatusBadRequest, "no_folder")
	try(map[string]any{"folder": `C:\Trabalho`, "extra": strings.Repeat("ã", 4001)}, http.StatusBadRequest, "extra_too_long")
	var out skillRunJSON
	if code := c.do("POST", path, map[string]any{"folder": `C:\Trabalho`, "extra": strings.Repeat("ã", 4000)}, &out); code != http.StatusCreated {
		t.Fatalf("4000 chars %d", code)
	}
	// Another skill run in the same folder.
	try(ok, http.StatusConflict, "folder_busy")
	try(map[string]any{"folder": `C:\trabalho`}, http.StatusConflict, "folder_busy")
	try(map[string]any{"folder": `c:\TRABALHO\sub`}, http.StatusConflict, "folder_busy")
	try(map[string]any{"folder": `C:\`}, http.StatusConflict, "folder_busy")
	// An app run is refused in a folder a skill run holds.
	if msg, err := h.folderInUse(context.Background(), computerID(t, "PC"), `C:\Trabalho\app`, false); err != nil || msg == "" {
		t.Fatalf("app run in skill folder: %q %v", msg, err)
	}

	// An app run in the folder blocks too.
	ctx := context.Background()
	var me int64
	if err := testPool.QueryRow(ctx, "SELECT id FROM people ORDER BY id LIMIT 1").Scan(&me); err != nil {
		t.Fatal(err)
	}
	appID := insertApp(t, filesPrepManifest())
	pc := computerID(t, "PC")
	if _, err := h.q.CreateRun(ctx, sqlc.CreateRunParams{AppID: appID, PersonID: me, ComputerID: pc, OutputFolder: `C:\Outra`, Origin: "manual", Inputs: []byte(`{}`)}); err != nil {
		t.Fatal(err)
	}
	try(map[string]any{"folder": `C:\Outra`}, http.StatusConflict, "folder_busy")
}

func TestStartSkillRunHiddenSkill(t *testing.T) {
	_, ana, bia, _ := skillTeam(t)
	skill := createSkill(t, ana, skillBody(reportSkillMD))
	if code := bia.do("POST", skillPath(skill.ID, "/runs"), map[string]any{"folder": `C:\X`}, nil); code != http.StatusNotFound {
		t.Fatalf("post %d", code)
	}
	if code := bia.do("GET", skillPath(skill.ID, "/run-folder"), nil, nil); code != http.StatusNotFound {
		t.Fatalf("get %d", code)
	}
}
