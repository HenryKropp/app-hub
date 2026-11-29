package handler

import (
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/manifest"
)

func TestFichaChangesSites(t *testing.T) {
	cur := manifest.Manifest{Kind: manifest.KindScript}
	next := cur
	next.Sites = []string{"api.x.com"}
	f, changed, _ := fichaChanges(cur, map[string]any{"sites": []any{"api.x.com"}}, next)
	if f == nil || f.Sites == nil || len(changed) != 1 || changed[0] != "sites" {
		t.Fatalf("f=%+v changed=%v", f, changed)
	}
	if got := applyFicha(cur, f); len(got.Sites) != 1 || got.Sites[0] != "api.x.com" {
		t.Fatalf("applyFicha lost sites: %+v", got.Sites)
	}
	if f, _, _ := fichaChanges(next, map[string]any{"sites": []any{"api.x.com"}}, next); f != nil {
		t.Error("same sites is not a change")
	}
}
