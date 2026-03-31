package core

import (
	"os"
	"path/filepath"
)

type BridgePaths struct {
	StateDir      string
	EnvFile       string
	AccessFile    string
	ApprovedDir   string
	DownloadsDir  string
	InboxDir      string
	PendingDir    string
	ClaimedDir    string
	DoneDir       string
	LogsDir       string
	BridgeLogFile string
}

func ResolveStateDir() string {
	if stateDir := os.Getenv("TELEGRAM_BRIDGE_STATE_DIR"); stateDir != "" {
		return stateDir
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join("~", ".telegram-universal-bridge")
	}

	return filepath.Join(homeDir, ".telegram-universal-bridge")
}

func ResolveBridgePaths() BridgePaths {
	stateDir := ResolveStateDir()
	inboxDir := filepath.Join(stateDir, "inbox")
	logsDir := filepath.Join(stateDir, "logs")

	return BridgePaths{
		StateDir:      stateDir,
		EnvFile:       filepath.Join(stateDir, ".env"),
		AccessFile:    filepath.Join(stateDir, "access.json"),
		ApprovedDir:   filepath.Join(stateDir, "approved"),
		DownloadsDir:  filepath.Join(stateDir, "downloads"),
		InboxDir:      inboxDir,
		PendingDir:    filepath.Join(inboxDir, "pending"),
		ClaimedDir:    filepath.Join(inboxDir, "claimed"),
		DoneDir:       filepath.Join(inboxDir, "done"),
		LogsDir:       logsDir,
		BridgeLogFile: filepath.Join(logsDir, "bridge.jsonl"),
	}
}
