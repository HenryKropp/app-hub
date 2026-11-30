package agent

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/HenryKropp/app-hub/backend/internal/agentproto"
)

// fakeClaude simulates Claude Code: records how it was opened, writes a
// session file into home (unless noSession) and files into the folder.
type fakeClaude struct {
	home      string
	findErr   error
	noSession bool
	write     map[string]string
	big       []string // files of 4 MB each
	path, dir string
	args      []string
	launched  bool
}

func (f *fakeClaude) Find() (string, error) {
	if f.findErr != nil {
		return "", f.findErr
	}
	return `C:\Users\p\.local\bin\claude.exe`, nil
}

func (f *fakeClaude) Launch(ctx context.Context, path, dir string, args []string) (int, error) {
	f.launched = true
	f.path, f.dir, f.args = path, dir, append([]string(nil), args...)
	for rel, c := range f.write {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		_ = os.WriteFile(p, []byte(c), 0o644)
	}
	for _, rel := range f.big {
		_ = os.WriteFile(filepath.Join(dir, rel), bytes.Repeat([]byte("x"), 4<<20), 0o644)
	}
	if !f.noSession && len(args) >= 2 {
		proj := filepath.Join(f.home, ".claude", "projects", "C--pasta")
		_ = os.MkdirAll(proj, 0o755)
		session := `{"type":"user","message":{"role":"user","content":"` + args[2] + `"}}
{"type":"user","message":{"role":"user","content":"faça o relatório de outubro"}}
{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Pronto: relatorio.xlsx gravado."}]}}
`
		_ = os.WriteFile(filepath.Join(proj, args[1]+".jsonl"), []byte(session), 0o644)
	}
	return 1, nil // closing the window: the exit code is ignored
}

var uuidV4Re = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

func claudePayload(folder string) agentproto.ClaudePayload {
	return agentproto.ClaudePayload{SkillRunID: 42, Slug: "relatorio", Folder: folder, Mode: "window",
		Files: map[string]string{"SKILL.md": "---\nname: ziv-relatorio\n---\nFaça o relatório.", "scripts/puxa.py": "print(1)"}}
}

type uploads struct{ zips [][]byte }

func (u *uploads) fn(err error) func(io.Reader) error {
	return func(r io.Reader) error {
		b, _ := io.ReadAll(r)
		u.zips = append(u.zips, b)
		return err
	}
}

func zipNames(t *testing.T, b []byte) []string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	sort.Strings(names)
	return names
}

func runClaude(t *testing.T, f *fakeClaude, p agentproto.ClaudePayload, up func(io.Reader) error) (agentproto.Result, []string) {
	t.Helper()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	r := &Runner{Claude: f, StateDir: t.TempDir()}
	var events []string
	res := r.RunClaude(context.Background(), p, f.home, func(x agentproto.Result) { events = append(events, x.Event) }, up)
	return res, events
}

func TestClaudeRunsAndCollects(t *testing.T) {
	folder := t.TempDir()
	write(t, folder, "antigo.txt", "já estava")
	f := &fakeClaude{home: t.TempDir(), write: map[string]string{"relatorio.xlsx": "PK-planilha"}}
	u := &uploads{}
	res, events := runClaude(t, f, claudePayload(folder), u.fn(nil))
	if res.Event != agentproto.EventFinished || res.TextUnreadable {
		t.Fatalf("result %+v", res)
	}
	if len(events) != 1 || events[0] != agentproto.EventStarted {
		t.Fatalf("events %v", events)
	}
	if len(f.args) != 3 || f.args[0] != "--session-id" || !uuidV4Re.MatchString(f.args[1]) || f.args[2] != "Use a skill ziv-relatorio." {
		t.Fatalf("args %q", f.args)
	}
	if f.dir != folder || f.path != `C:\Users\p\.local\bin\claude.exe` {
		t.Fatalf("launched %q in %q", f.path, f.dir)
	}
	if res.FinalText != "Pronto: relatorio.xlsx gravado." || !strings.Contains(res.Request, "faça o relatório de outubro") {
		t.Fatalf("text %q / %q", res.Request, res.FinalText)
	}
	if len(u.zips) != 1 {
		t.Fatalf("uploads %d", len(u.zips))
	}
	if got := zipNames(t, u.zips[0]); len(got) != 1 || got[0] != "relatorio.xlsx" {
		t.Fatalf("zip %v", got)
	}
	if len(res.Files) != 1 || res.Files[0].Path != "relatorio.xlsx" || len(res.KeptOnPC) != 0 {
		t.Fatalf("files %+v kept %+v", res.Files, res.KeptOnPC)
	}
	b, err := os.ReadFile(filepath.Join(folder, ".claude", "skills", "ziv-relatorio", "scripts", "puxa.py"))
	if err != nil || string(b) != "print(1)" {
		t.Fatalf("skill file %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(folder, ".ziv")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("no extra, no .ziv folder: %v", err)
	}
}

func TestClaudeExtraNeverOnCommandLine(t *testing.T) {
	folder := t.TempDir()
	extra := "a\" & del %x% | b\nção"
	p := claudePayload(folder)
	p.Extra = extra
	f := &fakeClaude{home: t.TempDir()}
	res, _ := runClaude(t, f, p, (&uploads{}).fn(nil))
	if res.Event != agentproto.EventFinished {
		t.Fatalf("result %+v", res)
	}
	for _, a := range f.args {
		for _, part := range []string{"a\"", "&", "del", "%x%", "|", "ção", "\n"} {
			if strings.Contains(a, part) {
				t.Fatalf("arg %q holds %q", a, part)
			}
		}
	}
	if want := "Use a skill ziv-relatorio. O pedido está no arquivo .ziv/pedido-42.txt."; f.args[2] != want {
		t.Fatalf("prompt %q", f.args[2])
	}
	b, err := os.ReadFile(filepath.Join(folder, ".ziv", "pedido-42.txt"))
	if err != nil || string(b) != extra {
		t.Fatalf("pedido %q %v", b, err)
	}
	if len(res.Files) != 0 || len(res.KeptOnPC) != 0 {
		t.Fatalf(".ziv must not be sent: %+v %+v", res.Files, res.KeptOnPC)
	}
}

func TestClaudeKeepsOtherSkills(t *testing.T) {
	folder := t.TempDir()
	mine := "---\nname: minha-skill\n---\nminha"
	write(t, folder, ".claude/skills/minha-skill/SKILL.md", mine)
	write(t, folder, ".claude/skills/ziv-relatorio/velho.md", "da execução anterior")
	f := &fakeClaude{home: t.TempDir()}
	res, _ := runClaude(t, f, claudePayload(folder), (&uploads{}).fn(nil))
	if res.Event != agentproto.EventFinished {
		t.Fatalf("result %+v", res)
	}
	b, err := os.ReadFile(filepath.Join(folder, ".claude", "skills", "minha-skill", "SKILL.md"))
	if err != nil || string(b) != mine {
		t.Fatalf("other skill %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(folder, ".claude", "skills", "ziv-relatorio", "velho.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ziv-relatorio must be replaced: %v", err)
	}
	if len(res.Files) != 0 {
		t.Fatalf("skill files must not be sent: %+v", res.Files)
	}
}

func TestClaudeNoTranscript(t *testing.T) {
	f := &fakeClaude{home: t.TempDir(), noSession: true}
	u := &uploads{}
	res, _ := runClaude(t, f, claudePayload(t.TempDir()), u.fn(nil))
	if res.Event != agentproto.EventFinished || !res.TextUnreadable || res.FinalText != "" {
		t.Fatalf("result %+v", res)
	}
	if len(u.zips) != 0 {
		t.Fatalf("nothing to send, but uploaded %d", len(u.zips))
	}
}

func TestClaudeUploadCeiling(t *testing.T) {
	f := &fakeClaude{home: t.TempDir(), big: []string{"a.bin", "b.bin", "c.bin"}}
	u := &uploads{}
	res, _ := runClaude(t, f, claudePayload(t.TempDir()), u.fn(nil))
	if res.Event != agentproto.EventFinished || len(u.zips) != 1 {
		t.Fatalf("result %+v uploads %d", res, len(u.zips))
	}
	if got := zipNames(t, u.zips[0]); len(got) != 2 || got[0] != "a.bin" || got[1] != "b.bin" {
		t.Fatalf("zip %v", got)
	}
	if len(res.Files) != 2 || len(res.KeptOnPC) != 1 || res.KeptOnPC[0].Path != "c.bin" {
		t.Fatalf("files %+v kept %+v", res.Files, res.KeptOnPC)
	}
}

func TestClaudeUploadFailsStillFinishes(t *testing.T) {
	f := &fakeClaude{home: t.TempDir(), write: map[string]string{"relatorio.xlsx": "PK"}}
	res, _ := runClaude(t, f, claudePayload(t.TempDir()), (&uploads{}).fn(errors.New("rede caiu")))
	if res.Event != agentproto.EventFinished || len(res.Files) != 0 || len(res.KeptOnPC) != 1 {
		t.Fatalf("result %+v", res)
	}
}

func TestClaudeNotInstalled(t *testing.T) {
	folder := t.TempDir()
	f := &fakeClaude{home: t.TempDir(), findErr: errors.New("not found")}
	res, _ := runClaude(t, f, claudePayload(folder), (&uploads{}).fn(nil))
	if res.Event != agentproto.EventFailed || res.Error != "Instale o Claude Code neste computador e entre com sua conta. Depois tente de novo." {
		t.Fatalf("result %+v", res)
	}
	if f.launched {
		t.Fatal("launched without Claude Code")
	}
}

func TestClaudeBadPayload(t *testing.T) {
	cases := map[string]func(*agentproto.ClaudePayload){
		"slug":      func(p *agentproto.ClaudePayload) { p.Slug = "../x" },
		"run id":    func(p *agentproto.ClaudePayload) { p.SkillRunID = 0 },
		"relative":  func(p *agentproto.ClaudePayload) { p.Folder = "pasta" },
		"mode":      func(p *agentproto.ClaudePayload) { p.Mode = "background" },
		"file path": func(p *agentproto.ClaudePayload) { p.Files["../fora.md"] = "x" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			folder := t.TempDir()
			p := claudePayload(folder)
			mutate(&p)
			f := &fakeClaude{home: t.TempDir()}
			res, events := runClaude(t, f, p, (&uploads{}).fn(nil))
			if res.Event != agentproto.EventFailed || f.launched || len(events) != 0 {
				t.Fatalf("result %+v launched %v", res, f.launched)
			}
			entries, _ := os.ReadDir(folder)
			if len(entries) != 0 {
				t.Fatalf("wrote %v", entries)
			}
			if _, err := os.Stat(filepath.Join(filepath.Dir(folder), "fora.md")); err == nil {
				t.Fatal("wrote outside the folder")
			}
		})
	}
}

func TestCmdArgsCheck(t *testing.T) {
	ok := []string{"--session-id", "0b7c2d1e-8f3a-4b5c-9d6e-7f8091a2b3c4", "Use a skill ziv-relatorio. O pedido está no arquivo .ziv/pedido-42.txt."}
	if err := checkCmdArgs(ok); err != nil {
		t.Fatalf("fixed args refused: %v", err)
	}
	for _, bad := range []string{`a"b`, "a&b", "a|b", "a<b", "a>b", "a^b", "a%b", "a!b", "a(b", "a)b", "a\nb", "a\rb"} {
		if err := checkCmdArgs([]string{"--session-id", bad}); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestNewSessionID(t *testing.T) {
	a, b := newSessionID(), newSessionID()
	if !uuidV4Re.MatchString(a) || a == b {
		t.Fatalf("%q %q", a, b)
	}
}

func TestClientUploadSkillFiles(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/agent/jobs/7/skill-files" || r.Header.Get("Content-Type") != "application/zip" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		b, _ := io.ReadAll(r.Body)
		got = string(b)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Token: "t", HTTP: srv.Client()}
	if err := c.UploadSkillFiles(context.Background(), 7, strings.NewReader("PK")); err != nil || got != "PK" {
		t.Fatalf("%q %v", got, err)
	}
	if err := c.UploadSkillFiles(context.Background(), 8, strings.NewReader("PK")); err == nil {
		t.Fatal("400 must fail")
	}
}

func TestClaudeRefusesHomeAndAbove(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "Users", "p")
	if err := os.MkdirAll(filepath.Join(home, "Documents", "relatorios"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{home, home + string(filepath.Separator), filepath.Join(root, "Users"), root} {
		f := &fakeClaude{home: home}
		res, _ := runClaude(t, f, claudePayload(folder), (&uploads{}).fn(nil))
		if res.Event != agentproto.EventFailed || f.launched ||
			res.Error != "Escolha uma pasta de trabalho, não a pasta do usuário inteira. Por exemplo, uma pasta dentro de Documentos." {
			t.Fatalf("%s: %+v", folder, res)
		}
		if _, err := os.Stat(filepath.Join(folder, ".claude")); err == nil {
			t.Fatalf("%s: wrote the skill", folder)
		}
	}
	f := &fakeClaude{home: home}
	res, _ := runClaude(t, f, claudePayload(filepath.Join(home, "Documents", "relatorios")), (&uploads{}).fn(nil))
	if res.Event != agentproto.EventFinished || !f.launched {
		t.Fatalf("subfolder of home refused: %+v", res)
	}
}

func TestContainsHomeWindowsStyle(t *testing.T) {
	home := `C:\Users\p`
	for folder, want := range map[string]bool{`C:\`: true, `c:\users`: true, `C:\Users\P\`: true, `C:\Users\p\Documents\rel`: false, `C:\Users\pedro`: false, `D:\`: false} {
		if got := containsHome(strings.ReplaceAll(folder, `\`, "/"), strings.ReplaceAll(home, `\`, "/")); got != want {
			t.Errorf("%s: %v", folder, got)
		}
	}
}

func TestClaudeNeverSendsClaudeOwnFiles(t *testing.T) {
	f := &fakeClaude{home: t.TempDir(), write: map[string]string{
		"relatorio.xlsx":                   "PK",
		"sub/.claude.json":                 `{"token":"x"}`,
		".claude.json":                     `{"token":"x"}`,
		"x/.claude/foo":                    "conversa",
		"Users/p/.Claude/projects/a.jsonl": "conversa",
	}}
	u := &uploads{}
	res, _ := runClaude(t, f, claudePayload(t.TempDir()), u.fn(nil))
	if res.Event != agentproto.EventFinished || len(u.zips) != 1 {
		t.Fatalf("%+v", res)
	}
	if got := zipNames(t, u.zips[0]); len(got) != 1 || got[0] != "relatorio.xlsx" {
		t.Fatalf("zip %v", got)
	}
	if len(res.Files) != 1 || len(res.KeptOnPC) != 0 {
		t.Fatalf("files %+v kept %+v", res.Files, res.KeptOnPC)
	}
}

func TestCmdLineQuotesEverything(t *testing.T) {
	line, err := cmdLine(`C:\Windows\System32\cmd.exe`, `C:\npm&x^(1)\claude.cmd`, []string{"--session-id", "0b7c2d1e-8f3a-4b5c-9d6e-7f8091a2b3c4", "Use a skill ziv-relatorio."})
	want := `"C:\Windows\System32\cmd.exe" /d /v:off /s /c ""C:\npm&x^(1)\claude.cmd" "--session-id" "0b7c2d1e-8f3a-4b5c-9d6e-7f8091a2b3c4" "Use a skill ziv-relatorio.""`
	if err != nil || line != want {
		t.Fatalf("got %s (%v)\nwant %s", line, err, want)
	}
	for _, bad := range []string{`C:\a"b\claude.cmd`, `C:\%x%\claude.cmd`, `C:\a!b\claude.cmd`, "C:\\a\nb\\claude.cmd"} {
		if _, err := cmdLine("cmd.exe", bad, nil); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := cmdLine("cmd.exe", `C:\claude.cmd`, []string{"a & b"}); err == nil {
		t.Error("bad arg accepted")
	}
}

func TestQuotedLineForExe(t *testing.T) {
	line, err := quotedLine(`C:\Users\Jo Silva\.local\bin\claude.exe`, []string{"--session-id", "0b7c2d1e-8f3a-4b5c-9d6e-7f8091a2b3c4", "Use a skill ziv-relatorio. O pedido está no arquivo .ziv/pedido-42.txt."})
	want := `"C:\Users\Jo Silva\.local\bin\claude.exe" "--session-id" "0b7c2d1e-8f3a-4b5c-9d6e-7f8091a2b3c4" "Use a skill ziv-relatorio. O pedido está no arquivo .ziv/pedido-42.txt."`
	if err != nil || line != want {
		t.Fatalf("got %s (%v)", line, err)
	}
	for _, args := range [][]string{{`a"b`}, {"a & b"}, {`pasta\`}, {"a\nb"}} {
		if _, err := quotedLine(`C:\claude.exe`, args); err == nil {
			t.Errorf("%q accepted", args)
		}
	}
}
