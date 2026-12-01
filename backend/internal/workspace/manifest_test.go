package workspace

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/database/sqlc"
)

func TestPortalAppManifestPerCompany(t *testing.T) {
	p, _, srv := testPortal(t)
	if _, err := p.create(context.Background(), "Teste", "teste", sqlc.Person{Name: "Ana", Email: "ana@example.com", PasswordHash: "x"}, false); err != nil {
		t.Fatal(err)
	}
	type manifest struct {
		ID, Name, StartURL, Scope, Display string
	}
	get := func(path string) manifest {
		t.Helper()
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/manifest+json" {
			t.Fatalf("%s: %d %q", path, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		var raw struct {
			ID       string `json:"id"`
			Name     string `json:"name"`
			StartURL string `json:"start_url"`
			Scope    string `json:"scope"`
			Display  string `json:"display"`
		}
		if err := json.Unmarshal(body, &raw); err != nil {
			t.Fatalf("%s: %v in %s", path, err, body)
		}
		return manifest{raw.ID, raw.Name, raw.StartURL, raw.Scope, raw.Display}
	}
	if got := get("/manifest.webmanifest"); got != (manifest{"/", "Ziv", "/", "/", "standalone"}) {
		t.Fatalf("principal: %+v", got)
	}
	// Each company is its own app and opens straight into that company.
	if got := get("/w/teste/manifest.webmanifest"); got != (manifest{"/w/teste/", "Ziv · Teste", "/w/teste/", "/w/teste/", "standalone"}) {
		t.Fatalf("teste: %+v", got)
	}
	// A company that does not exist has no app.
	if resp, err := http.Get(srv.URL + "/w/nao-existe/manifest.webmanifest"); err != nil || resp.StatusCode != 404 {
		t.Fatalf("unknown company: %v %v", resp, err)
	}
	// The service worker is a real file, never the web app page.
	resp, err := http.Get(srv.URL + "/sw.js")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.Header.Get("Content-Type") == "text/html; charset=utf-8" && resp.StatusCode == 200 {
		t.Fatal("/sw.js answered with the web app page")
	}
}
