//go:build !windows

package agent

import (
	"context"
	"errors"
)

// ExecClaude opens Claude Code only on Windows; elsewhere it reports that
// Claude Code is not available.
type ExecClaude struct{}

var errClaudeWindowsOnly = errors.New("claude code runs only on Windows")

func (ExecClaude) Find() (string, error) { return "", errClaudeWindowsOnly }

func (ExecClaude) Launch(context.Context, string, string, []string) (int, error) {
	return 0, errClaudeWindowsOnly
}
