package skillpack

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

const maxSlugLen = 60

// Slug turns a skill name into lowercase ASCII [a-z0-9-], at most 60
// characters. It returns "" when nothing is left; the caller picks a fallback.
func Slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range norm.NFD.String(name) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		r = unicode.ToLower(r)
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			dash = false
			b.WriteRune(r)
		} else {
			dash = true
		}
	}
	s := b.String()
	if len(s) > maxSlugLen {
		s = s[:maxSlugLen]
	}
	return strings.TrimRight(s, "-")
}

// ForClaudeCode returns the pack as the text files Claude Code reads from
// .claude/skills/ziv-<slug>/. Only the name: line of SKILL.md's leading
// frontmatter is rewritten to ziv-<slug>; without frontmatter one is added.
func ForClaudeCode(p Pack, slug string) map[string]string {
	out := make(map[string]string, len(p.Files))
	for _, f := range p.Files {
		out[f.Path] = f.Content
	}
	if c, ok := out[SkillFile]; ok {
		out[SkillFile] = renameSkill(c, "ziv-"+slug)
	}
	return out
}

func renameSkill(content, name string) string {
	nl := "\n"
	if strings.Contains(content, "\r\n") {
		nl = "\r\n"
	}
	lines := strings.SplitAfter(content, "\n")
	if strings.TrimRight(lines[0], "\r\n") == "---" {
		for i := 1; i < len(lines); i++ {
			t := strings.TrimRight(lines[i], "\r\n")
			if t == "---" {
				break
			}
			if strings.HasPrefix(t, "name:") {
				lines[i] = "name: " + name + lines[i][len(t):]
				return strings.Join(lines, "")
			}
		}
		// frontmatter without name: add one after the opening line
		lines[0] = lines[0] + "name: " + name + nl
		return strings.Join(lines, "")
	}
	return "---" + nl + "name: " + name + nl + "---" + nl + content
}
