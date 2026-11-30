package agent

// Shape confirmed 2026-11-30 against real Claude Code session files on Windows
// (see task-4-format-notes.md). The fixture is synthetic.

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestParseTranscript(t *testing.T) {
	f, err := os.Open("testdata/claude_session.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	req, final, err := ParseTranscript(f)
	if err != nil {
		t.Fatal(err)
	}
	if want := "Resuma o relatório de vendas\n\nUse a planilha de outubro"; req != want {
		t.Errorf("request = %q, want %q", req, want)
	}
	if want := "Resumo final: vendas subiram 10%."; final != want {
		t.Errorf("final = %q, want %q", final, want)
	}
}

func TestTranscriptBadLines(t *testing.T) {
	in := `{"type":"user","message":{"role":"user","content":"um"}}
{lixo não json
{"type":"desconhecido","x":1}

{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"ok"}]}}
{"type":"user","message":{"role":"user","content":"dois"}}
`
	req, final, err := ParseTranscript(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if req != "um\n\ndois" || final != "ok" {
		t.Errorf("req=%q final=%q", req, final)
	}
}

func TestTranscriptMissing(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	_, err := FindTranscript(t.TempDir(), "0123abcd-4567")
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want ErrNotExist", err)
	}
	if _, err := FindTranscript(t.TempDir(), "../*"); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("id inválido deveria dar erro de validação, got %v", err)
	}
}

func TestFindTranscriptNewestAndConfigDir(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home := t.TempDir()
	id := "0123abcd-4567"
	old := filepath.Join(home, ".claude", "projects", "a", id+".jsonl")
	newer := filepath.Join(home, ".claude", "projects", "b", id+".jsonl")
	for _, p := range []string{old, newer} {
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte("{}"), 0o644)
	}
	past := time.Now().Add(-time.Hour)
	os.Chtimes(old, past, past)
	got, err := FindTranscript(home, id)
	if err != nil || got != newer {
		t.Fatalf("got %q, %v; want %q", got, err, newer)
	}

	cfg := t.TempDir()
	p := filepath.Join(cfg, "projects", "c", id+".jsonl")
	os.MkdirAll(filepath.Dir(p), 0o755)
	os.WriteFile(p, []byte("{}"), 0o644)
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	got, err = FindTranscript(home, id)
	if err != nil || got != p {
		t.Fatalf("got %q, %v; want %q", got, err, p)
	}
}

// I5: one line over the reader's limit (a pasted image) is skipped; the
// conversation around it is still read.
func TestTranscriptHugeLineSkipped(t *testing.T) {
	huge := `{"type":"user","message":{"role":"user","content":[{"type":"image","source":{"data":"` + strings.Repeat("A", 17<<20) + `"}}]}}`
	in := `{"type":"user","message":{"role":"user","content":"um"}}` + "\n" + huge + "\n" +
		`{"type":"user","message":{"role":"user","content":"dois"}}` + "\n" +
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"resposta final"}]}}` + "\n"
	req, final, err := ParseTranscript(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if req != "um\n\ndois" || final != "resposta final" {
		t.Errorf("req=%q final=%q", req, final)
	}
}

// A last line with no newline at the end is still read.
func TestTranscriptLastLineNoNewline(t *testing.T) {
	in := `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"fim"}]}}`
	if _, final, err := ParseTranscript(strings.NewReader(in)); err != nil || final != "fim" {
		t.Fatalf("final=%q err=%v", final, err)
	}
}
