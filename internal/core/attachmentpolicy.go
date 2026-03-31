package core

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var (
	userControlledNamePattern = regexp.MustCompile(`[<>\[\]\r\n;\x00/\\]+`)
	consecutiveDotsPattern    = regexp.MustCompile(`\.{2,}`)
)

func SanitizeUserControlledName(value string) string {
	sanitized := userControlledNamePattern.ReplaceAllString(value, "_")
	return consecutiveDotsPattern.ReplaceAllString(sanitized, "_")
}

func AssertSendablePath(filePath string, stateDir string) error {
	resolvedFilePath, err := filepath.EvalSymlinks(filePath)
	if err != nil {
		return nil
	}

	resolvedStateDir, err := filepath.EvalSymlinks(stateDir)
	if err != nil {
		return nil
	}

	statePrefix := filepath.Join(resolvedStateDir) + string(filepath.Separator)
	downloadsPrefix := filepath.Join(resolvedStateDir, "downloads") + string(filepath.Separator)
	inboxPrefix := filepath.Join(resolvedStateDir, "inbox") + string(filepath.Separator)

	if strings.HasPrefix(resolvedFilePath, statePrefix) &&
		!strings.HasPrefix(resolvedFilePath, downloadsPrefix) &&
		!strings.HasPrefix(resolvedFilePath, inboxPrefix) {
		return fmt.Errorf("refusing to send bridge state file: %s", filePath)
	}

	return nil
}
