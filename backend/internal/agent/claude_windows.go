//go:build windows

package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

// ExecClaude opens the Windows Claude Code (never the one inside WSL) in a
// new console window.
type ExecClaude struct{}

// Find looks for claude on PATH, then where the native installer puts it
// (often missing from the Agente's PATH).
func (ExecClaude) Find() (string, error) {
	if p, err := exec.LookPath("claude"); err == nil {
		return p, nil
	}
	if home := os.Getenv("USERPROFILE"); home != "" {
		p := filepath.Join(home, ".local", "bin", "claude.exe")
		if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", errors.New("claude code not found")
}

// Launch runs Claude Code in dir, in a console of its own, and waits until
// that console closes. args are fixed words, a UUID and the skill name only
// (checkCmdArgs makes sure), never text the person typed.
func (ExecClaude) Launch(ctx context.Context, path, dir string, args []string) (int, error) {
	if err := checkCmdArgs(args); err != nil {
		return 0, err
	}
	var cmd *exec.Cmd
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe":
		cmd = exec.Command(path, args...)
	case ".cmd", ".bat":
		// A .cmd (npm install) only runs through cmd.exe. /s with the whole
		// line in one pair of quotes keeps each quoted part as it is.
		if strings.ContainsAny(path, "\"%!\r\n") {
			return 0, fmt.Errorf("caminho do claude não permitido: %q", path)
		}
		comspec := filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe")
		if os.Getenv("SystemRoot") == "" {
			comspec = "cmd.exe"
		}
		parts := []string{syscall.EscapeArg(path)}
		for _, a := range args {
			parts = append(parts, syscall.EscapeArg(a))
		}
		cmd = exec.Command(comspec)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CmdLine: syscall.EscapeArg(comspec) + ` /d /v:off /s /c "` + strings.Join(parts, " ") + `"`,
		}
	default:
		return 0, fmt.Errorf("não sei abrir %q", path)
	}
	cmd.Dir = dir
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= windows.CREATE_NEW_CONSOLE
	err := runTree(ctx, cmd)
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode(), nil
	}
	return 0, err
}
