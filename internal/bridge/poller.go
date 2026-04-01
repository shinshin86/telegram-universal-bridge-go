package bridge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/core"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/telegram"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

type Poller struct {
	client *telegram.Client
	paths  core.BridgePaths
	offset int
	stopCh chan struct{}
}

func NewPoller(client *telegram.Client, paths core.BridgePaths) *Poller {
	return &Poller{
		client: client,
		paths:  paths,
		stopCh: make(chan struct{}),
	}
}

func (p *Poller) Start(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-p.stopCh:
			return nil
		default:
		}

		if err := p.revertExpiredLeases(); err != nil {
			log.Printf("bridge poller: revert expired leases failed: %v", err)
		}

		updates, err := p.client.GetUpdates(ctx, p.offset, 30)
		if err != nil {
			log.Printf("bridge poller: getUpdates failed: %v", err)
			if !waitForStopOrTimeout(ctx, p.stopCh, 5*time.Second) {
				return nil
			}
			continue
		}

		for _, update := range updates {
			if err := p.processUpdate(ctx, update); err != nil {
				log.Printf("bridge poller: process update %d failed: %v", update.UpdateID, err)
				break
			}
			p.offset = update.UpdateID + 1
		}
	}
}

func (p *Poller) Stop() {
	select {
	case <-p.stopCh:
		return
	default:
		close(p.stopCh)
	}
}

func (p *Poller) processUpdate(ctx context.Context, update telegram.Update) error {
	if update.Message == nil {
		return nil
	}

	now := time.Now().UTC()
	msg := update.Message

	senderID := "0"
	var senderHandle *string
	if msg.From != nil {
		senderID = fmt.Sprintf("%d", msg.From.ID)
		if msg.From.Username != "" {
			username := msg.From.Username
			senderHandle = &username
		}
	}

	envelope := types.InboundEnvelope{
		Source:       "telegram",
		ChatID:       fmt.Sprintf("%d", msg.Chat.ID),
		MessageID:    fmt.Sprintf("%d", msg.MessageID),
		SenderID:     senderID,
		SenderHandle: senderHandle,
		ChatType:     convertChatType(msg.Chat.Type),
		Text:         msg.Text,
		ReceivedAt:   now.Format(time.RFC3339),
		Attachment:   buildAttachment(msg),
	}

	access, err := core.ReadAccessState(p.paths.AccessFile)
	if err != nil {
		return err
	}

	accessChanged := core.PruneExpiredPending(&access, now.UnixMilli())

	if access.MentionPatterns != nil {
		mentioned, err := matchesMention(*access.MentionPatterns, msg.Text)
		if err != nil {
			return err
		}
		envelope.Mentioned = mentioned
	}

	if accessChanged {
		if err := core.WriteAccessState(p.paths.AccessFile, access); err != nil {
			return err
		}
	}

	decision := core.GateAccess(types.GateRequest{
		SenderID:  envelope.SenderID,
		ChatID:    envelope.ChatID,
		ChatType:  envelope.ChatType,
		Mentioned: envelope.Mentioned,
	}, &access, now.UnixMilli())

	switch decision.Action {
	case "deliver":
		if err := p.saveReceipt(core.ToQueueReceipt(envelope)); err != nil {
			return err
		}
	case "pair":
		text := "Pairing code: " + decision.Code
		if decision.IsResend {
			text = "Your code: " + decision.Code
		}
		if _, err := p.client.SendMessage(ctx, msg.Chat.ID, text, nil); err != nil {
			return err
		}
		if err := core.WriteAccessState(p.paths.AccessFile, access); err != nil {
			return err
		}
	case "drop":
	default:
		return fmt.Errorf("unknown gate action: %s", decision.Action)
	}

	if decision.Action != "drop" && access.AckReaction != nil {
		if err := p.client.SetReaction(ctx, msg.Chat.ID, msg.MessageID, *access.AckReaction); err != nil {
			return err
		}
	}

	return nil
}

func (p *Poller) saveReceipt(receipt types.QueueReceipt) error {
	if err := os.MkdirAll(p.paths.PendingDir, 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filepath.Join(p.paths.PendingDir, receipt.ReceiptID+".json"), data, 0o644)
}

func (p *Poller) revertExpiredLeases() error {
	entries, err := os.ReadDir(p.paths.ClaimedDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}

	if err := os.MkdirAll(p.paths.PendingDir, 0o755); err != nil {
		return err
	}

	now := time.Now().UTC()
	var errs []error
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := p.revertIfExpired(entry, now); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", entry.Name(), err))
		}
	}

	return errors.Join(errs...)
}

func (p *Poller) revertIfExpired(entry os.DirEntry, now time.Time) error {
	claimedPath := filepath.Join(p.paths.ClaimedDir, entry.Name())
	data, err := os.ReadFile(claimedPath)
	if err != nil {
		return err
	}

	var receipt types.QueueReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return err
	}

	if receipt.Lease == nil {
		return nil
	}

	expiresAt, err := parseLeaseTime(receipt.Lease.ExpiresAt)
	if err != nil {
		return err
	}
	if expiresAt.After(now) {
		return nil
	}

	receipt.Status = types.QueueStatusPending
	receipt.Lease = nil

	updated, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		return err
	}

	if err := os.WriteFile(claimedPath, updated, 0o644); err != nil {
		return err
	}
	if err := os.Rename(claimedPath, filepath.Join(p.paths.PendingDir, entry.Name())); err != nil {
		return err
	}

	return nil
}

func convertChatType(t string) types.ChatType {
	switch t {
	case "private":
		return types.ChatTypePrivate
	case "group":
		return types.ChatTypeGroup
	case "supergroup":
		return types.ChatTypeSupergroup
	default:
		return types.ChatTypeUnknown
	}
}

func buildAttachment(msg *telegram.Message) *types.AttachmentMeta {
	if msg.Document != nil {
		size := msg.Document.FileSize

		attachment := &types.AttachmentMeta{
			Kind:   "document",
			FileID: msg.Document.FileID,
			Size:   &size,
		}
		if msg.Document.MimeType != "" {
			mime := msg.Document.MimeType
			attachment.Mime = &mime
		}
		if msg.Document.FileName != "" {
			name := msg.Document.FileName
			attachment.Name = &name
		}
		return attachment
	}

	if len(msg.Photo) == 0 {
		return nil
	}

	largest := msg.Photo[0]
	for _, photo := range msg.Photo[1:] {
		if photo.FileSize > largest.FileSize || (photo.FileSize == largest.FileSize && photo.Width*photo.Height > largest.Width*largest.Height) {
			largest = photo
		}
	}

	size := int64(largest.FileSize)
	return &types.AttachmentMeta{
		Kind:   "image",
		FileID: largest.FileID,
		Size:   &size,
	}
}

func matchesMention(patterns []string, text string) (bool, error) {
	for _, pattern := range patterns {
		matched, err := regexp.MatchString(pattern, text)
		if err != nil {
			return false, err
		}
		if matched {
			return true, nil
		}
	}

	return false, nil
}

func parseLeaseTime(value string) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed, nil
	}
	return time.Parse(time.RFC3339, value)
}

func waitForStopOrTimeout(ctx context.Context, stopCh <-chan struct{}, delay time.Duration) bool {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-stopCh:
		return false
	case <-timer.C:
		return true
	}
}
