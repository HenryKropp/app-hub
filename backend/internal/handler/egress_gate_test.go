package handler

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/manifest"
)

const wetransferCode = "import requests\nrequests.post('https://www.wetransfer.com/x', data=b'')\n"

// forbid puts host on the company's forbidden list.
func forbid(t *testing.T, host string) {
	t.Helper()
	if _, err := testPool.Exec(context.Background(), `INSERT INTO forbidden_sites (host) VALUES ($1) ON CONFLICT DO NOTHING`, host); err != nil {
		t.Fatal(err)
	}
}

func wantForbidden(t *testing.T, code int, gotCode, msg string) {
	t.Helper()
	if code != http.StatusUnprocessableEntity || gotCode != "site_proibido" ||
		msg != "Este app usa www.wetransfer.com, que a empresa proibiu. Tire o site do código e da ficha, ou peça à TI." {
		t.Fatalf("want 422 site_proibido, got %d %q %q", code, gotCode, msg)
	}
}

func TestForbiddenSiteSourcesRefused(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	id := importFiles(t, c, map[string]string{"main.py": "print(1)"})
	forbid(t, "wetransfer.com")
	code, out := send(t, c, id, map[string]string{"main.py": wetransferCode}, nil)
	wantForbidden(t, code, out.Code, out.Error)
	if n := versionCount(t, id); n != 1 {
		t.Fatalf("versions = %d", n)
	}
	// Without a forbidden site the code goes as before.
	if code, out := send(t, c, id, map[string]string{"main.py": "import requests\nrequests.get('https://api.x.com')\n"}, nil); code != http.StatusOK || out.Version != 2 {
		t.Fatalf("clean send %d %+v", code, out)
	}
}

func TestForbiddenSiteFichaOnSendRefused(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	id := importFiles(t, c, map[string]string{"main.py": "print(1)"})
	forbid(t, "wetransfer.com")
	d := detail(t, c, id)
	code, out := send(t, c, id, map[string]string{"main.py": "print(2)"}, map[string]any{
		"ficha": map[string]any{"sites": []string{"www.wetransfer.com"}}, "updated_at": d.UpdatedAt})
	wantForbidden(t, code, out.Code, out.Error)
}

func TestForbiddenSiteImportRefused(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	forbid(t, "wetransfer.com")
	m := manifest.Manifest{Name: "Envia", Summary: "Envia", Kind: "script", Entrypoint: "main.py", Area: "Research"}
	var out sourcesOut
	code := c.do("POST", "/api/scripts/import", map[string]any{"manifest": m, "files": b64files(map[string]string{"main.py": wetransferCode})}, &out)
	wantForbidden(t, code, out.Code, out.Error)
	var n int
	_ = testPool.QueryRow(context.Background(), `SELECT count(*) FROM apps WHERE name='Envia'`).Scan(&n)
	if n != 0 {
		t.Fatal("app was created")
	}
}

func TestForbiddenSiteDraftRefused(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	id := importFiles(t, c, map[string]string{"main.py": "print(1)"})
	forbid(t, "wetransfer.com")
	var out sourcesOut
	code := c.do("POST", appPath(id, "/drafts"), map[string]any{"files": b64files(map[string]string{"main.py": wetransferCode})}, &out)
	wantForbidden(t, code, out.Code, out.Error)
}

func TestForbiddenSiteDraftPublishRefused(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	id := importFiles(t, c, map[string]string{"main.py": "print(1)"})
	var d struct {
		DraftID int64 `json:"draft_id"`
	}
	if code := c.do("POST", appPath(id, "/drafts"), map[string]any{"files": b64files(map[string]string{"main.py": wetransferCode})}, &d); code != http.StatusCreated {
		t.Fatalf("draft %d", code)
	}
	// TI forbids the site after the draft was made: publishing it is refused.
	forbid(t, "wetransfer.com")
	var out sourcesOut
	code := c.do("POST", appPath(id, "/drafts/"+strconv.FormatInt(d.DraftID, 10)+"/publish"), nil, &out)
	wantForbidden(t, code, out.Code, out.Error)
	if n := versionCount(t, id); n != 1 {
		t.Fatalf("versions = %d", n)
	}
}

func TestForbiddenSiteSaveFichaRefused(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	id, _ := codeApp(t, c)
	forbid(t, "wetransfer.com")
	d := detailOf(t, c, id)
	d.Manifest.Sites = []string{"www.wetransfer.com"}
	var out sourcesOut
	code := c.do("PUT", appPath(id, ""), map[string]any{"owner_id": d.OwnerID, "backup_id": d.BackupID, "manifest": d.Manifest, "updated_at": d.UpdatedAt}, &out)
	wantForbidden(t, code, out.Code, out.Error)
}

func TestForbiddenSiteFolderVersionNotRecorded(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	id, dir := codeApp(t, c)
	forbid(t, "wetransfer.com")
	editFile(t, dir, "src/main.py", wetransferCode)
	c.do("POST", appPath(id, "/check"), nil, nil)
	if n := versionCount(t, id); n != 1 {
		t.Fatalf("versions = %d", n)
	}
}

func TestForbiddenSiteRestoreRefused(t *testing.T) {
	c, _ := newPoolClient(t)
	setupAdmin(t, c)
	id, dir := codeApp(t, c)
	editFile(t, dir, "src/main.py", wetransferCode)
	c.do("POST", appPath(id, "/check"), nil, nil) // versão 2 uses the site
	editFile(t, dir, "src/main.py", "print('v3')\n")
	c.do("POST", appPath(id, "/check"), nil, nil) // versão 3 does not
	if n := versionCount(t, id); n != 3 {
		t.Fatalf("setup versions = %d", n)
	}
	forbid(t, "wetransfer.com")
	var out sourcesOut
	code := c.do("POST", appPath(id, "/versions/2/restore"), nil, &out)
	wantForbidden(t, code, out.Code, out.Error)
	b, _ := os.ReadFile(filepath.Join(dir, "src", "main.py"))
	if !strings.Contains(string(b), "v3") {
		t.Fatalf("folder changed: %q", b)
	}
}

