package main

import (
	"encoding/json"
	"fmt"
	"os"

	admin "github.com/shinshin86/telegram-universal-bridge-go/internal/admin"
	core "github.com/shinshin86/telegram-universal-bridge-go/internal/core"
	schemas "github.com/shinshin86/telegram-universal-bridge-go/internal/schemas"
	types "github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// Extract --profile flag before command dispatch
	remaining, err := extractProfileFlag(args)
	if err != nil {
		return err
	}

	command := "summary"
	if len(remaining) > 0 {
		command = remaining[0]
	}

	switch command {
	case "summary":
		return printSummary()
	case "schemas":
		return printSchemas()
	case "check":
		return runCheck()
	default:
		return admin.Run(remaining)
	}
}

// extractProfileFlag removes --profile <name> from args and sets ActiveProfile.
func extractProfileFlag(args []string) ([]string, error) {
	var remaining []string
	for i := 0; i < len(args); i++ {
		if args[i] == "--profile" {
			if i+1 >= len(args) {
				return nil, fmt.Errorf("--profile requires a value")
			}
			name := args[i+1]
			if name == "" {
				return nil, fmt.Errorf("profile name cannot be empty")
			}
			core.ActiveProfile = core.SanitizeUserControlledName(name)
			i++ // skip the value
		} else {
			remaining = append(remaining, args[i])
		}
	}
	return remaining, nil
}

func printSummary() error {
	toolNames := make([]string, 0, len(schemas.ToolDefinitions))
	for _, tool := range schemas.ToolDefinitions {
		toolNames = append(toolNames, tool.Name)
	}

	return writeJSON(struct {
		Project string   `json:"project"`
		Goals   []string `json:"goals"`
		Tools   []string `json:"tools"`
	}{
		Project: "telegram-universal-bridge",
		Goals: []string{
			"Host-agnostic Telegram transport",
			"Pull-based MCP inbox for Claude Code, Codex, and Copilot CLI",
			"Operator-only access control mutations",
		},
		Tools: toolNames,
	})
}

func printSchemas() error {
	return writeJSON(schemas.ToolDefinitions)
}

func runCheck() error {
	chunks, err := core.ChunkText("alpha beta gamma", 6, types.ChunkModeNewline)
	if err != nil {
		return err
	}
	if len(chunks) < 2 {
		return fmt.Errorf("chunkText should split long text")
	}

	access := core.DefaultAccessState()
	access.AllowFrom = append(access.AllowFrom, "42")
	allowed := core.GateAccess(types.GateRequest{
		SenderID:  "42",
		ChatID:    "42",
		ChatType:  types.ChatTypePrivate,
		Mentioned: false,
	}, &access, 0)
	if allowed.Action != "deliver" {
		return fmt.Errorf("allowlisted DM should deliver")
	}

	pairingAccess := core.DefaultAccessState()
	pairDecision := core.GateAccess(types.GateRequest{
		SenderID:  "7",
		ChatID:    "7",
		ChatType:  types.ChatTypePrivate,
		Mentioned: false,
	}, &pairingAccess, 0)
	if pairDecision.Action != "pair" {
		return fmt.Errorf("unknown DM should trigger pairing by default")
	}

	if core.SanitizeUserControlledName("bad<name>.txt") != "bad_name_.txt" {
		return fmt.Errorf("filename sanitization should replace delimiters")
	}
	if core.SanitizeUserControlledName("../evil.txt") != "__evil.txt" {
		return fmt.Errorf("filename sanitization should replace path traversal characters")
	}
	if core.SanitizeUserControlledName("foo/bar\\baz") != "foo_bar_baz" {
		return fmt.Errorf("filename sanitization should replace path separators")
	}
	if core.SanitizeUserControlledName("evil\x00name.txt") != "evil_name.txt" {
		return fmt.Errorf("filename sanitization should replace null bytes")
	}
	if core.SanitizeUserControlledName("a..b...c") != "a_b_c" {
		return fmt.Errorf("filename sanitization should collapse repeated dot sequences")
	}

	senderHandle := "alice"
	receipt := core.ToQueueReceipt(types.InboundEnvelope{
		Source:       "telegram",
		ChatID:       "42",
		MessageID:    "9",
		SenderID:     "42",
		SenderHandle: &senderHandle,
		ChatType:     types.ChatTypePrivate,
		Text:         "hello",
		Mentioned:    false,
		ReceivedAt:   "2026-03-29T08:39:00.000Z",
	})
	if receipt.Status != types.QueueStatusPending {
		return fmt.Errorf("new queue receipts start pending")
	}

	previousStateDir, hadStateDir := os.LookupEnv("TELEGRAM_BRIDGE_STATE_DIR")
	savedProfile := core.ActiveProfile
	core.ActiveProfile = ""
	if err := os.Setenv("TELEGRAM_BRIDGE_STATE_DIR", "/tmp/bridge"); err != nil {
		return err
	}
	paths := core.ResolveBridgePaths()
	core.ActiveProfile = savedProfile
	if hadStateDir {
		if err := os.Setenv("TELEGRAM_BRIDGE_STATE_DIR", previousStateDir); err != nil {
			return err
		}
	} else {
		if err := os.Unsetenv("TELEGRAM_BRIDGE_STATE_DIR"); err != nil {
			return err
		}
	}
	if paths.StateDir != "/tmp/bridge" {
		return fmt.Errorf("state path override should be respected")
	}

	normalized := core.NormalizeAccessState(&types.AccessState{
		DmPolicy:  types.DmPolicyPairing,
		AllowFrom: []string{"1", "1"},
		Groups:    map[string]types.GroupPolicy{},
		Pending:   map[string]types.PendingEntry{},
	})
	if len(normalized.AllowFrom) != 1 {
		return fmt.Errorf("normalizeAccessState should dedupe allowFrom")
	}

	envValues, err := core.ReadSimpleEnvFile("/tmp/bridge-missing.env")
	if err != nil {
		return err
	}
	if len(envValues) != 0 {
		return fmt.Errorf("readSimpleEnvFile should tolerate missing files")
	}

	invalidAccessFile, err := os.CreateTemp("", "bridge-invalid-access-*.json")
	if err != nil {
		return err
	}
	invalidAccessPath := invalidAccessFile.Name()
	if err := invalidAccessFile.Close(); err != nil {
		return err
	}
	defer func() {
		_ = os.Remove(invalidAccessPath)
	}()
	if err := os.WriteFile(invalidAccessPath, []byte(`{"allowFrom": [}`), 0o600); err != nil {
		return err
	}
	if _, err := core.ReadAccessState(invalidAccessPath); err == nil {
		return fmt.Errorf("readAccessState should throw on invalid JSON")
	} else if !contains(err.Error(), "invalid JSON") {
		return fmt.Errorf("readAccessState should provide a helpful invalid JSON error")
	}

	if err := core.AssertSendablePath("/tmp/nonexistent.txt", "/tmp/bridge"); err != nil {
		return err
	}

	fmt.Println("check: ok")
	return nil
}

func writeJSON(value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

func contains(value, target string) bool {
	if len(target) == 0 {
		return true
	}
	if len(target) > len(value) {
		return false
	}

	for i := 0; i <= len(value)-len(target); i++ {
		if value[i:i+len(target)] == target {
			return true
		}
	}

	return false
}
