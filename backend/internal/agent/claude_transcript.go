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

// ParseTranscript reads a Claude Code session file and returns what the
// person asked (all real user texts, joined by a blank line) and Claude's
// final answer (text of the last assistant line that has any text).
func ParseTranscript(r io.Reader) (request string, final string, err error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	var reqs []string
	for sc.Scan() {
		var l transcriptLine
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		switch l.Type {
		case "user":
			if l.IsMeta || l.IsCompactSummary || l.IsSidechain || len(l.ToolUseResult) > 0 {
				continue
			}
			for _, t := range textParts(l.Message.Content) {
				if strings.TrimSpace(t) == "" || injected(t) {
					continue
				}
				reqs = append(reqs, t)
			}
		case "assistant":
			if l.IsSidechain {
				continue
			}
			if ts := textParts(l.Message.Content); len(ts) > 0 {
				if txt := strings.Join(ts, "\n\n"); strings.TrimSpace(txt) != "" {
					final = txt
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return "", "", err
	}
	return strings.Join(reqs, "\n\n"), final, nil
}
