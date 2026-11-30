// Package skillpack checks and packs a Claude skill folder (a SKILL.md with
// a name at the top, plus text files) for the Ziv (ADR 052). It trusts
// nothing in the folder: paths, encoding and counts are checked, credential
// files are dropped, and secrets written in the text are counted.
package skillpack

import (
	"bytes"
	"encoding/json"
	"errors"
	"path"
	"sort"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/HenryKropp/app-hub/backend/internal/bundle"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
	"github.com/HenryKropp/app-hub/backend/internal/scanner"
)

// SkillFile is the instructions file every skill has at its root.
const SkillFile = "SKILL.md"

const maxNameLen = 80

type File struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type Pack struct {
	Name        string
	Description string
	Files       []File // sorted by path, SKILL.md first
	HasScript   bool
	Size        int64
	SecretCount int
}

var scriptExt = map[string]bool{".py": true, ".js": true, ".mjs": true, ".ts": true, ".ps1": true, ".psm1": true,
	".sh": true, ".bash": true, ".bat": true, ".cmd": true, ".rb": true, ".go": true, ".r": true, ".vbs": true}

// IsScript reports a file the Claude could run on the person's computer.
func IsScript(p string) bool { return scriptExt[strings.ToLower(path.Ext(p))] }

// Build checks the files of one skill folder and returns its pack. Every
// error is a Portuguese sentence for the person.
func Build(files map[string][]byte) (Pack, error) {
	clean := map[string][]byte{}
	for name, body := range files {
		name = strings.ReplaceAll(name, `\`, "/")
		for strings.HasPrefix(name, "./") {
			name = name[2:]
		}
		if !manifest.SafeRelative(name) {
			return Pack{}, errors.New("A skill tem um caminho inseguro: " + name + ".")
		}
		if bundle.IsSecretFile(path.Base(name)) {
			continue
		}
		clean[name] = body
	}
	clean = stripTopFolder(clean)
	if len(clean) > bundle.SiteLimits.MaxFiles {
		return Pack{}, errors.New("A skill pode ter no máximo 100 arquivos.")
	}
	// Windows ignores case: one of two such files would replace the other.
	names := make([]string, 0, len(clean))
	for name := range clean {
		names = append(names, name)
	}
	sort.Strings(names)
	seen := map[string]string{}
	for _, name := range names {
		key := strings.ToLower(name)
		if first, ok := seen[key]; ok {
			return Pack{}, errors.New("A skill tem dois arquivos com o mesmo nome, só mudando maiúscula e minúscula: " + first + " e " + name + ". Deixe só um e mande de novo.")
		}
		seen[key] = name
	}
	md, ok := clean[SkillFile]
	if !ok {
		return Pack{}, errors.New("A skill precisa de um arquivo SKILL.md na pasta principal.")
	}
	p := Pack{}
	total := 0
	for name, body := range clean {
		if !utf8.Valid(body) || bytes.IndexByte(body, 0) >= 0 {
			return Pack{}, errors.New("Só entram arquivos de texto na skill. Tire " + name + " e mande de novo.")
		}
		total += len(body)
		if total > bundle.SiteLimits.MaxTotal {
			return Pack{}, errors.New("Os arquivos da skill podem somar no máximo 10 MB.")
		}
		p.Files = append(p.Files, File{Path: name, Content: string(body)})
		p.SecretCount += len(scanner.FindSecrets(name, string(body)))
	}
	name, desc, err := frontmatter(string(md))
	if err != nil {
		return Pack{}, err
	}
	p.Name, p.Description = name, desc
	fill(&p)
	return p, nil
}

// stripTopFolder removes one folder every file shares (a zip made by
// "Enviar para → Pasta compactada" has everything under the folder name).
func stripTopFolder(files map[string][]byte) map[string][]byte {
	top := ""
	for name := range files {
		first, _, found := strings.Cut(name, "/")
		if !found || (top != "" && first != top) {
			return files
		}
		top = first
	}
	if top == "" {
		return files
	}
	out := make(map[string][]byte, len(files))
	for name, body := range files {
		out[strings.TrimPrefix(name, top+"/")] = body
	}
	return out
}

func frontmatter(md string) (string, string, error) {
	missing := errors.New("O SKILL.md precisa começar com o nome da skill, assim:\n---\nname: Nome da skill\ndescription: O que ela faz\n---")
	md = strings.TrimPrefix(strings.ReplaceAll(md, "\r\n", "\n"), "\uFEFF")
	if !strings.HasPrefix(md, "---\n") {
		return "", "", missing
	}
	head, _, found := strings.Cut(md[4:], "\n---")
	if !found {
		return "", "", missing
	}
	var top struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(head), &top); err != nil {
		return "", "", missing
	}
	name := strings.TrimSpace(top.Name)
	if name == "" {
		return "", "", missing
	}
	if utf8.RuneCountInString(name) > maxNameLen {
		return "", "", errors.New("O nome da skill (name:) pode ter no máximo 80 letras.")
	}
	return name, strings.TrimSpace(top.Description), nil
}

// fill sorts the files and recomputes what is derived from them.
func fill(p *Pack) {
	sort.Slice(p.Files, func(i, j int) bool {
		a, b := p.Files[i].Path, p.Files[j].Path
		if (a == SkillFile) != (b == SkillFile) {
			return a == SkillFile
		}
		return a < b
	})
	p.HasScript, p.Size = false, 0
	for _, f := range p.Files {
		p.HasScript = p.HasScript || IsScript(f.Path)
		p.Size += int64(len(f.Content))
	}
}

type stored struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Files       []File `json:"files"`
}

// Encode is what code_blobs keeps for one version.
func Encode(p Pack) []byte {
	b, _ := json.Marshal(stored{Name: p.Name, Description: p.Description, Files: p.Files})
	return b
}

func Decode(b []byte) (Pack, error) {
	var s stored
	if err := json.Unmarshal(b, &s); err != nil {
		return Pack{}, err
	}
	p := Pack{Name: s.Name, Description: s.Description, Files: s.Files}
	fill(&p)
	return p, nil
}

// SkillMD returns the instructions text of the pack.
func (p Pack) SkillMD() string {
	for _, f := range p.Files {
		if f.Path == SkillFile {
			return f.Content
		}
	}
	return ""
}

// File returns one file by path.
func (p Pack) File(name string) (File, bool) {
	for _, f := range p.Files {
		if f.Path == name {
			return f, true
		}
	}
	return File{}, false
}
