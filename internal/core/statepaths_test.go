package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStatePathsEnvOverride(t *testing.T) {
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "/tmp/bridge")
	ActiveProfile = ""
	defer func() { ActiveProfile = "" }()

	paths := ResolveBridgePaths()
	if paths.StateDir != "/tmp/bridge" {
		t.Fatalf("StateDir = %q, want %q", paths.StateDir, "/tmp/bridge")
	}
}

func TestStatePathsDefaultUsesHomeDir(t *testing.T) {
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "")
	t.Setenv("HOME", "/tmp/test-home")
	ActiveProfile = ""
	defer func() { ActiveProfile = "" }()

	stateDir := ResolveStateDir()
	want := filepath.Join("/tmp/test-home", ".telegram-universal-bridge")
	if stateDir != want {
		t.Fatalf("ResolveStateDir() = %q, want %q", stateDir, want)
	}
}

func TestStatePathsSubPaths(t *testing.T) {
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "/tmp/bridge")
	ActiveProfile = ""
	defer func() { ActiveProfile = "" }()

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

func TestStatePathsWithProfile(t *testing.T) {
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "")
	t.Setenv("HOME", "/tmp/test-home")
	ActiveProfile = "work"
	defer func() { ActiveProfile = "" }()

	stateDir := ResolveStateDir()
	want := filepath.Join("/tmp/test-home", ".telegram-universal-bridge", "profiles", "work")
	if stateDir != want {
		t.Fatalf("ResolveStateDir() = %q, want %q", stateDir, want)
	}
}

func TestStatePathsProfileWithEnvOverride(t *testing.T) {
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "/custom/base")
	ActiveProfile = "personal"
	defer func() { ActiveProfile = "" }()

	stateDir := ResolveStateDir()
	want := filepath.Join("/custom/base", "profiles", "personal")
	if stateDir != want {
		t.Fatalf("ResolveStateDir() = %q, want %q", stateDir, want)
	}
}

func TestListProfilesEmpty(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", tmpDir)
	ActiveProfile = ""
	defer func() { ActiveProfile = "" }()

	profiles, err := ListProfiles()
	if err != nil {
		t.Fatalf("ListProfiles() error: %v", err)
	}
	if len(profiles) != 0 {
		t.Fatalf("ListProfiles() = %v, want empty", profiles)
	}
}

func TestListProfilesWithEntries(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("TELEGRAM_BRIDGE_STATE_DIR", tmpDir)
	ActiveProfile = ""
	defer func() { ActiveProfile = "" }()

	profilesDir := filepath.Join(tmpDir, "profiles")
	for _, name := range []string{"work", "personal", "bot3"} {
		if err := os.MkdirAll(filepath.Join(profilesDir, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Create a file (not a dir) — should be ignored
	if err := os.WriteFile(filepath.Join(profilesDir, "not-a-profile"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	profiles, err := ListProfiles()
	if err != nil {
		t.Fatalf("ListProfiles() error: %v", err)
	}
	want := []string{"bot3", "personal", "work"}
	if len(profiles) != len(want) {
		t.Fatalf("ListProfiles() = %v, want %v", profiles, want)
	}
	for i, name := range want {
		if profiles[i] != name {
			t.Fatalf("ListProfiles()[%d] = %q, want %q", i, profiles[i], name)
		}
	}
}
