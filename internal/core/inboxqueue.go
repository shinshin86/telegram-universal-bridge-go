package core

import (
	"fmt"
	"strings"
	"time"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

func BuildReceiptID(chatID, messageID, receivedAt string) string {
	iso := strings.NewReplacer("-", "", ":", "", ".", "").Replace(receivedAt)
	return fmt.Sprintf("%s-chat%s-msg%s", iso, chatID, messageID)
}

func ToQueueReceipt(message types.InboundEnvelope) types.QueueReceipt {
	return types.QueueReceipt{
		ReceiptID: BuildReceiptID(message.ChatID, message.MessageID, message.ReceivedAt),
		Source:    message.Source,
		ChatID:    message.ChatID,
		MessageID: message.MessageID,
		Sender: struct {
			ID     string  `json:"id"`
			Handle *string `json:"handle,omitempty"`
		}{
			ID:     message.SenderID,
			Handle: message.SenderHandle,
		},
		ChatType:   message.ChatType,
		ReceivedAt: message.ReceivedAt,
		Text:       message.Text,
		ImagePath:  message.ImagePath,
		Attachment: message.Attachment,
		Status:     types.QueueStatusPending,
		Lease:      nil,
	}
}

func CreateLease(hostSessionID string, leaseSeconds int, now time.Time) types.QueueLease {
	claimedAt := now.UTC()
	expiresAt := claimedAt.Add(time.Duration(leaseSeconds) * time.Second)

	return types.QueueLease{
		HostSessionID: hostSessionID,
		ClaimedAt:     claimedAt.Format(time.RFC3339Nano),
		ExpiresAt:     expiresAt.Format(time.RFC3339Nano),
	}
}
