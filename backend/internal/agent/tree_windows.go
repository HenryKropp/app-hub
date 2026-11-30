//go:build windows

package agent

import (
	"log/slog"
	"os/exec"

	"golang.org/x/sys/windows"
)

func prepareTree(*exec.Cmd) {}

// tree is a Windows job object holding the app and every process it opens,
// so Parar closes them all. The job does not kill on close: if the Agente
// quits, the apps it opened stay open, as before.
type tree struct {
	job windows.Handle
	cmd *exec.Cmd
}

func attachTree(cmd *exec.Cmd) tree {
	t := tree{cmd: cmd}
	p, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err != nil {
		slogWarnJob(err)
		return t
	}
	job, err := jobFor(p)
	windows.CloseHandle(p)
	if err != nil {
		slogWarnJob(err)
		return t
	}
	t.job = job
	return t
}

func (t tree) kill() {
	if t.job != 0 {
		_ = windows.TerminateJobObject(t.job, 1)
	}
	_ = t.cmd.Process.Kill()
}

func (t tree) close() {
	if t.job != 0 {
		windows.CloseHandle(t.job)
	}
}

// jobFor puts process p in a new job object (that does not kill on close).
func jobFor(p windows.Handle) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	if err := windows.AssignProcessToJobObject(job, p); err != nil {
		windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func slogWarnJob(err error) { slog.Warn("job object", "err", err) }
