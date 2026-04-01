package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/core"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/telegram"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/types"
)

type telegramCallRecorder struct {
	sendMessages []map[string]any
	reactions    []map[string]any
}

func TestProcessUpdate_Deliver(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareBridgeDirs(t, paths)

	ackReaction := "👍"
	access := core.DefaultAccessState()
	access.AllowFrom = []string{"42"}
	access.AckReaction = &ackReaction
	writeAccessState(t, paths, access)

	client, recorder := newTelegramMockClient(t)
	poller := NewPoller(client, paths)
	update := telegram.Update{
		UpdateID: 1,
		Message: &telegram.Message{
			MessageID: 100,
			From: &telegram.User{
				ID:       42,
				Username: "alice",
			},
			Chat: telegram.Chat{
				ID:   777,
				Type: "private",
			},
			Text: "hello",
		},
	}

	if err := poller.processUpdate(context.Background(), update); err != nil {
		t.Fatalf("processUpdate() error = %v", err)
	}

	entries, err := os.ReadDir(paths.PendingDir)
	if err != nil {
		t.Fatalf("os.ReadDir(%q) error = %v", paths.PendingDir, err)
	}
	if len(entries) != 1 {
		t.Fatalf("len(pending files) = %d, want 1", len(entries))
	}
	if len(recorder.sendMessages) != 0 {
		t.Fatalf("sendMessages = %#v, want none", recorder.sendMessages)
	}
	if len(recorder.reactions) != 1 {
		t.Fatalf("reactions = %#v, want 1 call", recorder.reactions)
	}

	receipt := readReceiptFile(t, filepath.Join(paths.PendingDir, entries[0].Name()))
	if receipt.Status != types.QueueStatusPending {
		t.Fatalf("receipt.Status = %q, want %q", receipt.Status, types.QueueStatusPending)
	}
	if receipt.ChatID != "777" || receipt.MessageID != "100" || receipt.Sender.ID != "42" {
		t.Fatalf("receipt = %#v, want mapped identifiers", receipt)
	}
	if receipt.Sender.Handle == nil || *receipt.Sender.Handle != "alice" {
		t.Fatalf("receipt.Sender.Handle = %#v, want alice", receipt.Sender.Handle)
	}
}

func TestProcessUpdate_Pair(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareBridgeDirs(t, paths)

	writeAccessState(t, paths, core.DefaultAccessState())

	client, recorder := newTelegramMockClient(t)
	poller := NewPoller(client, paths)
	update := telegram.Update{
		UpdateID: 1,
		Message: &telegram.Message{
			MessageID: 200,
			From: &telegram.User{
				ID: 99,
			},
			Chat: telegram.Chat{
				ID:   888,
				Type: "private",
			},
			Text: "pair me",
		},
	}

	if err := poller.processUpdate(context.Background(), update); err != nil {
		t.Fatalf("processUpdate() error = %v", err)
	}

	if len(recorder.sendMessages) != 1 {
		t.Fatalf("sendMessages = %#v, want 1 call", recorder.sendMessages)
	}
	text, _ := recorder.sendMessages[0]["text"].(string)
	if !strings.HasPrefix(text, "Pairing code: ") {
		t.Fatalf("sendMessage text = %q, want prefix %q", text, "Pairing code: ")
	}
	if len(recorder.reactions) != 0 {
		t.Fatalf("reactions = %#v, want none", recorder.reactions)
	}

	entries, err := os.ReadDir(paths.PendingDir)
	if err != nil {
		t.Fatalf("os.ReadDir(%q) error = %v", paths.PendingDir, err)
	}
	if len(entries) != 0 {
		t.Fatalf("len(pending receipt files) = %d, want 0", len(entries))
	}

	access, err := core.ReadAccessState(paths.AccessFile)
	if err != nil {
		t.Fatalf("ReadAccessState() error = %v", err)
	}
	if len(access.Pending) != 1 {
		t.Fatalf("len(access.Pending) = %d, want 1", len(access.Pending))
	}
}

func TestProcessUpdate_Drop(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareBridgeDirs(t, paths)

	ackReaction := "👀"
	access := core.DefaultAccessState()
	access.DmPolicy = types.DmPolicyDisabled
	access.AckReaction = &ackReaction
	writeAccessState(t, paths, access)

	client, recorder := newTelegramMockClient(t)
	poller := NewPoller(client, paths)
	update := telegram.Update{
		UpdateID: 1,
		Message: &telegram.Message{
			MessageID: 300,
			From: &telegram.User{
				ID: 7,
			},
			Chat: telegram.Chat{
				ID:   999,
				Type: "private",
			},
			Text: "hello",
		},
	}

	if err := poller.processUpdate(context.Background(), update); err != nil {
		t.Fatalf("processUpdate() error = %v", err)
	}

	if len(recorder.sendMessages) != 0 {
		t.Fatalf("sendMessages = %#v, want none", recorder.sendMessages)
	}
	if len(recorder.reactions) != 0 {
		t.Fatalf("reactions = %#v, want none", recorder.reactions)
	}

	entries, err := os.ReadDir(paths.PendingDir)
	if err != nil {
		t.Fatalf("os.ReadDir(%q) error = %v", paths.PendingDir, err)
	}
	if len(entries) != 0 {
		t.Fatalf("len(pending files) = %d, want 0", len(entries))
	}
}

func TestStart_ProcessUpdateErrorDoesNotAdvanceOffset(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareBridgeDirs(t, paths)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		mu      sync.Mutex
		offsets []int
	)

	client := newMockTelegramClient(t, func(r *http.Request, body map[string]any) (int, any) {
		if r.URL.Path != "/getUpdates" {
			return http.StatusNotFound, map[string]any{"ok": false, "description": "not found"}
		}
		offset := int(body["offset"].(float64))

		mu.Lock()
		offsets = append(offsets, offset)
		callCount := len(offsets)
		mu.Unlock()

		response := telegram.APIResponse[[]telegram.Update]{
			Ok: true,
			Result: []telegram.Update{
				{
					UpdateID: 1,
					Message: &telegram.Message{
						MessageID: 10,
						Chat: telegram.Chat{
							ID:   123,
							Type: "private",
						},
						Text: "retry me",
					},
				},
			},
		}
		if callCount == 2 {
			cancel()
		}
		return http.StatusOK, response
	})

	poller := NewPoller(client, paths)
	if err := poller.Start(ctx); err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	if len(offsets) < 2 {
		t.Fatalf("len(getUpdates offsets) = %d, want at least 2", len(offsets))
	}
	if offsets[0] != 0 || offsets[1] != 0 {
		t.Fatalf("getUpdates offsets = %v, want first two calls with offset 0", offsets[:2])
	}
	if poller.offset != 0 {
		t.Fatalf("poller.offset = %d, want 0", poller.offset)
	}
}

func TestRevertExpiredLeases(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareBridgeDirs(t, paths)
	writeAccessState(t, paths, core.DefaultAccessState())

	receipt := types.QueueReceipt{
		ReceiptID:  "expired-receipt",
		Source:     "telegram",
		ChatID:     "1",
		MessageID:  "2",
		ChatType:   types.ChatTypePrivate,
		ReceivedAt: time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339),
		Text:       "expired",
		Status:     types.QueueStatusClaimed,
		Lease: &types.QueueLease{
			HostSessionID: "host-1",
			ClaimedAt:     time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339Nano),
			ExpiresAt:     time.Now().UTC().Add(-1 * time.Minute).Format(time.RFC3339Nano),
		},
	}
	writeReceiptFile(t, filepath.Join(paths.ClaimedDir, receipt.ReceiptID+".json"), receipt)

	poller := NewPoller(nil, paths)
	if err := poller.revertExpiredLeases(); err != nil {
		t.Fatalf("revertExpiredLeases() error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(paths.ClaimedDir, receipt.ReceiptID+".json")); !os.IsNotExist(err) {
		t.Fatalf("claimed file exists after revert, stat err = %v", err)
	}

	moved := readReceiptFile(t, filepath.Join(paths.PendingDir, receipt.ReceiptID+".json"))
	if moved.Status != types.QueueStatusPending {
		t.Fatalf("moved.Status = %q, want %q", moved.Status, types.QueueStatusPending)
	}
	if moved.Lease != nil {
		t.Fatalf("moved.Lease = %#v, want nil", moved.Lease)
	}
}

func TestRevertExpiredLeases_NotExpired(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareBridgeDirs(t, paths)
	writeAccessState(t, paths, core.DefaultAccessState())

	receipt := types.QueueReceipt{
		ReceiptID:  "active-receipt",
		Source:     "telegram",
		ChatID:     "1",
		MessageID:  "2",
		ChatType:   types.ChatTypePrivate,
		ReceivedAt: time.Now().UTC().Format(time.RFC3339),
		Text:       "active",
		Status:     types.QueueStatusClaimed,
		Lease: &types.QueueLease{
			HostSessionID: "host-1",
			ClaimedAt:     time.Now().UTC().Format(time.RFC3339Nano),
			ExpiresAt:     time.Now().UTC().Add(5 * time.Minute).Format(time.RFC3339Nano),
		},
	}
	writeReceiptFile(t, filepath.Join(paths.ClaimedDir, receipt.ReceiptID+".json"), receipt)

	poller := NewPoller(nil, paths)
	if err := poller.revertExpiredLeases(); err != nil {
		t.Fatalf("revertExpiredLeases() error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(paths.PendingDir, receipt.ReceiptID+".json")); !os.IsNotExist(err) {
		t.Fatalf("pending file exists unexpectedly, stat err = %v", err)
	}

	stayed := readReceiptFile(t, filepath.Join(paths.ClaimedDir, receipt.ReceiptID+".json"))
	if stayed.Status != types.QueueStatusClaimed {
		t.Fatalf("stayed.Status = %q, want %q", stayed.Status, types.QueueStatusClaimed)
	}
	if stayed.Lease == nil {
		t.Fatal("stayed.Lease = nil, want non-nil")
	}
}

func TestRevertExpiredLeases_ContinuesAfterFileError(t *testing.T) {
	paths := newTestBridgePaths(t)
	prepareBridgeDirs(t, paths)

	badPath := filepath.Join(paths.ClaimedDir, "a-bad.json")
	if err := os.WriteFile(badPath, []byte("{not-json"), 0o644); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v", badPath, err)
	}

	receipt := types.QueueReceipt{
		ReceiptID:  "expired-after-error",
		Source:     "telegram",
		ChatID:     "1",
		MessageID:  "2",
		ChatType:   types.ChatTypePrivate,
		ReceivedAt: time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339),
		Text:       "expired",
		Status:     types.QueueStatusClaimed,
		Lease: &types.QueueLease{
			HostSessionID: "host-1",
			ClaimedAt:     time.Now().UTC().Add(-2 * time.Minute).Format(time.RFC3339Nano),
			ExpiresAt:     time.Now().UTC().Add(-1 * time.Minute).Format(time.RFC3339Nano),
		},
	}
	goodName := "z-good.json"
	writeReceiptFile(t, filepath.Join(paths.ClaimedDir, goodName), receipt)

	poller := NewPoller(nil, paths)
	err := poller.revertExpiredLeases()
	if err == nil {
		t.Fatal("revertExpiredLeases() error = nil, want joined error")
	}
	if !strings.Contains(err.Error(), "a-bad.json") {
		t.Fatalf("revertExpiredLeases() error = %v, want bad filename", err)
	}

	if _, err := os.Stat(badPath); err != nil {
		t.Fatalf("os.Stat(%q) error = %v, want file to remain", badPath, err)
	}
	if _, err := os.Stat(filepath.Join(paths.ClaimedDir, goodName)); !os.IsNotExist(err) {
		t.Fatalf("claimed good file exists after revert, stat err = %v", err)
	}

	moved := readReceiptFile(t, filepath.Join(paths.PendingDir, goodName))
	if moved.Status != types.QueueStatusPending {
		t.Fatalf("moved.Status = %q, want %q", moved.Status, types.QueueStatusPending)
	}
	if moved.Lease != nil {
		t.Fatalf("moved.Lease = %#v, want nil", moved.Lease)
	}
}

func newTestBridgePaths(t *testing.T) core.BridgePaths {
	t.Helper()

	stateDir := t.TempDir()
	inboxDir := filepath.Join(stateDir, "inbox")

	return core.BridgePaths{
		StateDir:   stateDir,
		AccessFile: filepath.Join(stateDir, "access.json"),
		InboxDir:   inboxDir,
		PendingDir: filepath.Join(inboxDir, "pending"),
		ClaimedDir: filepath.Join(inboxDir, "claimed"),
	}
}

func prepareBridgeDirs(t *testing.T, paths core.BridgePaths) {
	t.Helper()

	if err := os.MkdirAll(paths.PendingDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(%q) error = %v", paths.PendingDir, err)
	}
	if err := os.MkdirAll(paths.ClaimedDir, 0o755); err != nil {
		t.Fatalf("os.MkdirAll(%q) error = %v", paths.ClaimedDir, err)
	}
}

func writeAccessState(t *testing.T, paths core.BridgePaths, access types.AccessState) {
	t.Helper()

	if err := core.WriteAccessState(paths.AccessFile, access); err != nil {
		t.Fatalf("WriteAccessState() error = %v", err)
	}
}

type telegramMockHandler func(r *http.Request, body map[string]any) (statusCode int, response any)

type mockTelegramTransport struct {
	handler telegramMockHandler
}

func (m *mockTelegramTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	var body map[string]any
	if r.Body != nil {
		defer r.Body.Close()
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil && err != io.EOF {
			return nil, err
		}
	}

	statusCode, response := m.handler(r, body)
	if statusCode == 0 {
		statusCode = http.StatusOK
	}

	data, err := json.Marshal(response)
	if err != nil {
		return nil, err
	}

	return &http.Response{
		StatusCode: statusCode,
		Header: http.Header{
			"Content-Type": []string{"application/json"},
		},
		Body:    io.NopCloser(bytes.NewReader(data)),
		Request: r,
	}, nil
}

func newTelegramMockClient(t *testing.T) (*telegram.Client, *telegramCallRecorder) {
	t.Helper()

	recorder := &telegramCallRecorder{}
	client := newMockTelegramClient(t, func(r *http.Request, body map[string]any) (int, any) {
		switch r.URL.Path {
		case "/sendMessage":
			recorder.sendMessages = append(recorder.sendMessages, body)
			chatID, _ := body["chat_id"].(float64)
			return http.StatusOK, telegram.APIResponse[telegram.Message]{
				Ok: true,
				Result: telegram.Message{
					MessageID: 1,
					Chat: telegram.Chat{
						ID:   int64(chatID),
						Type: "private",
					},
				},
			}
		case "/setMessageReaction":
			recorder.reactions = append(recorder.reactions, body)
			return http.StatusOK, telegram.APIResponse[bool]{
				Ok:     true,
				Result: true,
			}
		default:
			return http.StatusNotFound, map[string]any{"ok": false, "description": "not found"}
		}
	})

	return client, recorder
}

func newMockTelegramClient(t *testing.T, handler telegramMockHandler) *telegram.Client {
	t.Helper()

	client := telegram.NewClient("test-token")
	setUnexportedField(t, client, "baseURL", "https://mock.telegram.local")
	setUnexportedField(t, client, "fileURL", "https://mock.telegram.local/file")
	setUnexportedField(t, client, "httpClient", &http.Client{
		Timeout:   2 * time.Second,
		Transport: &mockTelegramTransport{handler: handler},
	})
	return client
}

func setUnexportedField(t *testing.T, client *telegram.Client, fieldName string, value any) {
	t.Helper()

	field := reflect.ValueOf(client).Elem().FieldByName(fieldName)
	reflect.NewAt(field.Type(), unsafe.Pointer(field.UnsafeAddr())).Elem().Set(reflect.ValueOf(value))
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
