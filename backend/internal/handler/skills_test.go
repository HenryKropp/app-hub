package handler

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

const skillMD = "---\nname: PDF em tabela\ndescription: Converte PDF em planilha\n---\nPasso 1: leia o PDF."

func skillBody(md string, extra ...map[string]any) map[string]any {
	files := []map[string]any{{"path": "SKILL.md", "content": md}}
	b := map[string]any{"area_id": 1, "files": files}
	for _, e := range extra {
		for k, v := range e {
			b[k] = v
		}
	}
	return b
}

func createSkill(t *testing.T, c *client, body map[string]any) skillDetailJSON {
	t.Helper()
	var d skillDetailJSON
	if code := c.do("POST", "/api/skills", body, &d); code != http.StatusCreated {
		t.Fatalf("create skill = %d", code)
	}
	return d
}

// skillTeam is team() with Ana (id 2) in area 1: a skill is stored only in
// an area of the person (ADR 052).
func skillTeam(t *testing.T) (admin, ana, bia *client, appID int64) {
	t.Helper()
	admin, ana, bia, appID = team(t)
	exec(t, "INSERT INTO area_members (area_id, person_id) VALUES (1, 2)")
	return
}

func skillPath(id int64, rest string) string { return fmt.Sprintf("/api/skills/%d%s", id, rest) }

func TestCreateSkillVisibleToAreaOnly(t *testing.T) {
	_, ana, bia, _ := skillTeam(t)
	d := createSkill(t, ana, skillBody(skillMD))
	if d.Name != "PDF em tabela" || d.Description != "Converte PDF em planilha" || !d.Restricted || d.Current != 1 || !strings.Contains(d.SkillMD, "Passo 1") {
		t.Fatalf("detail %+v", d)
	}
	var list []skillSummaryJSON
	if ana.do("GET", "/api/skills", nil, &list); len(list) != 1 {
		t.Fatalf("owner list %+v", list)
	}
	// Bia is not in the skill's area.
	list = nil
	if bia.do("GET", "/api/skills", nil, &list); len(list) != 0 {
		t.Fatalf("outsider list %+v", list)
	}
	for _, p := range []string{"", "/files?path=SKILL.md"} {
		if code := bia.do("GET", skillPath(d.ID, p), nil, nil); code != http.StatusNotFound {
			t.Fatalf("outsider GET %q = %d", p, code)
		}
	}
	if code := bia.do("POST", skillPath(d.ID, "/uses"), nil, nil); code != http.StatusNotFound {
		t.Fatalf("outsider use = %d", code)
	}
	// A member of the area sees it at once, without approval.
	exec(t, "INSERT INTO area_members (area_id, person_id) VALUES (1, 3)")
	var f struct{ Path, Content string }
	if code := bia.do("GET", skillPath(d.ID, "/files?path=SKILL.md"), nil, &f); code != http.StatusOK || !strings.Contains(f.Content, "Passo 1") {
		t.Fatalf("member file %d %+v", code, f)
	}
}

func TestSkillNameUniqueIgnoringCase(t *testing.T) {
	_, ana, _, _ := skillTeam(t)
	createSkill(t, ana, skillBody(skillMD))
	var e struct{ Code string }
	md := strings.Replace(skillMD, "PDF em tabela", "pdf EM tabela", 1)
	if code := ana.do("POST", "/api/skills", skillBody(md), &e); code != http.StatusConflict || e.Code != "skill_name_taken" {
		t.Fatalf("dup = %d %+v", code, e)
	}
}

func TestSkillZipWithTopFolder(t *testing.T) {
	_, ana, _, _ := skillTeam(t)
	z := zipOf(t, map[string]string{"pdf/SKILL.md": skillMD, "pdf/modelo.csv": "a,b"})
	var d skillDetailJSON
	code := ana.do("POST", "/api/skills", map[string]any{"area_id": 1, "zip_base64": base64.StdEncoding.EncodeToString(z)}, &d)
	if code != http.StatusCreated || len(d.Files) != 2 || d.Files[0].Path != "SKILL.md" || d.Files[1].Path != "modelo.csv" {
		t.Fatalf("%d %+v", code, d.Files)
	}
}

func TestSkillRefusesBinaryAndMissingName(t *testing.T) {
	_, ana, _, _ := skillTeam(t)
	var e struct{ Error string }
	if code := ana.do("POST", "/api/skills", skillBody("sem topo"), &e); code != http.StatusBadRequest || !strings.Contains(e.Error, "name:") {
		t.Fatalf("no name = %d %q", code, e.Error)
	}
	b := skillBody(skillMD)
	b["files"] = append(b["files"].([]map[string]any), map[string]any{"path": "logo.png", "content": "\x89PNG\x00"})
	if code := ana.do("POST", "/api/skills", b, &e); code != http.StatusBadRequest || !strings.Contains(e.Error, "logo.png") {
		t.Fatalf("binary = %d %q", code, e.Error)
	}
}

func TestSkillOwnerCannotWiden(t *testing.T) {
	admin, ana, bia, _ := skillTeam(t)
	d := createSkill(t, ana, skillBody(skillMD))
	if d.Can.Audience {
		t.Fatalf("owner has audience: %+v", d.Can)
	}
	open := map[string]any{"restricted": false, "area_ids": []int64{}, "person_ids": []int64{}}
	if code := ana.do("PUT", skillPath(d.ID, "/access"), open, nil); code != http.StatusForbidden {
		t.Fatalf("owner opens = %d", code)
	}
	if code := ana.do("PUT", skillPath(d.ID, ""), map[string]any{"area_id": 2}, nil); code != http.StatusForbidden {
		t.Fatalf("owner moves area = %d", code)
	}
	// The owner may still edit the ficha.
	if code := ana.do("PUT", skillPath(d.ID, ""), map[string]any{"tags": []string{"pdf"}}, nil); code != http.StatusOK {
		t.Fatalf("owner tags = %d", code)
	}
	if code := admin.do("PUT", skillPath(d.ID, "/access"), open, nil); code != http.StatusOK {
		t.Fatalf("admin opens = %d", code)
	}
	if code := bia.do("GET", skillPath(d.ID, ""), nil, nil); code != http.StatusOK {
		t.Fatalf("bia after open = %d", code)
	}
}

func TestSkillOpenRequest(t *testing.T) {
	admin, ana, bia, _ := skillTeam(t)
	d := createSkill(t, ana, skillBody(skillMD))
	var got skillDetailJSON
	if code := ana.do("POST", skillPath(d.ID, "/open-request"), nil, &got); code != http.StatusOK || got.OpenRequest == nil || got.OpenRequest.ByName != "Ana" {
		t.Fatalf("request = %d %+v", code, got.OpenRequest)
	}
	var reqs []skillOpenRequestRow
	if admin.do("GET", "/api/skills/open-requests", nil, &reqs); len(reqs) != 1 || reqs[0].ID != d.ID || reqs[0].RequestedBy != "Ana" {
		t.Fatalf("admin requests %+v", reqs)
	}
	reqs = nil
	if bia.do("GET", "/api/skills/open-requests", nil, &reqs); len(reqs) != 0 {
		t.Fatalf("bia requests %+v", reqs)
	}
	admin.do("PUT", skillPath(d.ID, "/access"), map[string]any{"restricted": false, "area_ids": []int64{}, "person_ids": []int64{}}, nil)
	reqs = nil
	if admin.do("GET", "/api/skills/open-requests", nil, &reqs); len(reqs) != 0 {
		t.Fatalf("request not cleared %+v", reqs)
	}
}

func TestSkillScriptOffChannel(t *testing.T) {
	_, ana, _, _ := skillTeam(t)
	exec(t, "UPDATE security_settings SET code_channel = 'mcp'")
	b := skillBody(skillMD)
	b["files"] = append(b["files"].([]map[string]any), map[string]any{"path": "scripts/a.py", "content": "print(1)"})
	if code := ana.do("POST", "/api/skills", b, nil); code != http.StatusForbidden {
		t.Fatalf("script off channel = %d", code)
	}
	d := createSkill(t, ana, skillBody(skillMD))
	if d.HasScript {
		t.Fatalf("%+v", d)
	}
}

func TestSkillSecretsConfirm(t *testing.T) {
	_, ana, _, _ := skillTeam(t)
	b := skillBody(skillMD)
	b["files"] = append(b["files"].([]map[string]any), map[string]any{"path": "uso.md", "content": "client('ghp_0123456789abcdefghijklmnopqrstuvwxyz')"})
	var e struct{ Code string }
	if code := ana.do("POST", "/api/skills", b, &e); code != http.StatusConflict || e.Code != "skill_secrets_confirmation_required" {
		t.Fatalf("secrets = %d %+v", code, e)
	}
	b["confirm_secrets"] = true
	createSkill(t, ana, b)
}

func TestSkillNewVersionRenames(t *testing.T) {
	_, ana, _, _ := skillTeam(t)
	d := createSkill(t, ana, skillBody(skillMD))
	other := createSkill(t, ana, skillBody(strings.Replace(skillMD, "PDF em tabela", "Outra", 1)))
	var got skillDetailJSON
	renamed := strings.Replace(skillMD, "PDF em tabela", "PDF para planilha", 1)
	if code := ana.do("POST", skillPath(d.ID, "/versions"), map[string]any{"files": []map[string]any{{"path": "SKILL.md", "content": renamed}}}, &got); code != http.StatusCreated || got.Name != "PDF para planilha" || got.Current != 2 {
		t.Fatalf("rename = %d %+v", code, got)
	}
	var e struct{ Code string }
	taken := strings.Replace(skillMD, "PDF em tabela", "outra", 1)
	if code := ana.do("POST", skillPath(d.ID, "/versions"), map[string]any{"files": []map[string]any{{"path": "SKILL.md", "content": taken}}}, &e); code != http.StatusConflict || e.Code != "skill_name_taken" {
		t.Fatalf("taken = %d %+v (other %d)", code, e, other.ID)
	}
	// Back to version 1: the name follows it.
	if code := ana.do("POST", skillPath(d.ID, "/versions/1/restore"), nil, &got); code != http.StatusCreated || got.Name != "PDF em tabela" || got.Current != 3 {
		t.Fatalf("restore = %d %+v", code, got)
	}
}

func TestSkillUseRecorded(t *testing.T) {
	_, ana, _, _ := skillTeam(t)
	d := createSkill(t, ana, skillBody(skillMD))
	for i := 0; i < 2; i++ {
		if code := ana.do("POST", skillPath(d.ID, "/uses"), nil, nil); code != http.StatusNoContent {
			t.Fatalf("use = %d", code)
		}
	}
	var list []skillSummaryJSON
	if ana.do("GET", "/api/skills", nil, &list); len(list) != 1 || list[0].Users30d != 1 {
		t.Fatalf("%+v", list)
	}
}

func TestSkillCreateOnlyInOwnArea(t *testing.T) {
	_, ana, _, _ := team(t) // Ana in no area
	var e struct{ Error string }
	if code := ana.do("POST", "/api/skills", skillBody(skillMD), &e); code != http.StatusForbidden || !strings.Contains(e.Error, "área") {
		t.Fatalf("no area = %d %+v", code, e)
	}
	exec(t, "INSERT INTO area_members (area_id, person_id) VALUES (2, 2)")
	if code := ana.do("POST", "/api/skills", skillBody(skillMD), nil); code != http.StatusForbidden {
		t.Fatalf("other area = %d", code)
	}
	createSkill(t, ana, skillBody(skillMD, map[string]any{"area_id": 2}))
}

func TestSkillAreaMoveSwapsViewer(t *testing.T) {
	admin, ana, bia, _ := skillTeam(t)
	d := createSkill(t, ana, skillBody(skillMD))
	exec(t, "INSERT INTO area_members (area_id, person_id) VALUES (2, 3)")
	if code := admin.do("PUT", skillPath(d.ID, ""), map[string]any{"area_id": 2}, nil); code != http.StatusOK {
		t.Fatalf("move = %d", code)
	}
	// Area 2 (Bia) sees it now; area 1 no longer lists it as viewer.
	var got skillDetailJSON
	if code := bia.do("GET", skillPath(d.ID, ""), nil, &got); code != http.StatusOK || got.Area == "" {
		t.Fatalf("new area member = %d", code)
	}
	var n int
	if err := testPool.QueryRow(context.Background(), `SELECT count(*) FROM skill_viewers WHERE skill_id = $1 AND area_id = 1`, d.ID).Scan(&n); err != nil || n != 0 {
		t.Fatalf("old area viewer rows %d %v", n, err)
	}
}
