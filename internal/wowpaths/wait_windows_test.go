//go:build windows

package wowpaths

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func fakeGame(t *testing.T) string {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "Wow.exe")
	if err := os.WriteFile(path, src, 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWaitExitWaitsForTheGame(t *testing.T) {
	cmd := exec.Command(fakeGame(t), "/c", "ping", "-n", "2", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := int32(cmd.Process.Pid)
	if err := WaitExit(pid); err != nil {
		t.Fatal(err)
	}
	if cmd.ProcessState != nil {
		t.Fatal("process state read before Wait")
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	if err := <-exited; err != nil {
		t.Fatal(err)
	}
	if err := WaitExit(pid); err != nil {
		t.Fatalf("a process already reaped: %v", err)
	}
}

func TestWaitExitIgnoresAProcessThatIsNotTheGame(t *testing.T) {
	cmd := exec.Command("ping", "-n", "30", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	if err := WaitExit(int32(cmd.Process.Pid)); err != nil {
		t.Fatal(err)
	}
}

func TestRunningGamePIDsReadsProcessList(t *testing.T) {
	if _, err := RunningGamePIDs(); err != nil {
		t.Fatal(err)
	}
}
