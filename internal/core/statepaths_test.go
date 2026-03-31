package core

import (
	"path/filepath"
	"testing"
)

func TestStatePathsEnvOverride(t *testing.T) {
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "/tmp/bridge")

	paths := ResolveBridgePaths()
	if paths.StateDir != "/tmp/bridge" {
		t.Fatalf("StateDir = %q, want %q", paths.StateDir, "/tmp/bridge")
	}
}

func TestStatePathsDefaultUsesHomeDir(t *testing.T) {
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "")
	t.Setenv("HOME", "/tmp/test-home")

	stateDir := ResolveStateDir()
	want := filepath.Join("/tmp/test-home", ".telegram-universal-bridge")
	if stateDir != want {
		t.Fatalf("ResolveStateDir() = %q, want %q", stateDir, want)
	}
}

func TestStatePathsSubPaths(t *testing.T) {
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "/tmp/bridge")

	paths := ResolveBridgePaths()
	stateDir := "/tmp/bridge"
	inboxDir := filepath.Join(stateDir, "inbox")
	logsDir := filepath.Join(stateDir, "logs")

	if paths.StateDir != stateDir {
		t.Fatalf("StateDir = %q, want %q", paths.StateDir, stateDir)
	}
	if paths.EnvFile != filepath.Join(stateDir, ".env") {
		t.Fatalf("EnvFile = %q, want %q", paths.EnvFile, filepath.Join(stateDir, ".env"))
	}
	if paths.AccessFile != filepath.Join(stateDir, "access.json") {
		t.Fatalf("AccessFile = %q, want %q", paths.AccessFile, filepath.Join(stateDir, "access.json"))
	}
	if paths.ApprovedDir != filepath.Join(stateDir, "approved") {
		t.Fatalf("ApprovedDir = %q, want %q", paths.ApprovedDir, filepath.Join(stateDir, "approved"))
	}
	if paths.DownloadsDir != filepath.Join(stateDir, "downloads") {
		t.Fatalf("DownloadsDir = %q, want %q", paths.DownloadsDir, filepath.Join(stateDir, "downloads"))
	}
	if paths.InboxDir != inboxDir {
		t.Fatalf("InboxDir = %q, want %q", paths.InboxDir, inboxDir)
	}
	if paths.PendingDir != filepath.Join(inboxDir, "pending") {
		t.Fatalf("PendingDir = %q, want %q", paths.PendingDir, filepath.Join(inboxDir, "pending"))
	}
	if paths.ClaimedDir != filepath.Join(inboxDir, "claimed") {
		t.Fatalf("ClaimedDir = %q, want %q", paths.ClaimedDir, filepath.Join(inboxDir, "claimed"))
	}
	if paths.DoneDir != filepath.Join(inboxDir, "done") {
		t.Fatalf("DoneDir = %q, want %q", paths.DoneDir, filepath.Join(inboxDir, "done"))
	}
	if paths.LogsDir != logsDir {
		t.Fatalf("LogsDir = %q, want %q", paths.LogsDir, logsDir)
	}
	if paths.BridgeLogFile != filepath.Join(logsDir, "bridge.jsonl") {
		t.Fatalf("BridgeLogFile = %q, want %q", paths.BridgeLogFile, filepath.Join(logsDir, "bridge.jsonl"))
	}
}
