package admin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	core "github.com/shinshin86/telegram-universal-bridge-go/internal/core"
	types "github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

var (
	validPolicies = map[string]types.DmPolicy{
		string(types.DmPolicyPairing):   types.DmPolicyPairing,
		string(types.DmPolicyAllowlist): types.DmPolicyAllowlist,
		string(types.DmPolicyDisabled):  types.DmPolicyDisabled,
	}
	validReplyToModes = map[string]types.ReplyToMode{
		string(types.ReplyToModeOff):   types.ReplyToModeOff,
		string(types.ReplyToModeFirst): types.ReplyToModeFirst,
		string(types.ReplyToModeAll):   types.ReplyToModeAll,
	}
	validChunkModes = map[string]types.ChunkMode{
		string(types.ChunkModeLength):  types.ChunkModeLength,
		string(types.ChunkModeNewline): types.ChunkModeNewline,
	}
)

type pathsOutput struct {
	StateDir        string `json:"stateDir"`
	EnvFile         string `json:"envFile"`
	AccessFile      string `json:"accessFile"`
	ApprovedDir     string `json:"approvedDir"`
	DownloadsDir    string `json:"downloadsDir"`
	InboxDir        string `json:"inboxDir"`
	PendingDir      string `json:"pendingDir"`
	ClaimedDir      string `json:"claimedDir"`
	DoneDir         string `json:"doneDir"`
	LogsDir         string `json:"logsDir"`
	BridgeLogFile   string `json:"bridgeLogFile"`
	TokenConfigured bool   `json:"tokenConfigured"`
}

type statusPathsOutput struct {
	StateDir    string `json:"stateDir"`
	AccessFile  string `json:"accessFile"`
	ApprovedDir string `json:"approvedDir"`
	EnvFile     string `json:"envFile"`
}

type statusPendingOutput struct {
	Code      string `json:"code"`
	SenderID  string `json:"senderId"`
	ChatID    string `json:"chatId"`
	Age       string `json:"age"`
	ExpiresIn string `json:"expiresIn"`
	Replies   int    `json:"replies"`
}

type statusGroupOutput struct {
	GroupID        string   `json:"groupId"`
	RequireMention bool     `json:"requireMention"`
	AllowFrom      []string `json:"allowFrom"`
}

type statusDeliveryOutput struct {
	AckReaction    string `json:"ackReaction"`
	ReplyToMode    string `json:"replyToMode"`
	TextChunkLimit int    `json:"textChunkLimit"`
	ChunkMode      string `json:"chunkMode"`
}

type statusOutput struct {
	Paths           statusPathsOutput     `json:"paths"`
	DmPolicy        string                `json:"dmPolicy"`
	AllowFrom       []string              `json:"allowFrom"`
	Pending         []statusPendingOutput `json:"pending"`
	Groups          []statusGroupOutput   `json:"groups"`
	MentionPatterns []string              `json:"mentionPatterns"`
	Delivery        statusDeliveryOutput  `json:"delivery"`
}

func Run(args []string) error {
	command := ""
	subcommand := ""
	if len(args) > 0 {
		command = args[0]
	}
	if len(args) > 1 {
		subcommand = args[1]
	}

	if command == "" || command == "status" {
		return printStatus()
	}

	switch command {
	case "help":
		printHelp()
		return nil
	case "paths":
		return printPaths()
	case "pair":
		code, err := requireArg(subcommand, "code")
		if err != nil {
			return err
		}
		return pair(code)
	case "deny":
		code, err := requireArg(subcommand, "code")
		if err != nil {
			return err
		}
		return deny(code)
	case "allow":
		senderID, err := requireArg(subcommand, "senderId")
		if err != nil {
			return err
		}
		return allow(senderID)
	case "remove":
		senderID, err := requireArg(subcommand, "senderId")
		if err != nil {
			return err
		}
		return remove(senderID)
	case "policy":
		policy, err := requireArg(subcommand, "policy")
		if err != nil {
			return err
		}
		return setPolicy(policy)
	case "group":
		if subcommand == "add" {
			groupID, err := requireArg(argAt(args, 2), "groupId")
			if err != nil {
				return err
			}
			return addGroup(groupID, args[3:])
		}
		if subcommand == "rm" {
			groupID, err := requireArg(argAt(args, 2), "groupId")
			if err != nil {
				return err
			}
			return removeGroup(groupID)
		}
		if subcommand == "" {
			return fmt.Errorf("unsupported group command: (missing)")
		}
		return fmt.Errorf("unsupported group command: %s", subcommand)
	case "set":
		key, err := requireArg(subcommand, "key")
		if err != nil {
			return err
		}
		value, err := requireArg(argAt(args, 2), "value")
		if err != nil {
			return err
		}
		return setConfig(key, value)
	case "init":
		return initState()
	case "profile":
		return handleProfile(subcommand, argAt(args, 2))
	default:
		return fmt.Errorf("unknown command: %s", command)
	}
}

func printHelp() {
	fmt.Fprintln(os.Stdout, `telegram-bridge-admin

Commands:
  help
  paths
  status
  pair <code>
  deny <code>
  allow <senderId>
  remove <senderId>
  policy <pairing|allowlist|disabled>
  group add <groupId> [--no-mention] [--allow id1,id2]
  group rm <groupId>
  set <ackReaction|replyToMode|textChunkLimit|chunkMode|mentionPatterns> <value>
  profile list
  profile create <name>

Global flags:
  --profile <name>    Use a named profile instead of the default

Examples:
  telegram-bridge status
  telegram-bridge --profile work status
  telegram-bridge --profile work init
  telegram-bridge pair a4f91c
  telegram-bridge allow 412587349
  telegram-bridge policy allowlist
  telegram-bridge group add -1001654782309 --allow 412587349,628194073
  telegram-bridge set mentionPatterns '["^hey bridge\\b"]'
  telegram-bridge profile list
  telegram-bridge profile create work`)
}

func loadAccess() (types.AccessState, bool, core.BridgePaths, error) {
	paths := core.ResolveBridgePaths()
	access, err := core.ReadAccessState(paths.AccessFile)
	if err != nil {
		return types.AccessState{}, false, core.BridgePaths{}, err
	}

	changed := core.PruneExpiredPending(&access, nowMillis())
	return access, changed, paths, nil
}

func maybePersistPrunedAccess(paths core.BridgePaths, access types.AccessState, changed bool) error {
	if !changed {
		return nil
	}
	return core.WriteAccessState(paths.AccessFile, access)
}

func printPaths() error {
	paths := core.ResolveBridgePaths()
	envValues, err := core.ReadSimpleEnvFile(paths.EnvFile)
	if err != nil {
		return err
	}

	output := pathsOutput{
		StateDir:        paths.StateDir,
		EnvFile:         paths.EnvFile,
		AccessFile:      paths.AccessFile,
		ApprovedDir:     paths.ApprovedDir,
		DownloadsDir:    paths.DownloadsDir,
		InboxDir:        paths.InboxDir,
		PendingDir:      paths.PendingDir,
		ClaimedDir:      paths.ClaimedDir,
		DoneDir:         paths.DoneDir,
		LogsDir:         paths.LogsDir,
		BridgeLogFile:   paths.BridgeLogFile,
		TokenConfigured: os.Getenv("TELEGRAM_BOT_TOKEN") != "" || envValues["TELEGRAM_BOT_TOKEN"] != "",
	}

	return writeJSON(output)
}

func printStatus() error {
	access, changed, paths, err := loadAccess()
	if err != nil {
		return err
	}
	if err := maybePersistPrunedAccess(paths, access, changed); err != nil {
		return err
	}

	now := nowMillis()
	pendingCodes := make([]string, 0, len(access.Pending))
	for code := range access.Pending {
		pendingCodes = append(pendingCodes, code)
	}
	sort.Strings(pendingCodes)

	pending := make([]statusPendingOutput, 0, len(pendingCodes))
	for _, code := range pendingCodes {
		entry := access.Pending[code]
		pending = append(pending, statusPendingOutput{
			Code:      code,
			SenderID:  entry.SenderID,
			ChatID:    entry.ChatID,
			Age:       formatAge(now - entry.CreatedAt),
			ExpiresIn: formatAge(maxInt64(0, entry.ExpiresAt-now)),
			Replies:   entry.Replies,
		})
	}

	groupIDs := make([]string, 0, len(access.Groups))
	for groupID := range access.Groups {
		groupIDs = append(groupIDs, groupID)
	}
	sort.Strings(groupIDs)

	groups := make([]statusGroupOutput, 0, len(groupIDs))
	for _, groupID := range groupIDs {
		group := access.Groups[groupID]
		groups = append(groups, statusGroupOutput{
			GroupID:        groupID,
			RequireMention: group.RequireMention,
			AllowFrom:      group.AllowFrom,
		})
	}

	mentionPatterns := []string{}
	if access.MentionPatterns != nil {
		mentionPatterns = *access.MentionPatterns
	}

	ackReaction := ""
	if access.AckReaction != nil {
		ackReaction = *access.AckReaction
	}

	replyToMode := string(types.ReplyToModeFirst)
	if access.ReplyToMode != nil {
		replyToMode = string(*access.ReplyToMode)
	}

	textChunkLimit := 4096
	if access.TextChunkLimit != nil {
		textChunkLimit = *access.TextChunkLimit
	}

	chunkMode := string(types.ChunkModeLength)
	if access.ChunkMode != nil {
		chunkMode = string(*access.ChunkMode)
	}

	output := statusOutput{
		Paths: statusPathsOutput{
			StateDir:    paths.StateDir,
			AccessFile:  paths.AccessFile,
			ApprovedDir: paths.ApprovedDir,
			EnvFile:     paths.EnvFile,
		},
		DmPolicy:        string(access.DmPolicy),
		AllowFrom:       access.AllowFrom,
		Pending:         pending,
		Groups:          groups,
		MentionPatterns: mentionPatterns,
		Delivery: statusDeliveryOutput{
			AckReaction:    ackReaction,
			ReplyToMode:    replyToMode,
			TextChunkLimit: textChunkLimit,
			ChunkMode:      chunkMode,
		},
	}

	return writeJSON(output)
}

func initState() error {
	paths := core.ResolveBridgePaths()
	for _, dir := range []string{
		paths.ApprovedDir,
		paths.DownloadsDir,
		paths.PendingDir,
		paths.ClaimedDir,
		paths.DoneDir,
		paths.LogsDir,
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}

	if err := core.WriteAccessState(paths.AccessFile, core.DefaultAccessState()); err != nil {
		return err
	}

	_, err := fmt.Fprintf(os.Stdout, "initialized %s\n", paths.AccessFile)
	return err
}

func handleProfile(subcommand, profileName string) error {
	switch subcommand {
	case "list":
		return listProfiles()
	case "create":
		if profileName == "" {
			return fmt.Errorf("missing argument: profile name\nUsage: telegram-bridge profile create <name>")
		}
		return createProfile(profileName)
	case "":
		return fmt.Errorf("missing profile subcommand\nUsage: telegram-bridge profile <list|create>")
	default:
		return fmt.Errorf("unknown profile subcommand: %s", subcommand)
	}
}

func listProfiles() error {
	profiles, err := core.ListProfiles()
	if err != nil {
		return err
	}

	type profileInfo struct {
		Name   string `json:"name"`
		Active bool   `json:"active"`
	}
	output := make([]profileInfo, 0, len(profiles)+1)

	// Default profile is always present
	output = append(output, profileInfo{
		Name:   "(default)",
		Active: core.ActiveProfile == "",
	})
	for _, name := range profiles {
		output = append(output, profileInfo{
			Name:   name,
			Active: core.ActiveProfile == name,
		})
	}

	return writeJSON(output)
}

func createProfile(name string) error {
	sanitized := core.SanitizeUserControlledName(name)
	if sanitized == "" {
		return fmt.Errorf("invalid profile name: %s", name)
	}

	savedProfile := core.ActiveProfile
	core.ActiveProfile = sanitized
	defer func() { core.ActiveProfile = savedProfile }()

	paths := core.ResolveBridgePaths()
	for _, dir := range []string{
		paths.ApprovedDir,
		paths.DownloadsDir,
		paths.PendingDir,
		paths.ClaimedDir,
		paths.DoneDir,
		paths.LogsDir,
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return err
		}
	}

	if err := core.WriteAccessState(paths.AccessFile, core.DefaultAccessState()); err != nil {
		return err
	}

	_, err := fmt.Fprintf(os.Stdout, "created profile %q at %s\n", name, paths.StateDir)
	return err
}

func pair(code string) error {
	access, _, paths, err := loadAccess()
	if err != nil {
		return err
	}

	pending, ok := access.Pending[code]
	if !ok {
		return fmt.Errorf("pairing code not found: %s", code)
	}
	if pending.ExpiresAt < nowMillis() {
		delete(access.Pending, code)
		if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
			return err
		}
		return fmt.Errorf("pairing code expired: %s", code)
	}

	access.AllowFrom = addUnique(access.AllowFrom, pending.SenderID)
	delete(access.Pending, code)
	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		return err
	}
	if err := os.MkdirAll(paths.ApprovedDir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(paths.ApprovedDir, pending.SenderID), []byte(pending.ChatID+"\n"), 0o600); err != nil {
		return err
	}

	_, err = fmt.Fprintf(os.Stdout, "paired sender %s via code %s\n", pending.SenderID, code)
	return err
}

func deny(code string) error {
	access, _, paths, err := loadAccess()
	if err != nil {
		return err
	}
	if _, ok := access.Pending[code]; !ok {
		return fmt.Errorf("pairing code not found: %s", code)
	}

	delete(access.Pending, code)
	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		return err
	}

	_, err = fmt.Fprintf(os.Stdout, "denied pairing code %s\n", code)
	return err
}

func allow(senderID string) error {
	access, _, paths, err := loadAccess()
	if err != nil {
		return err
	}

	access.AllowFrom = addUnique(access.AllowFrom, senderID)
	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		return err
	}

	_, err = fmt.Fprintf(os.Stdout, "allowlisted sender %s\n", senderID)
	return err
}

func remove(senderID string) error {
	access, _, paths, err := loadAccess()
	if err != nil {
		return err
	}

	filtered := make([]string, 0, len(access.AllowFrom))
	for _, existing := range access.AllowFrom {
		if existing != senderID {
			filtered = append(filtered, existing)
		}
	}
	access.AllowFrom = filtered

	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		return err
	}

	_, err = fmt.Fprintf(os.Stdout, "removed sender %s from allowlist\n", senderID)
	return err
}

func setPolicy(policy string) error {
	validPolicy, ok := validPolicies[policy]
	if !ok {
		return fmt.Errorf("invalid policy: %s", policy)
	}

	access, _, paths, err := loadAccess()
	if err != nil {
		return err
	}

	access.DmPolicy = validPolicy
	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		return err
	}

	_, err = fmt.Fprintf(os.Stdout, "set dmPolicy=%s\n", policy)
	return err
}

func addGroup(groupID string, args []string) error {
	access, _, paths, err := loadAccess()
	if err != nil {
		return err
	}

	allowFrom, err := parseAllowFlag(args)
	if err != nil {
		return err
	}

	requireMention := true
	for _, arg := range args {
		if arg == "--no-mention" {
			requireMention = false
			break
		}
	}

	access.Groups[groupID] = types.GroupPolicy{
		RequireMention: requireMention,
		AllowFrom:      allowFrom,
	}
	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		return err
	}

	_, err = fmt.Fprintf(os.Stdout, "enabled group %s\n", groupID)
	return err
}

func removeGroup(groupID string) error {
	access, _, paths, err := loadAccess()
	if err != nil {
		return err
	}

	delete(access.Groups, groupID)
	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		return err
	}

	_, err = fmt.Fprintf(os.Stdout, "removed group %s\n", groupID)
	return err
}

func setConfig(key, rawValue string) error {
	access, _, paths, err := loadAccess()
	if err != nil {
		return err
	}

	switch key {
	case "ackReaction":
		value := rawValue
		access.AckReaction = &value
	case "replyToMode":
		mode, ok := validReplyToModes[rawValue]
		if !ok {
			return fmt.Errorf("invalid replyToMode: %s", rawValue)
		}
		access.ReplyToMode = &mode
	case "textChunkLimit":
		parsed, err := strconv.Atoi(rawValue)
		if err != nil || parsed < 1 || parsed > 4096 {
			return fmt.Errorf("textChunkLimit must be an integer between 1 and 4096")
		}
		access.TextChunkLimit = &parsed
	case "chunkMode":
		mode, ok := validChunkModes[rawValue]
		if !ok {
			return fmt.Errorf("invalid chunkMode: %s", rawValue)
		}
		access.ChunkMode = &mode
	case "mentionPatterns":
		var parsed []string
		if err := json.Unmarshal([]byte(rawValue), &parsed); err != nil {
			return fmt.Errorf("mentionPatterns must be a JSON array of strings")
		}
		if parsed == nil {
			return fmt.Errorf("mentionPatterns must be a JSON array of strings")
		}
		for _, pattern := range parsed {
			if _, err := regexp.Compile(pattern); err != nil {
				return err
			}
		}
		access.MentionPatterns = &parsed
	default:
		return fmt.Errorf("unsupported key: %s", key)
	}

	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		return err
	}

	_, err = fmt.Fprintf(os.Stdout, "set %s\n", key)
	return err
}

func formatAge(ms int64) string {
	if ms < 1000 {
		return "0s"
	}

	seconds := ms / 1000
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}

	minutes := seconds / 60
	if minutes < 60 {
		return fmt.Sprintf("%dm", minutes)
	}

	hours := minutes / 60
	if hours < 24 {
		return fmt.Sprintf("%dh", hours)
	}

	days := hours / 24
	return fmt.Sprintf("%dd", days)
}

func addUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}
	return append(values, value)
}

func parseAllowFlag(args []string) ([]string, error) {
	for i, arg := range args {
		if arg != "--allow" {
			continue
		}
		if i+1 >= len(args) || args[i+1] == "" {
			return nil, fmt.Errorf("--allow requires a comma-separated value")
		}

		rawItems := strings.Split(args[i+1], ",")
		values := make([]string, 0, len(rawItems))
		for _, item := range rawItems {
			item = strings.TrimSpace(item)
			if item != "" {
				values = append(values, item)
			}
		}
		return values, nil
	}

	return []string{}, nil
}

func argAt(values []string, index int) string {
	if index < 0 || index >= len(values) {
		return ""
	}
	return values[index]
}

func requireArg(value, label string) (string, error) {
	if value == "" {
		return "", fmt.Errorf("missing argument: %s", label)
	}
	return value, nil
}

func writeJSON(value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	_, err = os.Stdout.Write(data)
	return err
}

func nowMillis() int64 {
	return time.Now().UnixMilli()
}

func maxInt64(left, right int64) int64 {
	if left > right {
		return left
	}
	return right
}
