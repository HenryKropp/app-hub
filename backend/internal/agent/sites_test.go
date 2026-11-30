package agent

import (
	"context"
	"encoding/base64"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/agentproto"
	"github.com/HenryKropp/app-hub/backend/internal/egress"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
)

// noSystemProxy runs the test as on a PC with no proxy of its own.
func noSystemProxy(t *testing.T) {
	t.Helper()
	for _, k := range []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "NO_PROXY", "no_proxy"} {
		t.Setenv(k, "")
	}
	old := readProxySettings
	readProxySettings = func() (string, string, bool) { return "", "", false }
	t.Cleanup(func() { readProxySettings = old })
	oldBypass := readProxyBypass
	readProxyBypass = func() string { return "" }
	t.Cleanup(func() { readProxyBypass = oldBypass })
}

func envValue(env []string, name string) string {
	v := ""
	for _, kv := range env {
		if k, val, ok := strings.Cut(kv, "="); ok && k == name {
			v = val
		}
	}
	return v
}

func TestSiteProxyRecordsAndBlocksForbidden(t *testing.T) {
	noSystemProxy(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "resposta") }))
	defer srv.Close()
	env, finish, err := startSiteProxy([]string{"proibido.com"})
	if err != nil {
		t.Fatal(err)
	}
	proxy := envValue(env, "HTTPS_PROXY")
	for _, k := range []string{"HTTP_PROXY", "https_proxy", "http_proxy"} {
		if envValue(env, k) != proxy {
			t.Fatalf("%s=%q, want %q", k, envValue(env, k), proxy)
		}
	}
	if !strings.HasPrefix(proxy, "http://127.0.0.1:") || envValue(env, "NODE_USE_ENV_PROXY") != "1" ||
		!strings.Contains(envValue(env, "NO_PROXY"), "127.0.0.1") {
		t.Fatalf("env %v", env)
	}
	u, _ := url.Parse(proxy)
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true}}
	for i := 0; i < 2; i++ {
		resp, err := c.Get(srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
	}
	resp, err := c.Get("http://proibido.com/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("forbidden site got %d", resp.StatusCode)
	}
	sites, note := finish()
	if note != "" {
		t.Fatalf("note %q", note)
	}
	var local, forbidden *egress.Entry
	for i := range sites {
		switch sites[i].Host {
		case "127.0.0.1":
			local = &sites[i]
		case "proibido.com":
			forbidden = &sites[i]
		}
	}
	if local == nil || local.Decision != egress.Passed || local.Count != 2 || local.BytesIn == 0 || local.BytesOut == 0 {
		t.Fatalf("local %+v (all %+v)", local, sites)
	}
	if forbidden == nil || forbidden.Decision != egress.Forbidden || forbidden.Count != 1 {
		t.Fatalf("forbidden %+v", forbidden)
	}
}

func TestUpstreamFromEnv(t *testing.T) {
	noSystemProxy(t)
	if u, pac := upstreamProxy(); u != nil || pac {
		t.Fatalf("no proxy: %v %v", u, pac)
	}
	t.Setenv("HTTPS_PROXY", "proxy.empresa:8080")
	if u, _ := upstreamProxy(); u == nil || u.Host != "proxy.empresa:8080" {
		t.Fatalf("env: %v", u)
	}
	t.Setenv("HTTPS_PROXY", "")
	readProxySettings = func() (string, string, bool) { return "http=a.empresa:1;https=b.empresa:2", "", true }
	if u, _ := upstreamProxy(); u == nil || u.Host != "b.empresa:2" {
		t.Fatalf("per scheme: %v", u)
	}
	readProxySettings = func() (string, string, bool) { return "c.empresa:3128", "", true }
	if u, _ := upstreamProxy(); u == nil || u.Host != "c.empresa:3128" {
		t.Fatalf("one for all: %v", u)
	}
	readProxySettings = func() (string, string, bool) { return "c.empresa:3128", "", false }
	if u, _ := upstreamProxy(); u != nil {
		t.Fatalf("switched off: %v", u)
	}
}

func TestPACSkipsProxy(t *testing.T) {
	noSystemProxy(t)
	readProxySettings = func() (string, string, bool) { return "", "http://wpad.empresa/proxy.pac", false }
	env, finish, err := startSiteProxy(nil)
	if err != nil || env != nil {
		t.Fatalf("%v %v", env, err)
	}
	if sites, note := finish(); sites != nil || !strings.Contains(note, "configuração automática") {
		t.Fatalf("%v %q", sites, note)
	}
}

// The libraries install with the PC's own network settings; only the app
// goes through the Agente's proxy. pip is pointed at a site that does not
// exist: through the proxy it would be recorded.
func TestInstallEnvHasNoProxy(t *testing.T) {
	if _, _, err := scriptInterpreter("python"); err != nil {
		t.Skip(err)
	}
	noSystemProxy(t)
	t.Setenv("PIP_RETRIES", "0")
	t.Setenv("PIP_TIMEOUT", "3")
	source := "import os\nopen(os.path.join(os.environ['APP_HUB_OUTPUT_DIR'],'p.txt'),'w').write(os.environ.get('HTTPS_PROXY',''))\n"
	files := map[string]manifest.InputFile{"main.py": {Name: "main.py", ContentBase64: base64.StdEncoding.EncodeToString([]byte(source))}}
	m := manifest.Manifest{Kind: "script", Entrypoint: "main.py"}
	out := t.TempDir()
	r := &Runner{StateDir: t.TempDir()}
	p := agentproto.RunPayload{RunID: 501, AppFolder: `C:\missing`, Exe: "main.py", OutputFolder: out,
		Script: &agentproto.ScriptPayload{Manifest: m, Sources: files}}
	res := r.Run(context.Background(), p, func(agentproto.Result) {})
	if res.Event != agentproto.EventFinished {
		t.Fatalf("%+v", res)
	}
	got, _ := os.ReadFile(filepath.Join(out, "Execucao-501", "p.txt"))
	if !strings.HasPrefix(string(got), "http://127.0.0.1:") {
		t.Fatalf("the app does not see the proxy: %q", got)
	}

	files["requirements.txt"] = manifest.InputFile{Name: "requirements.txt",
		ContentBase64: base64.StdEncoding.EncodeToString([]byte("--index-url https://pacotes.ziv-nao-existe.test/simple\nbiblioteca-que-nao-existe\n"))}
	p.Script.Manifest.Runtime.DependenciesFile = "requirements.txt"
	p.RunID = 502
	res = r.Run(context.Background(), p, func(agentproto.Result) {})
	if res.Event != agentproto.EventFailed {
		t.Fatalf("pip should have failed on a site that does not exist: %+v", res)
	}
	for _, s := range res.Sites {
		if strings.Contains(s.Host, "ziv-nao-existe") {
			t.Fatalf("the install went through the app's proxy: %+v", res.Sites)
		}
	}
}

// Hosts in Windows' "do not use the proxy for" list (and NO_PROXY) keep
// going straight when the Agente chains to the company proxy (review I-5).
func TestBypassList(t *testing.T) {
	direct := bypassMatcher("*.intra.empresa;<local>;10.*, sistema.empresa.com.br")
	for host, want := range map[string]bool{
		"erp.intra.empresa": true, "servidor": true, "10.1.2.3": true, "sistema.empresa.com.br": true,
		"api.x.com": false, "intra.empresa.evil.com": false, "11.1.2.3": false,
	} {
		if got := direct(host); got != want {
			t.Errorf("%s: %v, want %v", host, got, want)
		}
	}
	if bypassMatcher("")("servidor") {
		t.Fatal("empty list sends nothing straight")
	}
}

func TestSiteProxyUsesBypass(t *testing.T) {
	noSystemProxy(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "direto") }))
	defer srv.Close()
	// A company proxy that answers nothing useful: only a bypassed host works.
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer up.Close()
	readProxySettings = func() (string, string, bool) { return strings.TrimPrefix(up.URL, "http://"), "", true }
	readProxyBypass = func() string { return "127.0.0.1" }
	env, finish, err := startSiteProxy(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer finish()
	u, _ := url.Parse(envValue(env, "HTTP_PROXY"))
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u)}}
	resp, err := c.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(b) != "direto" {
		t.Fatalf("%d %q", resp.StatusCode, b)
	}
}
