package core

import (
	"testing"
	"time"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

func TestInboxQueueBuildReceiptID(t *testing.T) {
	t.Parallel()

	got := BuildReceiptID("12345", "67890", "2026-03-31T12:34:56.789Z")
	want := "20260331T123456789Z-chat12345-msg67890"

	if got != want {
		t.Fatalf("BuildReceiptID() = %q, want %q", got, want)
	}
}

func TestInboxQueueToQueueReceipt(t *testing.T) {
	t.Parallel()

	handle := "@alice"
	imagePath := "/tmp/image.jpg"
	mime := "image/jpeg"
	name := "photo.jpg"
	size := int64(1234)

	message := types.InboundEnvelope{
		Source:       "telegram",
		ChatID:       "chat-1",
		MessageID:    "msg-1",
		SenderID:     "user-1",
		SenderHandle: &handle,
		ChatType:     types.ChatTypePrivate,
		Text:         "hello",
		Mentioned:    true,
		ReceivedAt:   "2026-03-31T12:34:56.789Z",
		ImagePath:    &imagePath,
		Attachment: &types.AttachmentMeta{
			Kind:   "image",
			FileID: "file-1",
			Size:   &size,
			Mime:   &mime,
			Name:   &name,
		},
	}

	got := ToQueueReceipt(message)

	if got.Status != types.QueueStatusPending {
		t.Fatalf("ToQueueReceipt().Status = %q, want %q", got.Status, types.QueueStatusPending)
	}
	if got.Lease != nil {
		t.Fatalf("ToQueueReceipt().Lease = %#v, want nil", got.Lease)
	}
	if got.ReceiptID != BuildReceiptID(message.ChatID, message.MessageID, message.ReceivedAt) {
		t.Fatalf("ToQueueReceipt().ReceiptID = %q, want derived receipt ID", got.ReceiptID)
	}
	if got.Source != message.Source ||
		got.ChatID != message.ChatID ||
		got.MessageID != message.MessageID ||
		got.Sender.ID != message.SenderID ||
		got.Sender.Handle == nil ||
		*got.Sender.Handle != handle ||
		got.ChatType != message.ChatType ||
		got.ReceivedAt != message.ReceivedAt ||
		got.Text != message.Text ||
		got.ImagePath == nil ||
		*got.ImagePath != imagePath {
		t.Fatalf("ToQueueReceipt() mapped fields incorrectly: %#v", got)
	}
	if got.Attachment == nil {
		t.Fatal("ToQueueReceipt().Attachment = nil, want non-nil")
	}
	if got.Attachment.Kind != message.Attachment.Kind ||
		got.Attachment.FileID != message.Attachment.FileID ||
		got.Attachment.Size == nil ||
		*got.Attachment.Size != size ||
		got.Attachment.Mime == nil ||
		*got.Attachment.Mime != mime ||
		got.Attachment.Name == nil ||
		*got.Attachment.Name != name {
		t.Fatalf("ToQueueReceipt().Attachment = %#v, want mapped attachment", got.Attachment)
	}
}

func TestInboxQueueCreateLease(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 3, 31, 21, 0, 0, 123456789, time.FixedZone("JST", 9*60*60))
	got := CreateLease("host-1", 45, now)

	if got.HostSessionID != "host-1" {
		t.Fatalf("CreateLease().HostSessionID = %q, want %q", got.HostSessionID, "host-1")
	}

	claimedAt, err := time.Parse(time.RFC3339Nano, got.ClaimedAt)
	if err != nil {
		t.Fatalf("time.Parse(claimedAt) error = %v", err)
	}
	expiresAt, err := time.Parse(time.RFC3339Nano, got.ExpiresAt)
	if err != nil {
		t.Fatalf("time.Parse(expiresAt) error = %v", err)
	}

	wantClaimedAt := now.UTC()
	if !claimedAt.Equal(wantClaimedAt) {
		t.Fatalf("CreateLease().ClaimedAt = %q, want %q", got.ClaimedAt, wantClaimedAt.Format(time.RFC3339Nano))
	}

	if expiresAt.Sub(claimedAt) != 45*time.Second {
		t.Fatalf("CreateLease() lease duration = %v, want %v", expiresAt.Sub(claimedAt), 45*time.Second)
	}
}
