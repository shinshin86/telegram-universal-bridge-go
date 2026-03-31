package core

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

const invalidAccessJSONMessage = "access.json contains invalid JSON — delete or fix the file manually"

// rawGroupPolicy mirrors GroupPolicy but uses *bool for RequireMention
// so we can distinguish "false" from "not present" (TS defaults to true).
type rawGroupPolicy struct {
	RequireMention *bool    `json:"requireMention"`
	AllowFrom      []string `json:"allowFrom"`
}

// rawPendingEntry mirrors PendingEntry but uses *int for Replies
// so we can default to 1 when absent (matching TS behavior).
type rawPendingEntry struct {
	SenderID  string `json:"senderId"`
	ChatID    string `json:"chatId"`
	CreatedAt int64  `json:"createdAt"`
	ExpiresAt int64  `json:"expiresAt"`
	Replies   *int   `json:"replies"`
}

// rawAccessState is used for JSON unmarshalling to handle defaults correctly.
type rawAccessState struct {
	DmPolicy        types.DmPolicy            `json:"dmPolicy"`
	AllowFrom       []string                  `json:"allowFrom"`
	Groups          map[string]rawGroupPolicy `json:"groups"`
	Pending         map[string]rawPendingEntry `json:"pending"`
	MentionPatterns *[]string                 `json:"mentionPatterns,omitempty"`
	AckReaction     *string                   `json:"ackReaction,omitempty"`
	ReplyToMode     *types.ReplyToMode        `json:"replyToMode,omitempty"`
	TextChunkLimit  *int                      `json:"textChunkLimit,omitempty"`
	ChunkMode       *types.ChunkMode          `json:"chunkMode,omitempty"`
}

func ReadAccessState(accessFile string) (types.AccessState, error) {
	data, err := os.ReadFile(accessFile)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return DefaultAccessState(), nil
		}
		return types.AccessState{}, err
	}

	var raw rawAccessState
	if err := json.Unmarshal(data, &raw); err != nil {
		return types.AccessState{}, errors.New(invalidAccessJSONMessage)
	}

	return normalizeRawAccessState(&raw), nil
}

func WriteAccessState(accessFile string, access types.AccessState) error {
	if err := os.MkdirAll(filepath.Dir(accessFile), 0o700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(access, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmpFile, err := os.CreateTemp(filepath.Dir(accessFile), ".access-*")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	defer func() {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
	}()

	if err := tmpFile.Chmod(0o600); err != nil {
		return err
	}
	if _, err := tmpFile.Write(data); err != nil {
		return err
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmpPath, accessFile); err != nil {
		return err
	}

	return nil
}

// NormalizeAccessState normalizes a typed AccessState (e.g. after programmatic construction).
func NormalizeAccessState(raw *types.AccessState) types.AccessState {
	fallback := DefaultAccessState()
	if raw == nil {
		return fallback
	}

	dmPolicy := fallback.DmPolicy
	switch raw.DmPolicy {
	case types.DmPolicyPairing, types.DmPolicyAllowlist, types.DmPolicyDisabled:
		dmPolicy = raw.DmPolicy
	}

	groups := make(map[string]types.GroupPolicy, len(raw.Groups))
	for groupID, group := range raw.Groups {
		groups[groupID] = types.GroupPolicy{
			RequireMention: group.RequireMention,
			AllowFrom:      normalizeStringSlice(group.AllowFrom),
		}
	}

	pending := make(map[string]types.PendingEntry, len(raw.Pending))
	for code, entry := range raw.Pending {
		if entry.SenderID == "" || entry.ChatID == "" {
			continue
		}
		if entry.Replies == 0 {
			entry.Replies = 1
		}
		pending[code] = entry
	}

	return types.AccessState{
		DmPolicy:        dmPolicy,
		AllowFrom:       normalizeStringSlice(raw.AllowFrom),
		Groups:          groups,
		Pending:         pending,
		MentionPatterns: raw.MentionPatterns,
		AckReaction:     raw.AckReaction,
		ReplyToMode:     raw.ReplyToMode,
		TextChunkLimit:  raw.TextChunkLimit,
		ChunkMode:       raw.ChunkMode,
	}
}

// normalizeRawAccessState normalizes from JSON-unmarshalled raw state,
// handling defaults for requireMention (true) and replies (1).
func normalizeRawAccessState(raw *rawAccessState) types.AccessState {
	fallback := DefaultAccessState()
	if raw == nil {
		return fallback
	}

	dmPolicy := fallback.DmPolicy
	switch raw.DmPolicy {
	case types.DmPolicyPairing, types.DmPolicyAllowlist, types.DmPolicyDisabled:
		dmPolicy = raw.DmPolicy
	}

	var mentionPatterns *[]string
	if raw.MentionPatterns != nil {
		normalized := normalizeStringSlice(*raw.MentionPatterns)
		mentionPatterns = &normalized
	}

	var ackReaction *string
	if raw.AckReaction != nil {
		value := *raw.AckReaction
		ackReaction = &value
	}

	var replyToMode *types.ReplyToMode
	if raw.ReplyToMode != nil {
		switch *raw.ReplyToMode {
		case types.ReplyToModeOff, types.ReplyToModeFirst, types.ReplyToModeAll:
			value := *raw.ReplyToMode
			replyToMode = &value
		}
	}

	var textChunkLimit *int
	if raw.TextChunkLimit != nil {
		value := *raw.TextChunkLimit
		textChunkLimit = &value
	}

	var chunkMode *types.ChunkMode
	if raw.ChunkMode != nil {
		switch *raw.ChunkMode {
		case types.ChunkModeLength, types.ChunkModeNewline:
			value := *raw.ChunkMode
			chunkMode = &value
		}
	}

	return types.AccessState{
		DmPolicy:        dmPolicy,
		AllowFrom:       normalizeStringSlice(raw.AllowFrom),
		Groups:          normalizeRawGroups(raw.Groups),
		Pending:         normalizeRawPending(raw.Pending),
		MentionPatterns: mentionPatterns,
		AckReaction:     ackReaction,
		ReplyToMode:     replyToMode,
		TextChunkLimit:  textChunkLimit,
		ChunkMode:       chunkMode,
	}
}

func normalizeRawGroups(groups map[string]rawGroupPolicy) map[string]types.GroupPolicy {
	if groups == nil {
		return map[string]types.GroupPolicy{}
	}

	normalized := make(map[string]types.GroupPolicy, len(groups))
	for groupID, group := range groups {
		requireMention := true // TS default: ?? true
		if group.RequireMention != nil {
			requireMention = *group.RequireMention
		}
		normalized[groupID] = types.GroupPolicy{
			RequireMention: requireMention,
			AllowFrom:      normalizeStringSlice(group.AllowFrom),
		}
	}

	return normalized
}

func normalizeRawPending(pending map[string]rawPendingEntry) map[string]types.PendingEntry {
	if pending == nil {
		return map[string]types.PendingEntry{}
	}

	normalized := make(map[string]types.PendingEntry, len(pending))
	for code, entry := range pending {
		if entry.SenderID == "" || entry.ChatID == "" {
			continue
		}
		replies := 1 // TS default
		if entry.Replies != nil {
			replies = *entry.Replies
		}
		normalized[code] = types.PendingEntry{
			SenderID:  entry.SenderID,
			ChatID:    entry.ChatID,
			CreatedAt: entry.CreatedAt,
			ExpiresAt: entry.ExpiresAt,
			Replies:   replies,
		}
	}

	return normalized
}

func normalizeStringSlice(values []string) []string {
	if len(values) == 0 {
		return []string{}
	}

	seen := make(map[string]struct{}, len(values))
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		normalized = append(normalized, value)
	}

	return normalized
}

func DefaultAccessState() types.AccessState {
	return types.AccessState{
		DmPolicy:  types.DmPolicyPairing,
		AllowFrom: []string{},
		Groups:    map[string]types.GroupPolicy{},
		Pending:   map[string]types.PendingEntry{},
	}
}
