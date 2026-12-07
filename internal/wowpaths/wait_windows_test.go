//go:build windows

package wowpaths

import (
	"os/exec"
	"testing"
)

// WaitExit returns when a real process ends, and at once for one already gone.
func TestWaitExit(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := int32(cmd.Process.Pid)
	if err := WaitExit(pid); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := WaitExit(pid); err != nil {
		t.Fatalf("a process already reaped: %v", err)
	}
}

// RunningGamePIDs reads the real process list; this machine may or may not be
// running the game, so only the call is checked.
func TestRunningGamePIDsReadsProcessList(t *testing.T) {
	if _, err := RunningGamePIDs(); err != nil {
		t.Fatal(err)
	}
}
