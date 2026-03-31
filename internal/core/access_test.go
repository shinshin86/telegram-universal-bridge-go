package core

import (
	"testing"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

func TestGateAccessAllowlistedDMDelivers(t *testing.T) {
	access := DefaultAccessState()
	access.AllowFrom = []string{"sender-1"}

	got := GateAccess(types.GateRequest{
		SenderID: "sender-1",
		ChatID:   "chat-1",
		ChatType: types.ChatTypePrivate,
	}, &access, 100)

	if got != (types.GateDecision{Action: "deliver"}) {
		t.Fatalf("GateAccess() = %#v, want deliver", got)
	}
}

func TestGateAccessUnknownDMTriggersPairing(t *testing.T) {
	access := DefaultAccessState()
	now := int64(100)

	got := GateAccess(types.GateRequest{
		SenderID: "sender-1",
		ChatID:   "chat-1",
		ChatType: types.ChatTypePrivate,
	}, &access, now)

	if got.Action != "pair" || got.Code == "" || got.IsResend {
		t.Fatalf("GateAccess() = %#v, want first pair decision", got)
	}

	entry, ok := access.Pending[got.Code]
	if !ok {
		t.Fatalf("pending[%q] missing", got.Code)
	}
	if entry != (types.PendingEntry{
		SenderID:  "sender-1",
		ChatID:    "chat-1",
		CreatedAt: now,
		ExpiresAt: now + DefaultPairingTTLMs,
		Replies:   1,
	}) {
		t.Fatalf("pending entry = %#v, want expected values", entry)
	}
}

func TestGateAccessUnknownDMWithAllowlistPolicyDrops(t *testing.T) {
	access := DefaultAccessState()
	access.DmPolicy = types.DmPolicyAllowlist

	got := GateAccess(types.GateRequest{
		SenderID: "sender-1",
		ChatID:   "chat-1",
		ChatType: types.ChatTypePrivate,
	}, &access, 100)

	if got != (types.GateDecision{Action: "drop"}) {
		t.Fatalf("GateAccess() = %#v, want drop", got)
	}
}

func TestGateAccessDisabledPolicyDrops(t *testing.T) {
	access := DefaultAccessState()
	access.DmPolicy = types.DmPolicyDisabled

	got := GateAccess(types.GateRequest{
		SenderID: "sender-1",
		ChatID:   "chat-1",
		ChatType: types.ChatTypePrivate,
	}, &access, 100)

	if got != (types.GateDecision{Action: "drop"}) {
		t.Fatalf("GateAccess() = %#v, want drop", got)
	}
}

func TestPairingCodeResendOnSecondMessageFromSameSender(t *testing.T) {
	access := DefaultAccessState()
	access.Pending["abc123"] = types.PendingEntry{
		SenderID:  "sender-1",
		ChatID:    "chat-1",
		CreatedAt: 10,
		ExpiresAt: 1000,
		Replies:   1,
	}

	got := GateAccess(types.GateRequest{
		SenderID: "sender-1",
		ChatID:   "chat-1",
		ChatType: types.ChatTypePrivate,
	}, &access, 100)

	if got != (types.GateDecision{Action: "pair", Code: "abc123", IsResend: true}) {
		t.Fatalf("GateAccess() = %#v, want resend pair", got)
	}
	if access.Pending["abc123"].Replies != 2 {
		t.Fatalf("pending replies = %d, want 2", access.Pending["abc123"].Replies)
	}
}

func TestPairingDropAfterMaxPairRepliesExceeded(t *testing.T) {
	access := DefaultAccessState()
	access.Pending["abc123"] = types.PendingEntry{
		SenderID:  "sender-1",
		ChatID:    "chat-1",
		CreatedAt: 10,
		ExpiresAt: 1000,
		Replies:   MaxPairReplies,
	}

	got := GateAccess(types.GateRequest{
		SenderID: "sender-1",
		ChatID:   "chat-1",
		ChatType: types.ChatTypePrivate,
	}, &access, 100)

	if got != (types.GateDecision{Action: "drop"}) {
		t.Fatalf("GateAccess() = %#v, want drop", got)
	}
}

func TestPairingDropWhenMaxPendingCodesReached(t *testing.T) {
	access := DefaultAccessState()
	access.Pending["code-1"] = types.PendingEntry{SenderID: "sender-1", ChatID: "chat-1", ExpiresAt: 1000, Replies: 1}
	access.Pending["code-2"] = types.PendingEntry{SenderID: "sender-2", ChatID: "chat-2", ExpiresAt: 1000, Replies: 1}
	access.Pending["code-3"] = types.PendingEntry{SenderID: "sender-3", ChatID: "chat-3", ExpiresAt: 1000, Replies: 1}

	got := GateAccess(types.GateRequest{
		SenderID: "sender-4",
		ChatID:   "chat-4",
		ChatType: types.ChatTypePrivate,
	}, &access, 100)

	if got != (types.GateDecision{Action: "drop"}) {
		t.Fatalf("GateAccess() = %#v, want drop", got)
	}
}

func TestGateAccessGroupRequireMention(t *testing.T) {
	access := DefaultAccessState()
	access.Groups["group-1"] = types.GroupPolicy{RequireMention: true}

	deliver := GateAccess(types.GateRequest{
		SenderID:  "sender-1",
		ChatID:    "group-1",
		ChatType:  types.ChatTypeGroup,
		Mentioned: true,
	}, &access, 100)
	if deliver != (types.GateDecision{Action: "deliver"}) {
		t.Fatalf("GateAccess() mentioned = %#v, want deliver", deliver)
	}

	drop := GateAccess(types.GateRequest{
		SenderID:  "sender-1",
		ChatID:    "group-1",
		ChatType:  types.ChatTypeGroup,
		Mentioned: false,
	}, &access, 100)
	if drop != (types.GateDecision{Action: "drop"}) {
		t.Fatalf("GateAccess() not mentioned = %#v, want drop", drop)
	}
}

func TestGateAccessGroupAllowFromRestriction(t *testing.T) {
	access := DefaultAccessState()
	access.Groups["group-1"] = types.GroupPolicy{
		RequireMention: false,
		AllowFrom:      []string{"sender-1"},
	}

	deliver := GateAccess(types.GateRequest{
		SenderID: "sender-1",
		ChatID:   "group-1",
		ChatType: types.ChatTypeSupergroup,
	}, &access, 100)
	if deliver != (types.GateDecision{Action: "deliver"}) {
		t.Fatalf("GateAccess() allowed sender = %#v, want deliver", deliver)
	}

	drop := GateAccess(types.GateRequest{
		SenderID: "sender-2",
		ChatID:   "group-1",
		ChatType: types.ChatTypeSupergroup,
	}, &access, 100)
	if drop != (types.GateDecision{Action: "drop"}) {
		t.Fatalf("GateAccess() blocked sender = %#v, want drop", drop)
	}
}

func TestGateAccessUnknownChatTypeDrops(t *testing.T) {
	access := DefaultAccessState()

	got := GateAccess(types.GateRequest{
		SenderID: "sender-1",
		ChatID:   "chat-1",
		ChatType: types.ChatTypeUnknown,
	}, &access, 100)

	if got != (types.GateDecision{Action: "drop"}) {
		t.Fatalf("GateAccess() = %#v, want drop", got)
	}
}

func TestPruneExpiredPendingRemovesExpiredEntries(t *testing.T) {
	access := DefaultAccessState()
	access.Pending["expired"] = types.PendingEntry{
		SenderID:  "sender-1",
		ChatID:    "chat-1",
		CreatedAt: 10,
		ExpiresAt: 99,
		Replies:   1,
	}
	access.Pending["active"] = types.PendingEntry{
		SenderID:  "sender-2",
		ChatID:    "chat-2",
		CreatedAt: 10,
		ExpiresAt: 100,
		Replies:   1,
	}

	changed := PruneExpiredPending(&access, 100)
	if !changed {
		t.Fatal("PruneExpiredPending() = false, want true")
	}
	if _, ok := access.Pending["expired"]; ok {
		t.Fatal("expired pending entry still exists")
	}
	if _, ok := access.Pending["active"]; !ok {
		t.Fatal("active pending entry was removed")
	}
}
