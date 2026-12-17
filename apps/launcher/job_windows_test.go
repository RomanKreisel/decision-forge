//go:build windows

package main

import (
	"os/exec"
	"testing"
	"time"
)

// TestLauncherJobKillsAssignedChildOnClose exercises the crash backstop on a
// real Windows Job Object: a child assigned to the job must be terminated when
// the last job handle closes. This test is Windows-only (the CI runners are
// Linux), so it documents the local verification instead of gating CI.
func TestLauncherJobKillsAssignedChildOnClose(t *testing.T) {
	if err := initLauncherJob(); err != nil {
		t.Fatalf("initLauncherJob: %v", err)
	}
	t.Cleanup(closeLauncherJob)

	cmd := exec.Command("cmd", "/c", "ping", "-n", "60", "127.0.0.1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}

	waited := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waited)
	}()

	if err := assignToLauncherJob(cmd.Process); err != nil {
		_ = cmd.Process.Kill()
		<-waited
		t.Fatalf("assignToLauncherJob: %v", err)
	}

	// Closing the handle is what Windows treats as "the launcher is gone".
	closeLauncherJob()

	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("assigned child survived the job handle close")
	}
}

func TestCloseLauncherJobWithoutJobIsSafe(t *testing.T) {
	closeLauncherJob()
	closeLauncherJob()
}
