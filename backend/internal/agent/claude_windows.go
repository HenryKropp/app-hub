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
	"unsafe"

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
// it exits. args are fixed words, a UUID and the skill name only
// (checkCmdArgs makes sure), never text the person typed.
func (ExecClaude) Launch(ctx context.Context, path, dir string, args []string) (int, error) {
	var app, line string
	var err error
	switch strings.ToLower(filepath.Ext(path)) {
	case ".exe":
		app = path
		line, err = quotedLine(path, args)
	case ".cmd", ".bat":
		// A .cmd (npm install) only runs through cmd.exe; cmdLine quotes
		// every part and refuses cmd's special characters.
		comspec := "cmd.exe"
		if root := os.Getenv("SystemRoot"); root != "" {
			comspec = filepath.Join(root, "System32", "cmd.exe")
			app = comspec
		}
		line, err = cmdLine(comspec, path, args)
	default:
		return 0, fmt.Errorf("não sei abrir %q", path)
	}
	if err != nil {
		return 0, err
	}
	return runInNewConsole(ctx, app, line, dir)
}

// claudeStartup is how Claude Code starts: a new, visible console, and no
// std handles of ours. os/exec always hands the child its own handles (NUL
// when none are set), which leaves Claude Code without a keyboard or screen:
// it then runs as if nobody were there and refuses every permission.
func claudeStartup() (*windows.StartupInfo, uint32) {
	si := &windows.StartupInfo{Flags: windows.STARTF_USESHOWWINDOW, ShowWindow: windows.SW_SHOWNORMAL}
	si.Cb = uint32(unsafe.Sizeof(*si))
	return si, windows.CREATE_NEW_CONSOLE | windows.CREATE_UNICODE_ENVIRONMENT | windows.CREATE_SUSPENDED
}

// runInNewConsole starts app with the command line in dir, puts it in a job
// object (so a cancelled ctx closes it and everything it opened, as runTree
// does) and waits for that process itself, not for the window: with
// Windows Terminal as the console host the window belongs to another process.
func runInNewConsole(ctx context.Context, app, line, dir string) (int, error) {
	var appPtr *uint16
	if app != "" {
		p, err := windows.UTF16PtrFromString(app)
		if err != nil {
			return 0, err
		}
		appPtr = p
	}
	linePtr, err := windows.UTF16PtrFromString(line)
	if err != nil {
		return 0, err
	}
	dirPtr, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	si, flags := claudeStartup()
	var pi windows.ProcessInformation
	// inheritHandles false: Claude Code gets none of the Agente's handles.
	if err := windows.CreateProcess(appPtr, linePtr, nil, nil, false, flags, nil, dirPtr, si, &pi); err != nil {
		return 0, err
	}
	defer windows.CloseHandle(pi.Process)
	defer windows.CloseHandle(pi.Thread)

	// Started suspended, so it joins the job before it can open anything.
	job, err := jobFor(pi.Process)
	if err != nil {
		slogWarnJob(err)
	} else {
		defer windows.CloseHandle(job)
	}
	if _, err := windows.ResumeThread(pi.Thread); err != nil {
		_ = windows.TerminateProcess(pi.Process, 1)
		return 0, err
	}

	exited := make(chan struct{})
	defer close(exited)
	go func() {
		select {
		case <-ctx.Done():
			if job != 0 {
				_ = windows.TerminateJobObject(job, 1)
			}
			_ = windows.TerminateProcess(pi.Process, 1)
		case <-exited:
		}
	}()
	if _, err := windows.WaitForSingleObject(pi.Process, windows.INFINITE); err != nil {
		return 0, err
	}
	var code uint32
	if err := windows.GetExitCodeProcess(pi.Process, &code); err != nil {
		return 0, err
	}
	return int(code), nil
}
