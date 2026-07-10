// subprocess.go ports lazydocker's pkg/gui/subprocess.go (MIT, © 2018 Jesse
// Duffield): suspend gocui to hand the real tty to an interactive child
// process (SSM session, $EDITOR, kubeconfig update), then resume on exit.
// Contract §4 "Subprocess suspend/resume": PauseBackgroundThreads MUST be
// paired with the gocui suspend so background refreshes don't fight the
// child process for the tty.
package ui

import (
	"io"
	"os"
	"os/exec"
)

// runSubprocess suspends the screen, runs cmd attached to stdin/stdout/stderr,
// and resumes on exit. Callers run this off the UI thread (e.g. inside
// WithWaitingStatus) so a slow or interactive command never blocks a gocui
// event handler.
func (gui *Gui) runSubprocess(cmd *exec.Cmd) error {
	gui.Mutexes.SubprocessMutex.Lock()
	defer gui.Mutexes.SubprocessMutex.Unlock()

	if err := gui.g.Suspend(); err != nil {
		return err
	}
	gui.PauseBackgroundThreads = true

	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	runErr := cmd.Run()
	cmd.Stdin = nil
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard

	gui.PauseBackgroundThreads = false
	if err := gui.g.Resume(); err != nil {
		return err
	}

	return runErr
}
