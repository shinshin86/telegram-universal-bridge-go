package core

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

const (
	DefaultPairingTTLMs = 60 * 60 * 1000
	MaxPendingCodes     = 3
	MaxPairReplies      = 2
)

func GeneratePairingCode() string {
	buf := make([]byte, 3)
	if _, err := rand.Read(buf); err != nil {
		panic(fmt.Sprintf("crypto/rand read failed: %v", err))
	}

	return hex.EncodeToString(buf)
}

func CreatePendingEntry(senderID, chatID string, now int64) types.PendingEntry {
	return types.PendingEntry{
		SenderID:  senderID,
		ChatID:    chatID,
		CreatedAt: now,
		ExpiresAt: now + DefaultPairingTTLMs,
		Replies:   1,
	}
}

func PruneExpiredPending(access *types.AccessState, now int64) bool {
	changed := false
	for code, pending := range access.Pending {
		if pending.ExpiresAt < now {
			delete(access.Pending, code)
			changed = true
		}
	}

	return changed
}

func FindPendingCodeForSender(access *types.AccessState, senderID string) (string, *types.PendingEntry) {
	for code, pending := range access.Pending {
		if pending.SenderID == senderID {
			pendingCopy := pending
			return code, &pendingCopy
		}
	}

	return "", nil
}

func GateAccess(request types.GateRequest, access *types.AccessState, now int64) types.GateDecision {
	PruneExpiredPending(access, now)

	if access.DmPolicy == types.DmPolicyDisabled {
		return types.GateDecision{Action: "drop"}
	}

	if request.ChatType == types.ChatTypePrivate {
		if stringSliceIncludes(access.AllowFrom, request.SenderID) {
			return types.GateDecision{Action: "deliver"}
		}
		if access.DmPolicy == types.DmPolicyAllowlist {
			return types.GateDecision{Action: "drop"}
		}

		if code, pending := FindPendingCodeForSender(access, request.SenderID); pending != nil {
			replies := pending.Replies
			if replies == 0 {
				replies = 1
			}
			if replies >= MaxPairReplies {
				return types.GateDecision{Action: "drop"}
			}

			pending.Replies = replies + 1
			access.Pending[code] = *pending
			return types.GateDecision{Action: "pair", Code: code, IsResend: true}
		}

		if len(access.Pending) >= MaxPendingCodes {
			return types.GateDecision{Action: "drop"}
		}

		code := GeneratePairingCode()
		access.Pending[code] = CreatePendingEntry(request.SenderID, request.ChatID, now)
		return types.GateDecision{Action: "pair", Code: code, IsResend: false}
	}

	if request.ChatType == types.ChatTypeGroup || request.ChatType == types.ChatTypeSupergroup {
		policy, ok := access.Groups[request.ChatID]
		if !ok {
			return types.GateDecision{Action: "drop"}
		}
		if len(policy.AllowFrom) > 0 && !stringSliceIncludes(policy.AllowFrom, request.SenderID) {
			return types.GateDecision{Action: "drop"}
		}
		if policy.RequireMention && !request.Mentioned {
			return types.GateDecision{Action: "drop"}
		}
		return types.GateDecision{Action: "deliver"}
	}

	return types.GateDecision{Action: "drop"}
}

func stringSliceIncludes(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}

	return false
}
