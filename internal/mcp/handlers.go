package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/core"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/telegram"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

const (
	defaultPollLimit      = 10
	defaultLeaseSeconds   = 300
	defaultTextChunkLimit = 4096
)

func (s *Server) handleToolCall(ctx context.Context, name string, args json.RawMessage) *toolResult {
	switch name {
	case "poll_inbox":
		return s.handlePollInbox(args)
	case "mark_processed":
		return s.handleMarkProcessed(args)
	case "reply":
		return s.handleReply(ctx, args)
	case "edit_message":
		return s.handleEditMessage(ctx, args)
	case "react":
		return s.handleReact(ctx, args)
	case "download_attachment":
		return s.handleDownloadAttachment(ctx, args)
	case "get_bridge_status":
		return s.handleGetBridgeStatus()
	default:
		return errorToolResult("unknown tool: %s", name)
	}
}

func (s *Server) handlePollInbox(args json.RawMessage) *toolResult {
	var input struct {
		Limit         int    `json:"limit"`
		Claim         bool   `json:"claim"`
		HostSessionID string `json:"host_session_id"`
		LeaseSeconds  int    `json:"lease_seconds"`
	}
	if err := unmarshalArgs(args, &input); err != nil {
		return errorToolResult("invalid poll_inbox args: %v", err)
	}

	if input.Limit == 0 {
		input.Limit = defaultPollLimit
	}
	if input.Limit < 1 {
		return errorToolResult("limit must be >= 1")
	}
	if input.LeaseSeconds == 0 {
		input.LeaseSeconds = defaultLeaseSeconds
	}
	if input.LeaseSeconds < 1 {
		return errorToolResult("lease_seconds must be >= 1")
	}
	if input.Claim && input.HostSessionID == "" {
		return errorToolResult("host_session_id is required when claim is true")
	}

	entries, err := os.ReadDir(s.paths.PendingDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return jsonToolResult([]types.QueueReceipt{})
		}
		return errorToolResult("read pending inbox: %v", err)
	}

	if input.Claim {
		if err := os.MkdirAll(s.paths.ClaimedDir, 0o755); err != nil {
			return errorToolResult("create claimed dir: %v", err)
		}
	}

	receipts := make([]types.QueueReceipt, 0, input.Limit)
	for _, entry := range entries {
		if len(receipts) >= input.Limit {
			break
		}
		if entry.IsDir() {
			continue
		}

		pendingPath := filepath.Join(s.paths.PendingDir, entry.Name())
		receipt, err := readQueueReceipt(pendingPath)
		if err != nil {
			return errorToolResult("read pending receipt %s: %v", entry.Name(), err)
		}

		if input.Claim {
			receipt.Status = types.QueueStatusClaimed
			lease := core.CreateLease(input.HostSessionID, input.LeaseSeconds, time.Now())
			receipt.Lease = &lease

			claimedPath := filepath.Join(s.paths.ClaimedDir, entry.Name())
			if err := writeJSONFile(claimedPath, receipt); err != nil {
				return errorToolResult("write claimed receipt %s: %v", entry.Name(), err)
			}
			if err := os.Remove(pendingPath); err != nil {
				return errorToolResult("remove pending receipt %s: %v", entry.Name(), err)
			}
		}

		receipts = append(receipts, receipt)
	}

	return jsonToolResult(receipts)
}

func (s *Server) handleMarkProcessed(args json.RawMessage) *toolResult {
	var input struct {
		ReceiptID string `json:"receipt_id"`
		Outcome   string `json:"outcome"`
	}
	if err := unmarshalArgs(args, &input); err != nil {
		return errorToolResult("invalid mark_processed args: %v", err)
	}
	if input.ReceiptID == "" {
		return errorToolResult("receipt_id is required")
	}
	if input.Outcome == "" {
		return errorToolResult("outcome is required")
	}

	sanitized := filepath.Base(input.ReceiptID)
	if sanitized != input.ReceiptID || sanitized == "." || sanitized == ".." {
		return errorToolResult("invalid receipt_id")
	}

	claimedPath := filepath.Join(s.paths.ClaimedDir, sanitized+".json")
	data, err := os.ReadFile(claimedPath)
	if err != nil {
		return errorToolResult("read claimed receipt: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil {
		return errorToolResult("decode claimed receipt: %v", err)
	}
	payload["status"] = string(types.QueueStatusDone)
	payload["lease"] = nil
	payload["outcome"] = input.Outcome

	if err := os.MkdirAll(s.paths.DoneDir, 0o755); err != nil {
		return errorToolResult("create done dir: %v", err)
	}

	donePath := filepath.Join(s.paths.DoneDir, sanitized+".json")
	if err := writeJSONFile(donePath, payload); err != nil {
		return errorToolResult("write done receipt: %v", err)
	}
	if err := os.Remove(claimedPath); err != nil {
		return errorToolResult("remove claimed receipt: %v", err)
	}

	return jsonToolResult(map[string]any{
		"receipt_id": sanitized,
		"status":     types.QueueStatusDone,
		"outcome":    input.Outcome,
	})
}

func (s *Server) handleReply(ctx context.Context, args json.RawMessage) *toolResult {
	var input struct {
		ChatID  string   `json:"chat_id"`
		Text    string   `json:"text"`
		ReplyTo string   `json:"reply_to"`
		Files   []string `json:"files"`
		Format  string   `json:"format"`
	}
	if err := unmarshalArgs(args, &input); err != nil {
		return errorToolResult("invalid reply args: %v", err)
	}
	if input.ChatID == "" {
		return errorToolResult("chat_id is required")
	}
	if input.Text == "" {
		return errorToolResult("text is required")
	}
	if len(input.Files) > 0 {
		return errorToolResult("reply files are not supported by the current telegram client")
	}
	if s.client == nil {
		return errorToolResult("telegram client is not configured")
	}

	chatID, err := strconv.ParseInt(input.ChatID, 10, 64)
	if err != nil {
		return errorToolResult("invalid chat_id: %v", err)
	}

	replyToID := 0
	if input.ReplyTo != "" {
		replyToID, err = strconv.Atoi(input.ReplyTo)
		if err != nil {
			return errorToolResult("invalid reply_to: %v", err)
		}
	}

	parseMode, err := parseModeFromFormat(input.Format)
	if err != nil {
		return errorToolResult("%v", err)
	}

	access, err := core.ReadAccessState(s.paths.AccessFile)
	if err != nil {
		return errorToolResult("read access.json: %v", err)
	}

	limit := defaultTextChunkLimit
	if access.TextChunkLimit != nil {
		limit = *access.TextChunkLimit
	}
	mode := types.ChunkModeLength
	if access.ChunkMode != nil {
		mode = *access.ChunkMode
	}

	chunks, err := core.ChunkText(input.Text, limit, mode)
	if err != nil {
		return errorToolResult("chunk reply text: %v", err)
	}

	messageIDs := make([]int, 0, len(chunks))
	for idx, chunk := range chunks {
		opts := &telegram.SendMessageOpts{ParseMode: parseMode}
		if idx == 0 && replyToID != 0 {
			opts.ReplyToMessageID = replyToID
		}

		message, err := s.client.SendMessage(ctx, chatID, chunk, opts)
		if err != nil {
			return errorToolResult("send telegram message: %v", err)
		}
		messageIDs = append(messageIDs, message.MessageID)
	}

	return jsonToolResult(map[string]any{
		"message_ids": messageIDs,
	})
}

func (s *Server) handleEditMessage(ctx context.Context, args json.RawMessage) *toolResult {
	var input struct {
		ChatID    string `json:"chat_id"`
		MessageID string `json:"message_id"`
		Text      string `json:"text"`
		Format    string `json:"format"`
	}
	if err := unmarshalArgs(args, &input); err != nil {
		return errorToolResult("invalid edit_message args: %v", err)
	}
	if input.ChatID == "" || input.MessageID == "" || input.Text == "" {
		return errorToolResult("chat_id, message_id, and text are required")
	}
	if s.client == nil {
		return errorToolResult("telegram client is not configured")
	}

	chatID, err := strconv.ParseInt(input.ChatID, 10, 64)
	if err != nil {
		return errorToolResult("invalid chat_id: %v", err)
	}
	messageID, err := strconv.Atoi(input.MessageID)
	if err != nil {
		return errorToolResult("invalid message_id: %v", err)
	}
	parseMode, err := parseModeFromFormat(input.Format)
	if err != nil {
		return errorToolResult("%v", err)
	}

	if err := s.client.EditMessage(ctx, chatID, messageID, input.Text, &telegram.SendMessageOpts{
		ParseMode: parseMode,
	}); err != nil {
		return errorToolResult("edit telegram message: %v", err)
	}

	return jsonToolResult(map[string]any{
		"ok": true,
	})
}

func (s *Server) handleReact(ctx context.Context, args json.RawMessage) *toolResult {
	var input struct {
		ChatID    string `json:"chat_id"`
		MessageID string `json:"message_id"`
		Emoji     string `json:"emoji"`
	}
	if err := unmarshalArgs(args, &input); err != nil {
		return errorToolResult("invalid react args: %v", err)
	}
	if input.ChatID == "" || input.MessageID == "" || input.Emoji == "" {
		return errorToolResult("chat_id, message_id, and emoji are required")
	}
	if s.client == nil {
		return errorToolResult("telegram client is not configured")
	}

	chatID, err := strconv.ParseInt(input.ChatID, 10, 64)
	if err != nil {
		return errorToolResult("invalid chat_id: %v", err)
	}
	messageID, err := strconv.Atoi(input.MessageID)
	if err != nil {
		return errorToolResult("invalid message_id: %v", err)
	}

	if err := s.client.SetReaction(ctx, chatID, messageID, input.Emoji); err != nil {
		return errorToolResult("set telegram reaction: %v", err)
	}

	return jsonToolResult(map[string]any{
		"ok": true,
	})
}

func (s *Server) handleDownloadAttachment(ctx context.Context, args json.RawMessage) *toolResult {
	var input struct {
		FileID string `json:"file_id"`
	}
	if err := unmarshalArgs(args, &input); err != nil {
		return errorToolResult("invalid download_attachment args: %v", err)
	}
	if input.FileID == "" {
		return errorToolResult("file_id is required")
	}
	if s.client == nil {
		return errorToolResult("telegram client is not configured")
	}

	file, err := s.client.GetFile(ctx, input.FileID)
	if err != nil {
		return errorToolResult("get telegram file: %v", err)
	}
	data, err := s.client.DownloadFile(ctx, file.FilePath)
	if err != nil {
		return errorToolResult("download telegram file: %v", err)
	}

	if err := os.MkdirAll(s.paths.DownloadsDir, 0o755); err != nil {
		return errorToolResult("create downloads dir: %v", err)
	}

	baseName := core.SanitizeUserControlledName(filepath.Base(file.FilePath))
	if baseName == "" || baseName == "." {
		baseName = core.SanitizeUserControlledName(input.FileID)
	}
	if baseName == "" || baseName == "." {
		baseName = "downloaded-file"
	}

	savedPath := filepath.Join(s.paths.DownloadsDir, baseName)
	if err := os.WriteFile(savedPath, data, 0o644); err != nil {
		return errorToolResult("write downloaded file: %v", err)
	}

	return jsonToolResult(map[string]any{
		"path": savedPath,
	})
}

func (s *Server) handleGetBridgeStatus() *toolResult {
	access, err := core.ReadAccessState(s.paths.AccessFile)
	if err != nil {
		return errorToolResult("read access.json: %v", err)
	}

	pendingCount, err := countFiles(s.paths.PendingDir)
	if err != nil {
		return errorToolResult("count pending receipts: %v", err)
	}
	claimedCount, err := countFiles(s.paths.ClaimedDir)
	if err != nil {
		return errorToolResult("count claimed receipts: %v", err)
	}
	doneCount, err := countFiles(s.paths.DoneDir)
	if err != nil {
		return errorToolResult("count done receipts: %v", err)
	}

	return jsonToolResult(map[string]any{
		"queue": map[string]any{
			"pending": pendingCount,
			"claimed": claimedCount,
			"done":    doneCount,
		},
		"access": access,
	})
}

func unmarshalArgs(raw json.RawMessage, target any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, target)
}

func readQueueReceipt(path string) (types.QueueReceipt, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return types.QueueReceipt{}, err
	}

	var receipt types.QueueReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		return types.QueueReceipt{}, err
	}

	return receipt, nil
}

func writeJSONFile(path string, value any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o644)
}

func countFiles(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, err
	}

	count := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			count++
		}
	}
	return count, nil
}

func parseModeFromFormat(format string) (string, error) {
	switch format {
	case "", "text":
		return "", nil
	case "markdownv2":
		return "MarkdownV2", nil
	default:
		return "", fmt.Errorf("unsupported format: %s", format)
	}
}

func jsonToolResult(value any) *toolResult {
	data, err := json.Marshal(value)
	if err != nil {
		return errorToolResult("marshal tool result: %v", err)
	}
	return &toolResult{
		Content: []contentBlock{
			{
				Type: "text",
				Text: string(data),
			},
		},
	}
}

func errorToolResult(format string, args ...any) *toolResult {
	return &toolResult{
		IsError: true,
		Content: []contentBlock{
			{
				Type: "text",
				Text: fmt.Sprintf(format, args...),
			},
		},
	}
}
