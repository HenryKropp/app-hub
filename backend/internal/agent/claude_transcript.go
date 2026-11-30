package agent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var sessionIDRe = regexp.MustCompile(`^[0-9a-fA-F-]+$`)

// FindTranscript locates Claude Code's session file for sessionID under
// <home>/.claude/projects/*/<sessionID>.jsonl (or CLAUDE_CONFIG_DIR when set).
// With several matches it returns the most recently modified one.
func FindTranscript(home, sessionID string) (string, error) {
	if !sessionIDRe.MatchString(sessionID) {
		return "", fmt.Errorf("session id inválido: %q", sessionID)
	}
	base := filepath.Join(home, ".claude")
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		base = d
	}
	matches, err := filepath.Glob(filepath.Join(base, "projects", "*", sessionID+".jsonl"))
	if err != nil {
		return "", err
	}
	best, bestTime := "", int64(-1)
	for _, m := range matches {
		fi, err := os.Stat(m)
		if err != nil {
			continue
		}
		if t := fi.ModTime().UnixNano(); t > bestTime {
			best, bestTime = m, t
		}
	}
	if best == "" {
		return "", fmt.Errorf("conversa %s não encontrada: %w", sessionID, os.ErrNotExist)
	}
	return best, nil
}

type transcriptLine struct {
	Type             string          `json:"type"`
	IsMeta           bool            `json:"isMeta"`
	IsCompactSummary bool            `json:"isCompactSummary"`
	IsSidechain      bool            `json:"isSidechain"`
	ToolUseResult    json.RawMessage `json:"toolUseResult"`
	Message          struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

var injectedPrefixes = []string{"<system-reminder>", "<task-notification>", "<local-command-", "<command-"}

func injected(s string) bool {
	t := strings.TrimLeft(s, " \t\r\n")
	for _, p := range injectedPrefixes {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

// textParts returns the text of a content value: a plain string, or the
// "text" parts of an array (tool_result, thinking, tool_use are ignored).
func textParts(raw json.RawMessage) []string {
	if len(raw) == 0 {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []string{s}
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &parts) != nil {
		return nil
	}
	var out []string
	for _, p := range parts {
		if p.Type == "text" {
			out = append(out, p.Text)
		}
	}
	return out
}

// maxTranscriptLine is the longest session line read; a longer one (a
// pasted image) is skipped, not the whole conversation.
const maxTranscriptLine = 16 << 20

// readLine returns the next line (with its newline, if any) in buf. A line
// longer than max is read to its end and returned as skip=true. err is nil,
// io.EOF after the last line, or a read error.
func readLine(br *bufio.Reader, buf []byte, max int) (line []byte, skip bool, err error) {
	buf = buf[:0]
	for {
		part, err := br.ReadSlice('\n')
		if !skip {
			if len(buf)+len(part) > max {
				skip, buf = true, buf[:0]
			} else {
				buf = append(buf, part...)
			}
		}
		if err != bufio.ErrBufferFull {
			return buf, skip, err
		}
	}
}

// ParseTranscript reads a Claude Code session file and returns what the
// person asked (all real user texts, joined by a blank line) and Claude's
// final answer (text of the last assistant line that has any text).
func ParseTranscript(r io.Reader) (request string, final string, err error) {
	br := bufio.NewReaderSize(r, 64*1024)
	var reqs []string
	var buf []byte
	for {
		line, skip, rerr := readLine(br, buf, maxTranscriptLine)
		if rerr != nil && rerr != io.EOF {
			return "", "", rerr
		}
		buf = line
		if !skip {
			reqs, final = parseLine(line, reqs, final)
		}
		if rerr == io.EOF {
			break
		}
	}
	return strings.Join(reqs, "\n\n"), final, nil
}

func parseLine(raw []byte, reqs []string, final string) ([]string, string) {
	var l transcriptLine
	if json.Unmarshal(raw, &l) != nil {
		return reqs, final
	}
	switch l.Type {
	case "user":
		if l.IsMeta || l.IsCompactSummary || l.IsSidechain || len(l.ToolUseResult) > 0 {
			return reqs, final
		}
		for _, t := range textParts(l.Message.Content) {
			if strings.TrimSpace(t) == "" || injected(t) {
				continue
			}
			reqs = append(reqs, t)
		}
	case "assistant":
		if l.IsSidechain {
			return reqs, final
		}
		if ts := textParts(l.Message.Content); len(ts) > 0 {
			if txt := strings.Join(ts, "\n\n"); strings.TrimSpace(txt) != "" {
				final = txt
			}
		}
	}
	return reqs, final
}
