package skillpack

import (
	"strings"
	"testing"
)

func TestSlug(t *testing.T) {
	cases := map[string]string{
		"Relatório diário Power BI": "relatorio-diario-power-bi",
		"  --A__b  ":                "a-b",
		"日本":                        "",
		strings.Repeat("a", 100):    strings.Repeat("a", 60),
	}
	for in, want := range cases {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
	if got := Slug(strings.Repeat("a", 59) + " b"); got != strings.Repeat("a", 59) {
		t.Errorf("trailing dash after truncation: %q", got)
	}
}

func TestForClaudeCodeRenames(t *testing.T) {
	p := Pack{Files: []File{
		{Path: "SKILL.md", Content: "---\nname: Relatório diário\ndescription: x\n---\nCorpo"},
		{Path: "scripts/a.py", Content: "print(1)"},
	}}
	out := ForClaudeCode(p, "relatorio-diario")
	if want := "---\nname: ziv-relatorio-diario\ndescription: x\n---\nCorpo"; out["SKILL.md"] != want {
		t.Errorf("SKILL.md = %q", out["SKILL.md"])
	}
	if out["scripts/a.py"] != "print(1)" {
		t.Errorf("script changed")
	}
}

func TestForClaudeCodeNoFrontmatter(t *testing.T) {
	p := Pack{Files: []File{{Path: "SKILL.md", Content: "Corpo"}}}
	out := ForClaudeCode(p, "x")
	if out["SKILL.md"] != "---\nname: ziv-x\n---\nCorpo" {
		t.Errorf("got %q", out["SKILL.md"])
	}
}

func TestForClaudeCodeCRLF(t *testing.T) {
	p := Pack{Files: []File{{Path: "SKILL.md", Content: "---\r\nname: A\r\ndescription: x\r\n---\r\nCorpo"}}}
	out := ForClaudeCode(p, "a")["SKILL.md"]
	if !strings.Contains(out, "name: ziv-a\r\n") || !strings.Contains(out, "description: x") {
		t.Errorf("got %q", out)
	}
}
