package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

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
	rows, err := h.q.ListRuns(ctx, sqlc.ListRunsParams{PersonID: me, AppIds: []int64{}, WithSkills: true, SkillIds: []int64{}, Lim: 10})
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

// takenClaudeJob starts a skill run, lets the Agente take its job and returns
// the run id, the job id and the computer token.
func takenClaudeJob(t *testing.T, c *client) (runID, jobID int64, token string) {
	t.Helper()
	token = pairComputer(t, c, "PC")
	c.agent("POST", "/api/agent/hello", token, agentproto.Hello{Name: "PC", Version: agentproto.Version}, nil)
	skill := createSkill(t, c, skillBody(reportSkillMD))
	var out skillRunJSON
	if code := c.do("POST", skillPath(skill.ID, "/runs"), map[string]any{"folder": `C:\Trabalho`}, &out); code != http.StatusCreated {
		t.Fatalf("start %d", code)
	}
	var job agentproto.Job
	c.agent("GET", "/api/agent/next", token, nil, &job)
	if job.Kind != agentproto.KindClaude {
		t.Fatalf("kind %q", job.Kind)
	}
	return out.ID, job.ID, token
}

func postSkillFiles(t *testing.T, c *client, token string, job int64, body []byte) int {
	t.Helper()
	req, _ := http.NewRequest("POST", c.srv.URL+"/api/agent/jobs/"+itoa(job)+"/skill-files", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/zip")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

func TestSkillRunFinish(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	run, job, token := takenClaudeJob(t, c)
	ctx := context.Background()
	res := func(r agentproto.Result) {
		t.Helper()
		if code := c.agent("POST", "/api/agent/jobs/"+itoa(job)+"/result", token, r, nil); code != http.StatusNoContent {
			t.Fatalf("result %d", code)
		}
	}
	res(agentproto.Result{Event: agentproto.EventStarted})
	if g, _ := h.q.GetSkillRun(ctx, run); g.Status != "running" {
		t.Fatalf("status %q", g.Status)
	}
	z := evidenceZipOf(t, map[string]string{"saida/relatorio.csv": "a;b", "../x": "fora", "/abs": "x"})
	if code := postSkillFiles(t, c, token, job, z); code != http.StatusNoContent {
		t.Fatalf("files %d", code)
	}
	if code := postSkillFiles(t, c, token, job, z); code != http.StatusConflict {
		t.Fatalf("second upload %d", code)
	}
	res(agentproto.Result{Event: agentproto.EventFinished, Request: "faça", FinalText: "pronto",
		Files:    []agentproto.FileEntry{{Path: "saida/relatorio.csv", Size: 3, Change: "changed"}},
		KeptOnPC: []agentproto.FileEntry{{Path: "grande.bin", Size: 99 << 20, Change: "new"}}})
	g, err := h.q.GetSkillRun(ctx, run)
	if err != nil || g.Status != "done" || g.FinalText != "pronto" || g.Request != "faça" || !g.FinishedAt.Valid {
		t.Fatalf("run %+v %v", g, err)
	}
	files, _ := h.q.ListSkillRunFiles(ctx, run)
	if len(files) != 2 {
		t.Fatalf("files %+v", files)
	}
	for _, f := range files {
		switch f.RelPath {
		case "saida/relatorio.csv":
			if f.KeptOnPc || f.Change != "changed" || f.Size != 3 {
				t.Fatalf("stored %+v", f)
			}
		case "grande.bin":
			if !f.KeptOnPc {
				t.Fatalf("kept %+v", f)
			}
		default:
			t.Fatalf("unexpected %+v", f)
		}
	}
	if j, _ := h.q.GetJob(ctx, job); j.Status != "done" {
		t.Fatalf("job %q", j.Status)
	}
	if code := postSkillFiles(t, c, token, job, z); code != http.StatusConflict {
		t.Fatalf("after finish %d", code)
	}
}

func TestSkillRunFailed(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	run, job, token := takenClaudeJob(t, c)
	c.agent("POST", "/api/agent/jobs/"+itoa(job)+"/result", token, agentproto.Result{Event: agentproto.EventFailed, Error: "Claude não abriu"}, nil)
	g, _ := h.q.GetSkillRun(context.Background(), run)
	if g.Status != "error" || g.ErrorMessage != "Claude não abriu" {
		t.Fatalf("run %+v", g)
	}
}

func TestSkillFilesCeiling(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	run, job, token := takenClaudeJob(t, c)
	big := strings.Repeat("a", agentproto.MaxSkillRunBytes+10)
	if code := postSkillFiles(t, c, token, job, evidenceZipOf(t, map[string]string{"grande.txt": big})); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("bytes %d", code)
	}
	many := map[string]string{}
	for i := 0; i <= agentproto.MaxSkillRunFiles; i++ {
		many["f"+itoa(int64(i))+".txt"] = "x"
	}
	if code := postSkillFiles(t, c, token, job, evidenceZipOf(t, many)); code != http.StatusRequestEntityTooLarge {
		t.Fatalf("count %d", code)
	}
	var dup bytes.Buffer
	zw := zip.NewWriter(&dup)
	for i := 0; i < 2; i++ {
		w, _ := zw.Create("a.txt")
		w.Write([]byte("x"))
	}
	zw.Close()
	if code := postSkillFiles(t, c, token, job, dup.Bytes()); code != http.StatusBadRequest {
		t.Fatalf("duplicate %d", code)
	}
	if files, _ := h.q.ListSkillRunFiles(context.Background(), run); len(files) != 0 {
		t.Fatalf("stored %+v", files)
	}
}

func TestSkillFilesWrongComputer(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	_, job, _ := takenClaudeJob(t, c)
	other := pairComputer(t, c, "OUTRO")
	if code := postSkillFiles(t, c, other, job, evidenceZipOf(t, map[string]string{"a.txt": "x"})); code != http.StatusNotFound {
		t.Fatalf("other computer %d", code)
	}
}

func TestSkillRunInterrupted(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	run, _, token := takenClaudeJob(t, c)
	c.agent("POST", "/api/agent/hello", token, agentproto.Hello{Name: "PC", Version: agentproto.Version}, nil)
	g, _ := h.q.GetSkillRun(context.Background(), run)
	if g.Status != "interrupted" {
		t.Fatalf("status %q", g.Status)
	}
}

// seedSkillRun inserts a finished skill run for person on computer 'PC'.
func seedSkillRun(t *testing.T, h *Handler, skillID, person, pc int64, folder string) int64 {
	t.Helper()
	run, err := h.q.CreateSkillRun(context.Background(), sqlc.CreateSkillRunParams{SkillID: skillID, Version: 1, PersonID: person, ComputerID: pc, Folder: folder, Mode: "window"})
	if err != nil {
		t.Fatal(err)
	}
	if err := h.q.FinishSkillRun(context.Background(), sqlc.FinishSkillRunParams{ID: run.ID, Status: "done", FinalText: "pronto"}); err != nil {
		t.Fatal(err)
	}
	return run.ID
}

func TestSkillRunVisibility(t *testing.T) {
	admin, ana, bia, _ := skillTeam(t)
	h := admin.h
	createPersonAs(t, admin, "Duda", "duda@exemplo.com", "criador")
	createPersonAs(t, admin, "Edu", "edu@exemplo.com", "criador")
	duda, edu := admin.fresh(), admin.fresh()
	loginAs(t, duda, "duda@exemplo.com")
	loginAs(t, edu, "edu@exemplo.com")
	// Duda (4) is in the area and runs; Edu (5) is its leader; Bia (3) is a plain member.
	exec(t, "INSERT INTO area_members (area_id, person_id) VALUES (1, 4), (1, 3)")
	exec(t, "INSERT INTO area_leaders (area_id, person_id) VALUES (1, 5)")
	pairComputer(t, duda, "PC-Duda")
	skill := createSkill(t, ana, skillBody(reportSkillMD)) // Ana (2) owns it
	exec(t, "UPDATE skills SET restricted = false WHERE id = $1", skill.ID)
	run := seedSkillRun(t, h, skill.ID, 4, computerID(t, "PC-Duda"), `C:\T`)
	path := "/api/skill-runs/" + itoa(run)

	var got skillRunJSON
	for name, c := range map[string]*client{"runner": duda, "owner": ana, "leader": edu, "admin": admin} {
		got = skillRunJSON{}
		if code := c.do("GET", path, nil, &got); code != http.StatusOK || got.ID != run || got.PersonName != "Duda" || got.SkillName != skill.Name || got.FinalText != "pronto" || got.ComputerName != "PC-Duda" {
			t.Fatalf("%s: %d %+v", name, code, got)
		}
	}
	// Backup sees it too.
	exec(t, "UPDATE skills SET backup_id = 3 WHERE id = $1", skill.ID)
	if code := bia.do("GET", path, nil, nil); code != http.StatusOK {
		t.Fatalf("backup %d", code)
	}
	exec(t, "UPDATE skills SET backup_id = NULL WHERE id = $1", skill.ID)
	if code := bia.do("GET", path, nil, nil); code != http.StatusNotFound {
		t.Fatalf("plain member %d", code)
	}
	// The skill's own list: the plain member sees only her own.
	var page runListJSON
	bia.do("GET", skillPath(skill.ID, "/runs"), nil, &page)
	if len(page.Items) != 0 {
		t.Fatalf("member list %+v", page)
	}
	ana.do("GET", skillPath(skill.ID, "/runs"), nil, &page)
	if len(page.Items) != 1 || page.Items[0].Kind != "skill" || page.Items[0].AppID != skill.ID || page.Items[0].PersonName != "Duda" {
		t.Fatalf("owner list %+v", page)
	}
	if code := admin.do("GET", "/api/skill-runs/999999", nil, nil); code != http.StatusNotFound {
		t.Fatalf("missing %d", code)
	}
	if code := admin.do("GET", "/api/skill-runs/x", nil, nil); code != http.StatusNotFound {
		t.Fatalf("bad id %d", code)
	}
}

func TestSkillRunDownloadAndHidden(t *testing.T) {
	admin, ana, bia, _ := skillTeam(t)
	h := admin.h
	pairComputer(t, ana, "PC-Ana")
	skill := createSkill(t, ana, skillBody(reportSkillMD))
	run := seedSkillRun(t, h, skill.ID, 2, computerID(t, "PC-Ana"), `C:\T`)
	ctx := context.Background()
	id, err := h.q.AddSkillRunFile(ctx, sqlc.AddSkillRunFileParams{SkillRunID: run, RelPath: `saida/relatório "x".html`, Size: 5, Change: "new", Content: []byte("<b>x</b>")})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/skill-runs/" + itoa(run) + "/files/" + itoa(id)
	auditBefore := auditCount(t, "skill_run_download")
	resp, err := ana.c.Get(ana.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	body := new(bytes.Buffer)
	body.ReadFrom(resp.Body)
	resp.Body.Close()
	cd := resp.Header.Get("Content-Disposition")
	if resp.StatusCode != 200 || body.String() != "<b>x</b>" || resp.Header.Get("Content-Type") != "application/octet-stream" ||
		resp.Header.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(cd, "attachment;") ||
		!strings.Contains(cd, "filename*=UTF-8''relat%C3%B3rio%20%22x%22.html") || strings.Contains(cd, "ó") {
		t.Fatalf("download %d %q %v", resp.StatusCode, body.String(), resp.Header)
	}
	if got := auditCount(t, "skill_run_download"); got != auditBefore+1 {
		t.Fatalf("audit %d, before %d", got, auditBefore)
	}
	// Hidden from a person with no access, file or not.
	if code := bia.do("GET", path, nil, nil); code != http.StatusNotFound {
		t.Fatalf("hidden download %d", code)
	}
}

func TestKeptOnPCDownload(t *testing.T) {
	admin, ana, _, _ := skillTeam(t)
	h := admin.h
	pairComputer(t, ana, "PC-Ana")
	skill := createSkill(t, ana, skillBody(reportSkillMD))
	run := seedSkillRun(t, h, skill.ID, 2, computerID(t, "PC-Ana"), `C:\T`)
	id, err := h.q.AddSkillRunFile(context.Background(), sqlc.AddSkillRunFileParams{SkillRunID: run, RelPath: "grande.bin", Size: 99 << 20, Change: "new", KeptOnPc: true})
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]string
	if code := ana.do("GET", "/api/skill-runs/"+itoa(run)+"/files/"+itoa(id), nil, &out); code != http.StatusNotFound || out["error"] != "Este arquivo ficou no computador de Ana." {
		t.Fatalf("kept %d %v", code, out)
	}
}

func TestSkillRunFilesExpire(t *testing.T) {
	admin, ana, _, _ := skillTeam(t)
	h := admin.h
	pairComputer(t, ana, "PC-Ana")
	skill := createSkill(t, ana, skillBody(reportSkillMD))
	run := seedSkillRun(t, h, skill.ID, 2, computerID(t, "PC-Ana"), `C:\T`)
	ctx := context.Background()
	id, _ := h.q.AddSkillRunFile(ctx, sqlc.AddSkillRunFileParams{SkillRunID: run, RelPath: "a.txt", Size: 1, Change: "new", Content: []byte("x")})
	path := "/api/skill-runs/" + itoa(run) + "/files/" + itoa(id)
	h.clearOldSkillRunFiles(ctx, time.Now().Add(80*24*time.Hour))
	if code := ana.do("GET", path, nil, nil); code != http.StatusOK {
		t.Fatalf("at 80 days %d", code)
	}
	h.clearOldSkillRunFiles(ctx, time.Now().Add(91*24*time.Hour))
	var out map[string]string
	if code := ana.do("GET", path, nil, &out); code != http.StatusGone || out["error"] != "Este arquivo foi apagado depois de 90 dias." {
		t.Fatalf("at 91 days %d %v", code, out)
	}
	var j skillRunJSON
	ana.do("GET", "/api/skill-runs/"+itoa(run), nil, &j)
	if j.FinalText != "pronto" || len(j.Files) != 1 || j.Files[0].DeletedAt == nil {
		t.Fatalf("run after cleanup %+v", j)
	}
}

func TestPurgeIncludesSkillRuns(t *testing.T) {
	admin, ana, _, _ := skillTeam(t)
	h := admin.h
	pairComputer(t, ana, "PC-Ana")
	skill := createSkill(t, ana, skillBody(reportSkillMD))
	pc := computerID(t, "PC-Ana")
	old := seedSkillRun(t, h, skill.ID, 2, pc, `C:\A`)
	fresh := seedSkillRun(t, h, skill.ID, 2, pc, `C:\B`)
	open, err := h.q.CreateSkillRun(context.Background(), sqlc.CreateSkillRunParams{SkillID: skill.ID, Version: 1, PersonID: 2, ComputerID: pc, Folder: `C:\C`, Mode: "window"})
	if err != nil {
		t.Fatal(err)
	}
	exec(t, "UPDATE skill_runs SET finished_at = now() - interval '400 days' WHERE id = $1", old)
	exec(t, "UPDATE skill_runs SET created_at = now() - interval '400 days' WHERE id = $1", open.ID)
	var out map[string]int64
	if code := admin.do("POST", "/api/security/purge", map[string]bool{"confirm": true}, &out); code != http.StatusOK || out["deleted_skill_runs"] != 1 {
		t.Fatalf("purge %d %v", code, out)
	}
	for id, want := range map[int64]int{old: 0, fresh: 1, open.ID: 1} {
		var n int
		testPool.QueryRow(context.Background(), "SELECT count(*) FROM skill_runs WHERE id = $1", id).Scan(&n)
		if n != want {
			t.Fatalf("run %d count %d want %d", id, n, want)
		}
	}
}

func TestSkillRunLateResultIgnored(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	run, job, token := takenClaudeJob(t, c)
	ctx := context.Background()
	z := evidenceZipOf(t, map[string]string{"a.txt": "x"})
	if code := postSkillFiles(t, c, token, job, z); code != http.StatusNoContent {
		t.Fatalf("files %d", code)
	}
	exec(t, "UPDATE skill_runs SET status = 'interrupted', finished_at = now(), error_message = 'parou' WHERE id = $1", run)
	before := auditCount(t, "skill_run_finish")
	c.agent("POST", "/api/agent/jobs/"+itoa(job)+"/result", token, agentproto.Result{Event: agentproto.EventFinished, FinalText: "tarde",
		Files:    []agentproto.FileEntry{{Path: "a.txt", Size: 1, Change: "changed"}},
		KeptOnPC: []agentproto.FileEntry{{Path: "b.bin", Size: 5, Change: "new"}}}, nil)
	g, _ := h.q.GetSkillRun(ctx, run)
	if g.Status != "interrupted" || g.FinalText != "" || g.ErrorMessage != "parou" {
		t.Fatalf("run changed %+v", g)
	}
	files, _ := h.q.ListSkillRunFiles(ctx, run)
	if len(files) != 1 || files[0].Change != "new" || files[0].KeptOnPc {
		t.Fatalf("files %+v", files)
	}
	if auditCount(t, "skill_run_finish") != before {
		t.Fatal("audited a late result")
	}
	if j, _ := h.q.GetJob(ctx, job); j.Status != "done" {
		t.Fatalf("job %q", j.Status)
	}
}

// I1: if queuing the job fails, nothing of the run is left behind (no
// waiting run holding the folder, no use counted).
func TestStartSkillRunAllOrNothing(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	token := pairComputer(t, c, "PC")
	c.agent("POST", "/api/agent/hello", token, agentproto.Hello{Name: "PC", Version: agentproto.Version}, nil)
	skill := createSkill(t, c, skillBody(reportSkillMD))
	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `CREATE OR REPLACE FUNCTION test_fail_claude_job() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN IF NEW.kind = 'claude' THEN RAISE EXCEPTION 'falha de teste'; END IF; RETURN NEW; END $$;
CREATE TRIGGER test_fail_claude_job BEFORE INSERT ON agent_jobs FOR EACH ROW EXECUTE FUNCTION test_fail_claude_job();`); err != nil {
		t.Fatal(err)
	}
	dropped := false
	drop := func() {
		if !dropped {
			dropped = true
			_, _ = testPool.Exec(ctx, `DROP TRIGGER IF EXISTS test_fail_claude_job ON agent_jobs; DROP FUNCTION IF EXISTS test_fail_claude_job();`)
		}
	}
	t.Cleanup(drop)
	body := map[string]any{"folder": `C:\Trabalho`}
	if code := c.do("POST", skillPath(skill.ID, "/runs"), body, nil); code != http.StatusInternalServerError {
		t.Fatalf("start with failing job %d", code)
	}
	var runs, uses int
	_ = testPool.QueryRow(ctx, "SELECT count(*) FROM skill_runs").Scan(&runs)
	_ = testPool.QueryRow(ctx, "SELECT count(*) FROM skill_uses WHERE channel = 'agente'").Scan(&uses)
	if runs != 0 || uses != 0 {
		t.Fatalf("left behind: %d runs, %d uses", runs, uses)
	}
	drop()
	if code := c.do("POST", skillPath(skill.ID, "/runs"), body, nil); code != http.StatusCreated {
		t.Fatalf("folder still busy: %d", code)
	}
}

// I2: a folder inside a .claude folder holds Claude Code's login and
// conversations; the run is refused before it is created.
func TestStartSkillRunRefusesClaudeFolder(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	token := pairComputer(t, c, "PC")
	c.agent("POST", "/api/agent/hello", token, agentproto.Hello{Name: "PC", Version: agentproto.Version}, nil)
	skill := createSkill(t, c, skillBody(reportSkillMD))
	for _, folder := range []string{`C:\Users\ana\.claude`, `C:\Users\ana\.Claude\projects`, `D:\x\.claude\`, `D:\x\.CLAUDE\y/z`} {
		var out map[string]string
		if code := c.do("POST", skillPath(skill.ID, "/runs"), map[string]any{"folder": folder}, &out); code != http.StatusBadRequest || out["code"] != "no_folder" ||
			out["error"] != "Escolha uma pasta de trabalho fora da pasta .claude: ali o Claude Code guarda o seu login e as suas conversas." {
			t.Fatalf("%s: %d %v", folder, code, out)
		}
	}
	var runs int
	_ = testPool.QueryRow(context.Background(), "SELECT count(*) FROM skill_runs").Scan(&runs)
	if runs != 0 {
		t.Fatalf("%d runs created", runs)
	}
	if code := c.do("POST", skillPath(skill.ID, "/runs"), map[string]any{"folder": `C:\Users\ana\claude-trabalho`}, nil); code != http.StatusCreated {
		t.Fatalf("similar name refused: %d", code)
	}
}

// I3: an oversized result is cut, never refused: the run closes.
func TestSkillRunResultCapped(t *testing.T) {
	c, h := newPoolClient(t)
	setupAdmin(t, c)
	run, job, token := takenClaudeJob(t, c)
	kept := make([]agentproto.FileEntry, agentproto.MaxKeptOnPC+40)
	for i := range kept {
		kept[i] = agentproto.FileEntry{Path: "node_modules/f" + itoa(int64(i)), Size: 10, Change: "new"}
	}
	big := strings.Repeat("ã", agentproto.MaxSkillRunText)
	r := agentproto.Result{Event: agentproto.EventFinished, Request: big, FinalText: big, KeptOnPC: kept, KeptOnPCMore: 5}
	if code := c.agent("POST", "/api/agent/jobs/"+itoa(job)+"/result", token, r, nil); code != http.StatusNoContent {
		t.Fatalf("result %d", code)
	}
	ctx := context.Background()
	g, err := h.q.GetSkillRun(ctx, run)
	if err != nil || g.Status != "done" || len(g.Request) > agentproto.MaxSkillRunText || len(g.FinalText) > agentproto.MaxSkillRunText || g.KeptOnPcMore != 45 {
		t.Fatalf("run status %q request %d final %d more %d (%v)", g.Status, len(g.Request), len(g.FinalText), g.KeptOnPcMore, err)
	}
	files, _ := h.q.ListSkillRunFiles(ctx, run)
	if len(files) != agentproto.MaxKeptOnPC {
		t.Fatalf("files %d", len(files))
	}
	var out skillRunJSON
	if code := c.do("GET", "/api/skill-runs/"+itoa(run), nil, &out); code != http.StatusOK || out.KeptOnPCMore != 45 {
		t.Fatalf("json %d more %d", code, out.KeptOnPCMore)
	}
}
