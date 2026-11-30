package handler

import (
	"context"
	"testing"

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
