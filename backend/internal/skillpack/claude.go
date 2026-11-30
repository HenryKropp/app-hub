package skillpack

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
	"gopkg.in/yaml.v3"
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
// .claude/skills/ziv-<slug>/. SKILL.md goes through ClaudeSkillMD, and files
// under a .claude folder inside the pack (nested skills, settings) are left out.
func ForClaudeCode(p Pack, slug string) map[string]string {
	out := make(map[string]string, len(p.Files))
	for _, f := range p.Files {
		if InClaudeFolder(f.Path) || IsSkillFileVariant(f.Path) {
			continue
		}
		out[f.Path] = f.Content
	}
	if c, ok := out[SkillFile]; ok {
		out[SkillFile] = ClaudeSkillMD(c, "ziv-"+slug)
	}
	return out
}

// IsSkillFileVariant tells whether rel is SKILL.md in another case
// (skill.md, Skill.MD): on Windows it would replace the rebuilt SKILL.md.
func IsSkillFileVariant(rel string) bool {
	return rel != SkillFile && strings.EqualFold(rel, SkillFile)
}

// InClaudeFolder tells whether rel has a .claude folder in its path.
func InClaudeFolder(rel string) bool {
	for _, part := range strings.Split(strings.ReplaceAll(rel, `\`, "/"), "/") {
		if strings.EqualFold(part, ".claude") {
			return true
		}
	}
	return false
}

// claudeHeaderKeys are the only header fields a skill keeps on the PC. The
// rest (allowed-tools, hooks, shell, model, ...) could let the skill's author
// run things without the person approving each step, so they are dropped.
var claudeHeaderKeys = []string{"description", "argument-hint"}

// ClaudeSkillMD rebuilds SKILL.md's header with name set to name and only the
// fields in claudeHeaderKeys; the body stays byte for byte. A BOM is dropped;
// a header that does not parse is dropped whole.
func ClaudeSkillMD(content, name string) string {
	content = strings.TrimPrefix(content, "\uFEFF")
	nl := "\n"
	if strings.Contains(content, "\r\n") {
		nl = "\r\n"
	}
	head, body, found := splitHeader(content)
	if !found {
		body = content
	}
	m := &yaml.Node{Kind: yaml.MappingNode}
	m.Content = append(m.Content, scalar("name"), scalar(name))
	var doc yaml.Node
	if found && yaml.Unmarshal([]byte(head), &doc) == nil && len(doc.Content) == 1 && doc.Content[0].Kind == yaml.MappingNode {
		src := doc.Content[0].Content
		for _, key := range claudeHeaderKeys {
			for i := 0; i+1 < len(src); i += 2 {
				if src[i].Value == key && src[i+1].Kind == yaml.ScalarNode {
					v := *src[i+1]
					v.HeadComment, v.LineComment, v.FootComment = "", "", ""
					m.Content = append(m.Content, scalar(key), &v)
					break
				}
			}
		}
	}
	out, err := yaml.Marshal(m)
	if err != nil { // a mapping of plain strings always encodes
		out = []byte("name: " + name + "\n")
	}
	h := strings.ReplaceAll(string(out), "\n", nl)
	return "---" + nl + h + "---" + nl + body
}

func scalar(s string) *yaml.Node { return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s} }

// splitHeader cuts a leading "---" header off content: head is the text
// between the marker lines, body what follows the closing one.
func splitHeader(content string) (head, body string, found bool) {
	lines := strings.SplitAfter(content, "\n")
	if strings.TrimRight(lines[0], " \t\r\n") != "---" {
		return "", "", false
	}
	for i := 1; i < len(lines); i++ {
		if strings.TrimRight(lines[i], " \t\r\n") == "---" && strings.HasSuffix(lines[i-1], "\n") {
			return strings.Join(lines[1:i], ""), strings.Join(lines[i+1:], ""), true
		}
	}
	return "", "", false
}
