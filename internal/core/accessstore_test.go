package core

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

func TestAccessStoreReadMissingReturnsDefaultState(t *testing.T) {
	accessFile := filepath.Join(t.TempDir(), "missing", "access.json")

	got, err := ReadAccessState(accessFile)
	if err != nil {
		t.Fatalf("ReadAccessState() error = %v, want nil", err)
	}

	want := DefaultAccessState()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadAccessState() = %#v, want %#v", got, want)
	}
}

func TestAccessStoreWriteReadRoundTrip(t *testing.T) {
	accessFile := filepath.Join(t.TempDir(), "state", "access.json")
	replyToMode := types.ReplyToModeFirst
	chunkMode := types.ChunkModeNewline
	textChunkLimit := 42
	ackReaction := "👍"
	mentionPatterns := []string{"bot", "bridge"}

	want := types.AccessState{
		DmPolicy:  types.DmPolicyAllowlist,
		AllowFrom: []string{"1", "2"},
		Groups: map[string]types.GroupPolicy{
			"group-1": {
				RequireMention: false,
				AllowFrom:      []string{"10", "11"},
			},
		},
		Pending: map[string]types.PendingEntry{
			"abc123": {
				SenderID:  "sender-1",
				ChatID:    "chat-1",
				CreatedAt: 10,
				ExpiresAt: 20,
				Replies:   1,
			},
		},
		MentionPatterns: &mentionPatterns,
		AckReaction:     &ackReaction,
		ReplyToMode:     &replyToMode,
		TextChunkLimit:  &textChunkLimit,
		ChunkMode:       &chunkMode,
	}

	if err := WriteAccessState(accessFile, want); err != nil {
		t.Fatalf("WriteAccessState() error = %v", err)
	}

	got, err := ReadAccessState(accessFile)
	if err != nil {
		t.Fatalf("ReadAccessState() error = %v", err)
	}

	want = NormalizeAccessState(&want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadAccessState() = %#v, want %#v", got, want)
	}
}

func TestAccessStoreInvalidJSONReturnsHelpfulError(t *testing.T) {
	accessFile := filepath.Join(t.TempDir(), "access.json")
	if err := os.WriteFile(accessFile, []byte("{"), 0o600); err != nil {
		t.Fatalf("os.WriteFile() error = %v", err)
	}

	_, err := ReadAccessState(accessFile)
	if err == nil {
		t.Fatal("ReadAccessState() error = nil, want non-nil")
	}
	if err.Error() != invalidAccessJSONMessage {
		t.Fatalf("ReadAccessState() error = %q, want %q", err.Error(), invalidAccessJSONMessage)
	}
}

func TestAccessStoreNormalizeStringSliceDeduplicates(t *testing.T) {
	got := normalizeStringSlice([]string{"1", "1"})
	want := []string{"1"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeStringSlice() = %#v, want %#v", got, want)
	}
}

func TestAccessStoreNormalizeAccessStateDefaultsInvalidDmPolicy(t *testing.T) {
	raw := &types.AccessState{
		DmPolicy:  types.DmPolicy("invalid"),
		AllowFrom: []string{"1"},
	}

	got := NormalizeAccessState(raw)
	if got.DmPolicy != types.DmPolicyPairing {
		t.Fatalf("NormalizeAccessState().DmPolicy = %q, want %q", got.DmPolicy, types.DmPolicyPairing)
	}
}
