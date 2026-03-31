package core

import (
	"os"
	"path/filepath"
	"sort"
)

// ActiveProfile holds the current profile name.
// Empty string means the default profile (backward compatible).
var ActiveProfile string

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

func resolveBaseDir() string {
	if stateDir := os.Getenv("TELEGRAM_BRIDGE_STATE_DIR"); stateDir != "" {
		return stateDir
	}

	homeDir, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join("~", ".telegram-universal-bridge")
	}

	return filepath.Join(homeDir, ".telegram-universal-bridge")
}

func ResolveStateDir() string {
	baseDir := resolveBaseDir()
	if ActiveProfile != "" {
		return filepath.Join(baseDir, "profiles", ActiveProfile)
	}
	return baseDir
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

// ListProfiles returns sorted profile names found under <baseDir>/profiles/.
func ListProfiles() ([]string, error) {
	baseDir := resolveBaseDir()
	profilesDir := filepath.Join(baseDir, "profiles")

	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}
