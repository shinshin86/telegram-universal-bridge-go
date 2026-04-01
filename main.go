package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	admin "github.com/shinshin86/telegram-universal-bridge-go/internal/admin"
	bridge "github.com/shinshin86/telegram-universal-bridge-go/internal/bridge"
	core "github.com/shinshin86/telegram-universal-bridge-go/internal/core"
	mcp "github.com/shinshin86/telegram-universal-bridge-go/internal/mcp"
	schemas "github.com/shinshin86/telegram-universal-bridge-go/internal/schemas"
	telegram "github.com/shinshin86/telegram-universal-bridge-go/internal/telegram"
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
	case "serve":
		if err := runServe(remaining); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
		return nil
	default:
		return admin.Run(remaining)
	}
}

func runServe(args []string) error {
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	}

	flags := flag.NewFlagSet("serve", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)

	var pollMode bool
	var mcpMode bool
	flags.BoolVar(&pollMode, "poll", false, "enable Telegram polling")
	flags.BoolVar(&mcpMode, "mcp", false, "enable MCP stdio server")

	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() > 0 {
		return fmt.Errorf("serve does not accept positional arguments: %v", flags.Args())
	}
	if !pollMode && !mcpMode {
		pollMode = true
		mcpMode = true
	}

	paths := core.ResolveBridgePaths()
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		envValues, err := core.ReadSimpleEnvFile(paths.EnvFile)
		if err != nil {
			return err
		}
		token = envValues["TELEGRAM_BOT_TOKEN"]
	}
	if token == "" {
		return fmt.Errorf("TELEGRAM_BOT_TOKEN is not configured")
	}

	if mcpMode {
		log.SetOutput(os.Stderr)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	client := telegram.NewClient(token)
	bot, err := client.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("telegram bot token validation failed: %w", err)
	}
	log.Printf("telegram bot ready: id=%d username=%q first_name=%q", bot.ID, bot.Username, bot.FirstName)

	var poller *bridge.Poller
	pollErrCh := make(chan error, 1)
	if pollMode {
		poller = bridge.NewPoller(client, paths)
		go func() {
			<-ctx.Done()
			poller.Stop()
		}()
	}

	if pollMode && mcpMode {
		go func() {
			pollErrCh <- poller.Start(ctx)
		}()

		go func() {
			<-ctx.Done()
			_ = os.Stdin.Close()
		}()

		serveErr := mcp.NewServer(client, paths, os.Stdin, os.Stdout).Serve(ctx)
		serveCanceled := ctx.Err() != nil
		cancel()
		poller.Stop()

		if pollErr := <-pollErrCh; pollErr != nil {
			return pollErr
		}
		if serveCanceled {
			return nil
		}
		return serveErr
	}

	if pollMode {
		return poller.Start(ctx)
	}

	go func() {
		<-ctx.Done()
		_ = os.Stdin.Close()
	}()

	serveErr := mcp.NewServer(client, paths, os.Stdin, os.Stdout).Serve(ctx)
	if ctx.Err() != nil {
		return nil
	}
	return serveErr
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
