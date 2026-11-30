package agent

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/HenryKropp/app-hub/backend/internal/agentproto"
	"github.com/HenryKropp/app-hub/backend/internal/manifest"
)

// ClaudeLauncher finds Claude Code and runs it in a new visible console,
// waiting until that console closes.
type ClaudeLauncher interface {
	Find() (path string, err error)
	Launch(ctx context.Context, path, dir string, args []string) (exitCode int, err error)
}

var claudeSlugRe = regexp.MustCompile(`^[a-z0-9-]{1,60}$`)

const claudeNotInstalled = "Instale o Claude Code neste computador e entre com sua conta. Depois tente de novo."

// checkClaudePayload refuses a job that could write outside the folder or
// that this Agente cannot run. It returns "" when the job is fine.
func checkClaudePayload(p agentproto.ClaudePayload) string {
	if p.SkillRunID <= 0 || !claudeSlugRe.MatchString(p.Slug) || p.Folder == "" || !filepath.IsAbs(p.Folder) {
		return "Pedido inválido."
	}
	if p.Mode != "window" {
		return "Este Agente só abre o Claude Code com janela."
	}
	for rel := range p.Files {
		if !manifest.SafeRelative(rel) {
			return "A skill tem um arquivo com caminho não permitido."
		}
	}
	return ""
}

// cmdMeta are the characters cmd.exe treats specially. The arguments given to
// Claude Code are fixed words, a UUID and the slug, so none should appear;
// this check makes sure that stays true.
const cmdMeta = "\"&|<>^%!()\r\n"

func checkCmdArgs(args []string) error {
	for _, a := range args {
		if strings.ContainsAny(a, cmdMeta) {
			return fmt.Errorf("argumento com caractere não permitido: %q", a)
		}
	}
	return nil
}

// quotedLine writes path and args as a Windows command line with every part
// in quotes. It refuses cmd's special characters (and a trailing backslash,
// which would escape the closing quote), so the line splits only where meant.
func quotedLine(path string, args []string) (string, error) {
	if strings.ContainsAny(path, "\"%!\r\n") || strings.HasSuffix(path, `\`) {
		return "", fmt.Errorf("caminho do claude não permitido: %q", path)
	}
	if err := checkCmdArgs(args); err != nil {
		return "", err
	}
	parts := []string{`"` + path + `"`}
	for _, a := range args {
		if strings.HasSuffix(a, `\`) {
			return "", fmt.Errorf("argumento não permitido: %q", a)
		}
		parts = append(parts, `"`+a+`"`)
	}
	return strings.Join(parts, " "), nil
}

// cmdLine builds the command line that runs a .cmd/.bat Claude Code through
// cmd.exe: /s with the whole line in one pair of quotes, and every part
// quoted, so & ^ ( ) in the path stay plain characters.
func cmdLine(comspec, path string, args []string) (string, error) {
	inner, err := quotedLine(path, args)
	if err != nil {
		return "", err
	}
	return `"` + comspec + `" /d /v:off /s /c "` + inner + `"`, nil
}

// containsHome tells whether folder is the user's home folder or one above
// it (C:\, C:\Users): Claude Code keeps the person's login, settings and
// conversations there, and none of that may leave the PC.
func containsHome(folder, home string) bool {
	if home == "" {
		return false
	}
	key := func(p string) string {
		return strings.TrimRight(strings.ToLower(strings.ReplaceAll(filepath.Clean(p), `\`, "/")), "/")
	}
	f, h := key(folder), key(home)
	return f == h || strings.HasPrefix(h, f+"/")
}

// claudeOwnFile tells whether rel is one of Claude Code's own files (its
// settings, login or conversations), at any depth. Those are never sent.
func claudeOwnFile(rel string) bool {
	for _, part := range strings.Split(strings.ToLower(rel), "/") {
		if part == ".claude" || part == ".claude.json" {
			return true
		}
	}
	return false
}

func withoutClaudeOwn(files []agentproto.FileEntry) []agentproto.FileEntry {
	out := files[:0]
	for _, f := range files {
		if !claudeOwnFile(f.Path) {
			out = append(out, f)
		}
	}
	return out
}

// newSessionID returns a random UUID v4.
func newSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand never fails on supported systems
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// claudePrompt is the only text given to Claude Code on its command line: the
// skill name and fixed words. What the person typed stays in a file.
func claudePrompt(slug string, runID int64, extra bool) string {
	s := "Use a skill ziv-" + slug + "."
	if extra {
		s += " O pedido está no arquivo .ziv/pedido-" + strconv.FormatInt(runID, 10) + ".txt."
	}
	return s
}

// RunClaude writes the skill into the folder, opens Claude Code there and
// waits for its window to close. Then it sends the new or changed files
// (through upload, up to the skill run ceiling) and reads the conversation.
// Closing the window is the normal end: after it opened, the run finishes.
func (r *Runner) RunClaude(ctx context.Context, p agentproto.ClaudePayload, home string, report func(agentproto.Result), upload func(io.Reader) error) agentproto.Result {
	if msg := checkClaudePayload(p); msg != "" {
		return failed(msg)
	}
	if containsHome(p.Folder, home) {
		return failed("Escolha uma pasta de trabalho, não a pasta do usuário inteira. Por exemplo, uma pasta dentro de Documentos.")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Skill runs and app runs count their ids apart: a negative key keeps them
	// from meeting in the open list (and a stop job for an app never reaches it).
	o := &openRun{id: -p.SkillRunID, name: p.Slug, folder: p.Folder, cancel: cancel, done: make(chan struct{})}
	if res := r.claim(o); res.Event != "" {
		return res
	}
	defer r.release(o)

	if r.Claude == nil {
		return failed(claudeNotInstalled)
	}
	exe, err := r.Claude.Find()
	if err != nil {
		slog.Warn("claude code not found", "err", err)
		return failed(claudeNotInstalled)
	}
	if err := checkWritable(p.Folder); err != nil {
		return failed("Não consegui usar a pasta " + p.Folder + ": ela não existe ou não aceita gravação.")
	}
	skips := []string{".claude", ".ziv"}
	before, err := TakeSnapshot(p.Folder, skips...)
	if err != nil {
		return failed("Não consegui ler a pasta " + p.Folder + ".")
	}
	if err := writeSkill(p); err != nil {
		slog.Error("write skill", "run", p.SkillRunID, "err", err)
		return failed("Não consegui gravar a skill na pasta " + p.Folder + ".")
	}

	sessionID := newSessionID()
	args := []string{"--session-id", sessionID, claudePrompt(p.Slug, p.SkillRunID, p.Extra != "")}
	report(agentproto.Result{Event: agentproto.EventStarted})
	if _, err := r.Claude.Launch(ctx, exe, p.Folder, args); err != nil {
		slog.Error("launch claude code", "run", p.SkillRunID, "err", err)
		return failed("Não consegui abrir o Claude Code.")
	}

	res := agentproto.Result{Event: agentproto.EventFinished}
	if after, err := TakeSnapshot(p.Folder, skips...); err != nil {
		// The work is done; the files just cannot be listed.
		slog.Error("snapshot after claude", "run", p.SkillRunID, "err", err)
	} else {
		res.Files, res.KeptOnPC = sendSkillFiles(p.Folder, withoutClaudeOwn(Diff(before, after)), upload)
	}
	res.Request, res.FinalText, res.TextUnreadable = readConversation(home, sessionID)
	return res
}

// writeSkill replaces <folder>/.claude/skills/ziv-<slug>/ with the job's
// files (other skills are never touched) and writes the extra text, byte for
// byte, to .ziv/pedido-<id>.txt.
func writeSkill(p agentproto.ClaudePayload) error {
	dir := filepath.Join(p.Folder, ".claude", "skills", "ziv-"+p.Slug)
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for rel, content := range p.Files {
		if !manifest.SafeRelative(rel) {
			return fmt.Errorf("unsafe path %q", rel)
		}
		dst := filepath.Join(dir, filepath.FromSlash(strings.ReplaceAll(rel, `\`, "/")))
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, []byte(content), 0o644); err != nil {
			return err
		}
	}
	if p.Extra == "" {
		return nil
	}
	zdir := filepath.Join(p.Folder, ".ziv")
	if err := os.MkdirAll(zdir, 0o755); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(zdir, "pedido-"+strconv.FormatInt(p.SkillRunID, 10)+".txt"), []byte(p.Extra), 0o600)
}

// sendSkillFiles zips the files, in path order, up to MaxSkillRunBytes and
// MaxSkillRunFiles, and uploads the zip. Files that don't fit, can't be read,
// or whose upload failed are returned as kept on the PC.
func sendSkillFiles(folder string, files []agentproto.FileEntry, upload func(io.Reader) error) (sent, kept []agentproto.FileEntry) {
	if len(files) == 0 {
		return nil, nil
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var total int64
	for _, f := range files {
		if total+f.Size > agentproto.MaxSkillRunBytes || len(sent) >= agentproto.MaxSkillRunFiles {
			kept = append(kept, f)
			continue
		}
		if err := addToZip(zw, folder, f); err != nil {
			if errors.Is(err, errZipBroken) {
				slog.Error("zip skill files", "err", err)
				return nil, files
			}
			slog.Warn("skill file unreadable", "path", f.Path, "err", err)
			kept = append(kept, f)
			continue
		}
		total += f.Size
		sent = append(sent, f)
	}
	if err := zw.Close(); err != nil {
		slog.Error("zip skill files", "err", err)
		return nil, files
	}
	if len(sent) == 0 {
		return nil, kept
	}
	if err := upload(&buf); err != nil {
		slog.Error("upload skill files", "err", err)
		return nil, append(sent, kept...)
	}
	return sent, kept
}

var errZipBroken = errors.New("zip writer failed")

func addToZip(zw *zip.Writer, folder string, f agentproto.FileEntry) error {
	src, err := os.Open(filepath.Join(folder, filepath.FromSlash(f.Path)))
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := zw.Create(f.Path)
	if err != nil {
		return fmt.Errorf("%w: %v", errZipBroken, err)
	}
	// Never more than the size the snapshot saw, so the ceiling holds even
	// if the file is still growing.
	if _, err := io.Copy(dst, io.LimitReader(src, f.Size)); err != nil {
		return fmt.Errorf("%w: %v", errZipBroken, err)
	}
	return nil
}

// readConversation reads Claude Code's session file. Any problem, or a
// conversation without an answer, only marks the text as unreadable.
func readConversation(home, sessionID string) (request, final string, unreadable bool) {
	path, err := FindTranscript(home, sessionID)
	if err != nil {
		slog.Warn("claude conversation not found", "err", err)
		return "", "", true
	}
	f, err := os.Open(path)
	if err != nil {
		slog.Warn("claude conversation unreadable", "err", err)
		return "", "", true
	}
	defer f.Close()
	request, final, err = ParseTranscript(f)
	if err != nil {
		slog.Warn("claude conversation unreadable", "err", err)
		return "", "", true
	}
	return request, final, final == ""
}
