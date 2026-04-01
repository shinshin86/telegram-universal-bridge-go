package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/core"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/telegram"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

type rpcTestResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func TestInitialize(t *testing.T) {
	output := runSingleRequest(t, nil, newTestBridgePaths(t), `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	resp := decodeRPCResponse(t, output)

	if resp.Error != nil {
		t.Fatalf("resp.Error = %#v, want nil", resp.Error)
	}

	var result map[string]any
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("json.Unmarshal(result) error = %v", err)
	}

	if result["protocolVersion"] != mcpProtocol {
		t.Fatalf("protocolVersion = %v, want %s", result["protocolVersion"], mcpProtocol)
	}

	capabilities := result["capabilities"].(map[string]any)
	tools := capabilities["tools"].(map[string]any)
	if len(tools) != 0 {
		t.Fatalf("tools = %#v, want empty object", tools)
	}
}

func TestToolsList(t *testing.T) {
	output := runSingleRequest(t, nil, newTestBridgePaths(t), `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`)
	resp := decodeRPCResponse(t, output)

	var result struct {
		Tools []toolEntry `json:"tools"`
	}
	if err := json.Unmarshal(resp.Result, &result); err != nil {
		t.Fatalf("json.Unmarshal(result) error = %v", err)
	}

	if len(result.Tools) != 7 {
		t.Fatalf("len(tools) = %d, want 7", len(result.Tools))
	}
}

func TestPollInbox(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareMCPDirs(t, paths)

	receipt := testReceipt("r1", types.QueueStatusPending)
	writeReceiptFile(t, filepath.Join(paths.PendingDir, receipt.ReceiptID+".json"), receipt)

	output := runSingleRequest(t, nil, paths, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"poll_inbox","arguments":{"limit":10}}}`)
	resp := decodeRPCResponse(t, output)
	result := decodeToolResult(t, resp.Result)

	var receipts []types.QueueReceipt
	if err := json.Unmarshal([]byte(result.Content[0].Text), &receipts); err != nil {
		t.Fatalf("json.Unmarshal(tool text) error = %v", err)
	}

	if len(receipts) != 1 {
		t.Fatalf("len(receipts) = %d, want 1", len(receipts))
	}
	if receipts[0].ReceiptID != receipt.ReceiptID {
		t.Fatalf("ReceiptID = %q, want %q", receipts[0].ReceiptID, receipt.ReceiptID)
	}
}

func TestPollInboxClaim(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareMCPDirs(t, paths)

	receipt := testReceipt("r2", types.QueueStatusPending)
	writeReceiptFile(t, filepath.Join(paths.PendingDir, receipt.ReceiptID+".json"), receipt)

	output := runSingleRequest(t, nil, paths, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"poll_inbox","arguments":{"claim":true,"host_session_id":"host-1","lease_seconds":300}}}`)
	resp := decodeRPCResponse(t, output)
	result := decodeToolResult(t, resp.Result)

	var receipts []types.QueueReceipt
	if err := json.Unmarshal([]byte(result.Content[0].Text), &receipts); err != nil {
		t.Fatalf("json.Unmarshal(tool text) error = %v", err)
	}

	if len(receipts) != 1 {
		t.Fatalf("len(receipts) = %d, want 1", len(receipts))
	}
	if receipts[0].Status != types.QueueStatusClaimed {
		t.Fatalf("Status = %q, want %q", receipts[0].Status, types.QueueStatusClaimed)
	}
	if _, err := os.Stat(filepath.Join(paths.ClaimedDir, receipt.ReceiptID+".json")); err != nil {
		t.Fatalf("claimed receipt missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.PendingDir, receipt.ReceiptID+".json")); !os.IsNotExist(err) {
		t.Fatalf("pending receipt still exists, err = %v", err)
	}
}

func TestMarkProcessed(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareMCPDirs(t, paths)

	receipt := testReceipt("r3", types.QueueStatusClaimed)
	lease := core.CreateLease("host-1", 300, time.Now())
	receipt.Lease = &lease
	writeReceiptFile(t, filepath.Join(paths.ClaimedDir, receipt.ReceiptID+".json"), receipt)

	_ = runSingleRequest(t, nil, paths, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mark_processed","arguments":{"receipt_id":"r3","outcome":"ok"}}}`)

	if _, err := os.Stat(filepath.Join(paths.ClaimedDir, receipt.ReceiptID+".json")); !os.IsNotExist(err) {
		t.Fatalf("claimed receipt still exists, err = %v", err)
	}

	doneReceipt := readReceiptFile(t, filepath.Join(paths.DoneDir, receipt.ReceiptID+".json"))
	if doneReceipt.Status != types.QueueStatusDone {
		t.Fatalf("doneReceipt.Status = %q, want %q", doneReceipt.Status, types.QueueStatusDone)
	}
}

func TestMarkProcessedRejectsPathTraversal(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareMCPDirs(t, paths)

	output := runSingleRequest(t, nil, paths, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"mark_processed","arguments":{"receipt_id":"../r3","outcome":"ok"}}}`)
	resp := decodeRPCResponse(t, output)
	result := decodeToolResult(t, resp.Result)

	if !result.IsError {
		t.Fatal("result.IsError = false, want true")
	}
	if result.Content[0].Text != "invalid receipt_id" {
		t.Fatalf("error message = %q, want invalid receipt_id", result.Content[0].Text)
	}
}

func TestReply(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareMCPDirs(t, paths)

	var callCount int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sendMessage" {
			t.Fatalf("path = %s, want /sendMessage", r.URL.Path)
		}

		callCount++
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("json decode error = %v", err)
		}
		if body["chat_id"] != float64(12345) {
			t.Fatalf("chat_id = %v, want 12345", body["chat_id"])
		}
		if body["text"] != "hello from mcp" {
			t.Fatalf("text = %v, want hello from mcp", body["text"])
		}

		_ = json.NewEncoder(w).Encode(telegram.APIResponse[telegram.Message]{
			Ok: true,
			Result: telegram.Message{
				MessageID: 42,
				Chat:      telegram.Chat{ID: 12345, Type: "private"},
			},
		})
	}))
	defer server.Close()

	client := newTelegramClientForServer(t, server.URL)
	output := runSingleRequest(t, client, paths, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"reply","arguments":{"chat_id":"12345","text":"hello from mcp"}}}`)
	resp := decodeRPCResponse(t, output)
	result := decodeToolResult(t, resp.Result)

	if callCount != 1 {
		t.Fatalf("sendMessage call count = %d, want 1", callCount)
	}

	var payload map[string][]int
	if err := json.Unmarshal([]byte(result.Content[0].Text), &payload); err != nil {
		t.Fatalf("json.Unmarshal(tool text) error = %v", err)
	}
	if !reflect.DeepEqual(payload["message_ids"], []int{42}) {
		t.Fatalf("message_ids = %#v, want %#v", payload["message_ids"], []int{42})
	}
}

func TestGetBridgeStatus(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareMCPDirs(t, paths)

	writeReceiptFile(t, filepath.Join(paths.PendingDir, "p1.json"), testReceipt("p1", types.QueueStatusPending))
	writeReceiptFile(t, filepath.Join(paths.ClaimedDir, "c1.json"), testReceipt("c1", types.QueueStatusClaimed))
	writeReceiptFile(t, filepath.Join(paths.DoneDir, "d1.json"), testReceipt("d1", types.QueueStatusDone))

	if err := core.WriteAccessState(paths.AccessFile, core.DefaultAccessState()); err != nil {
		t.Fatalf("WriteAccessState() error = %v", err)
	}

	output := runSingleRequest(t, nil, paths, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_bridge_status","arguments":{}}}`)
	resp := decodeRPCResponse(t, output)
	result := decodeToolResult(t, resp.Result)

	var payload struct {
		Queue map[string]int `json:"queue"`
	}
	if err := json.Unmarshal([]byte(result.Content[0].Text), &payload); err != nil {
		t.Fatalf("json.Unmarshal(tool text) error = %v", err)
	}

	if payload.Queue["pending"] != 1 || payload.Queue["claimed"] != 1 || payload.Queue["done"] != 1 {
		t.Fatalf("queue counts = %#v, want 1/1/1", payload.Queue)
	}
}

func TestUnknownMethod(t *testing.T) {
	output := runSingleRequest(t, nil, newTestBridgePaths(t), `{"jsonrpc":"2.0","id":1,"method":"unknown","params":{}}`)
	resp := decodeRPCResponse(t, output)

	if resp.Error == nil {
		t.Fatal("resp.Error = nil, want non-nil")
	}
	if resp.Error.Code != -32601 {
		t.Fatalf("resp.Error.Code = %d, want -32601", resp.Error.Code)
	}
}

func TestNotification(t *testing.T) {
	paths := newTestBridgePaths(t)
	stdin := bytes.NewBufferString(`{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}` + "\n")
	stdout := &bytes.Buffer{}
	server := NewServer(nil, paths, stdin, stdout)

	if err := server.Serve(context.Background()); err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
}

func runSingleRequest(t *testing.T, client *telegram.Client, paths core.BridgePaths, requestLine string) string {
	t.Helper()

	stdinReader, stdinWriter := io.Pipe()
	stdout := &bytes.Buffer{}
	server := NewServer(client, paths, stdinReader, stdout)

	done := make(chan error, 1)
	go func() {
		_, err := io.WriteString(stdinWriter, requestLine+"\n")
		if closeErr := stdinWriter.Close(); err == nil {
			err = closeErr
		}
		done <- err
	}()

	if err := server.Serve(context.Background()); err != nil {
		t.Fatalf("Serve() error = %v", err)
	}
	if err := <-done; err != nil {
		t.Fatalf("stdin write error = %v", err)
	}

	return strings.TrimSpace(stdout.String())
}

func decodeRPCResponse(t *testing.T, output string) rpcTestResponse {
	t.Helper()

	var resp rpcTestResponse
	if err := json.Unmarshal([]byte(output), &resp); err != nil {
		t.Fatalf("json.Unmarshal(response) error = %v", err)
	}
	return resp
}

func decodeToolResult(t *testing.T, raw json.RawMessage) toolResult {
	t.Helper()

	var result toolResult
	if err := json.Unmarshal(raw, &result); err != nil {
		t.Fatalf("json.Unmarshal(toolResult) error = %v", err)
	}
	return result
}

func newTestBridgePaths(t *testing.T) core.BridgePaths {
	t.Helper()

	stateDir := t.TempDir()
	inboxDir := filepath.Join(stateDir, "inbox")

	return core.BridgePaths{
		StateDir:     stateDir,
		AccessFile:   filepath.Join(stateDir, "access.json"),
		DownloadsDir: filepath.Join(stateDir, "downloads"),
		InboxDir:     inboxDir,
		PendingDir:   filepath.Join(inboxDir, "pending"),
		ClaimedDir:   filepath.Join(inboxDir, "claimed"),
		DoneDir:      filepath.Join(inboxDir, "done"),
	}
}

func prepareMCPDirs(t *testing.T, paths core.BridgePaths) {
	t.Helper()

	for _, dir := range []string{paths.PendingDir, paths.ClaimedDir, paths.DoneDir, paths.DownloadsDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("os.MkdirAll(%q) error = %v", dir, err)
		}
	}
}

func testReceipt(id string, status types.QueueStatus) types.QueueReceipt {
	return types.QueueReceipt{
		ReceiptID:  id,
		Source:     "telegram",
		ChatID:     "100",
		MessageID:  "200",
		ChatType:   types.ChatTypePrivate,
		ReceivedAt: "2026-04-01T00:00:00Z",
		Text:       "hello",
		Status:     status,
	}
}

func writeReceiptFile(t *testing.T, path string, receipt types.QueueReceipt) {
	t.Helper()

	data, err := json.MarshalIndent(receipt, "", "  ")
	if err != nil {
		t.Fatalf("json.MarshalIndent() error = %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v", path, err)
	}
}

func readReceiptFile(t *testing.T, path string) types.QueueReceipt {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v", path, err)
	}

	var receipt types.QueueReceipt
	if err := json.Unmarshal(data, &receipt); err != nil {
		t.Fatalf("json.Unmarshal(%q) error = %v", path, err)
	}
	return receipt
}

func newTelegramClientForServer(t *testing.T, serverURL string) *telegram.Client {
	t.Helper()

	return telegram.NewClientWithBaseURL("test-token", serverURL, serverURL+"/file")
}
