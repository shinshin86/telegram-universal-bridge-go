package telegram

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newTestClient(server *httptest.Server) *Client {
	client := NewClientWithBaseURL("test-token", server.URL, server.URL+"/file")
	client.httpClient.Timeout = 2 * time.Second
	return client
}

func decodeBody(t *testing.T, r *http.Request) map[string]any {
	t.Helper()

	var body map[string]any
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Fatalf("json decode error = %v", err)
	}
	return body
}

func TestGetUpdatesReturnsUpdates(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/getUpdates" {
			t.Fatalf("path = %s, want /getUpdates", r.URL.Path)
		}

		body := decodeBody(t, r)
		if body["offset"] != float64(10) {
			t.Fatalf("offset = %v, want 10", body["offset"])
		}
		if body["timeout"] != float64(20) {
			t.Fatalf("timeout = %v, want 20", body["timeout"])
		}
		if !reflect.DeepEqual(body["allowed_updates"], []any{"message"}) {
			t.Fatalf("allowed_updates = %#v, want %#v", body["allowed_updates"], []any{"message"})
		}

		_ = json.NewEncoder(w).Encode(APIResponse[[]Update]{
			Ok: true,
			Result: []Update{
				{
					UpdateID: 123,
					Message: &Message{
						MessageID: 1,
						From: &User{
							ID:        42,
							Username:  "alice",
							FirstName: "Alice",
						},
						Chat: Chat{
							ID:   99,
							Type: "private",
						},
						Text: "hello",
					},
				},
			},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	updates, err := client.GetUpdates(context.Background(), 10, 20)
	if err != nil {
		t.Fatalf("GetUpdates() error = %v", err)
	}
	if len(updates) != 1 {
		t.Fatalf("len(GetUpdates()) = %d, want 1", len(updates))
	}
	if updates[0].UpdateID != 123 {
		t.Fatalf("UpdateID = %d, want 123", updates[0].UpdateID)
	}
	if updates[0].Message == nil || updates[0].Message.Text != "hello" {
		t.Fatalf("Message = %#v, want text hello", updates[0].Message)
	}
}

func TestGetUpdatesReturnsEmptySlice(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(APIResponse[[]Update]{
			Ok:     true,
			Result: []Update{},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	updates, err := client.GetUpdates(context.Background(), 0, 1)
	if err != nil {
		t.Fatalf("GetUpdates() error = %v", err)
	}
	if len(updates) != 0 {
		t.Fatalf("len(GetUpdates()) = %d, want 0", len(updates))
	}
}

func TestSendMessageReturnsMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sendMessage" {
			t.Fatalf("path = %s, want /sendMessage", r.URL.Path)
		}

		body := decodeBody(t, r)
		if body["chat_id"] != float64(777) {
			t.Fatalf("chat_id = %v, want 777", body["chat_id"])
		}
		if body["text"] != "hello" {
			t.Fatalf("text = %v, want hello", body["text"])
		}
		if body["reply_to_message_id"] != float64(5) {
			t.Fatalf("reply_to_message_id = %v, want 5", body["reply_to_message_id"])
		}
		if body["parse_mode"] != "Markdown" {
			t.Fatalf("parse_mode = %v, want Markdown", body["parse_mode"])
		}

		_ = json.NewEncoder(w).Encode(APIResponse[Message]{
			Ok: true,
			Result: Message{
				MessageID: 9,
				Chat: Chat{
					ID:   777,
					Type: "private",
				},
				Text: "hello",
			},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	message, err := client.SendMessage(context.Background(), 777, "hello", &SendMessageOpts{
		ReplyToMessageID: 5,
		ParseMode:        "Markdown",
	})
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if message == nil || message.MessageID != 9 {
		t.Fatalf("SendMessage() = %#v, want MessageID 9", message)
	}
}

func TestSendMessageReturnsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(APIResponse[Message]{
			Ok:          false,
			Description: "chat not found",
			ErrorCode:   400,
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	_, err := client.SendMessage(context.Background(), 1, "hello", nil)
	if err == nil {
		t.Fatal("SendMessage() error = nil, want non-nil")
	}

	apiErr, ok := err.(APIError)
	if !ok {
		t.Fatalf("error type = %T, want APIError", err)
	}
	if apiErr.Code != 400 || apiErr.Description != "chat not found" {
		t.Fatalf("APIError = %#v, want code 400 description chat not found", apiErr)
	}
}

func TestEditMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/editMessageText" {
			t.Fatalf("path = %s, want /editMessageText", r.URL.Path)
		}

		body := decodeBody(t, r)
		if body["chat_id"] != float64(10) {
			t.Fatalf("chat_id = %v, want 10", body["chat_id"])
		}
		if body["message_id"] != float64(20) {
			t.Fatalf("message_id = %v, want 20", body["message_id"])
		}
		if body["text"] != "updated" {
			t.Fatalf("text = %v, want updated", body["text"])
		}
		if body["parse_mode"] != "HTML" {
			t.Fatalf("parse_mode = %v, want HTML", body["parse_mode"])
		}

		_ = json.NewEncoder(w).Encode(APIResponse[map[string]any]{
			Ok:     true,
			Result: map[string]any{"message_id": 20},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	if err := client.EditMessage(context.Background(), 10, 20, "updated", &SendMessageOpts{ParseMode: "HTML"}); err != nil {
		t.Fatalf("EditMessage() error = %v", err)
	}
}

func TestSetReaction(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/setMessageReaction" {
			t.Fatalf("path = %s, want /setMessageReaction", r.URL.Path)
		}

		body := decodeBody(t, r)
		if body["chat_id"] != float64(100) {
			t.Fatalf("chat_id = %v, want 100", body["chat_id"])
		}
		if body["message_id"] != float64(200) {
			t.Fatalf("message_id = %v, want 200", body["message_id"])
		}

		reaction, ok := body["reaction"].([]any)
		if !ok || len(reaction) != 1 {
			t.Fatalf("reaction = %#v, want single item array", body["reaction"])
		}
		item, ok := reaction[0].(map[string]any)
		if !ok {
			t.Fatalf("reaction[0] = %#v, want object", reaction[0])
		}
		if item["type"] != "emoji" || item["emoji"] != "👍" {
			t.Fatalf("reaction item = %#v, want emoji 👍", item)
		}

		_ = json.NewEncoder(w).Encode(APIResponse[bool]{
			Ok:     true,
			Result: true,
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	if err := client.SetReaction(context.Background(), 100, 200, "👍"); err != nil {
		t.Fatalf("SetReaction() error = %v", err)
	}
}

func TestGetFileReturnsFile(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/getFile" {
			t.Fatalf("path = %s, want /getFile", r.URL.Path)
		}

		body := decodeBody(t, r)
		if body["file_id"] != "file-123" {
			t.Fatalf("file_id = %v, want file-123", body["file_id"])
		}

		_ = json.NewEncoder(w).Encode(APIResponse[File]{
			Ok: true,
			Result: File{
				FileID:   "file-123",
				FileSize: 2048,
				FilePath: "documents/report.pdf",
			},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	file, err := client.GetFile(context.Background(), "file-123")
	if err != nil {
		t.Fatalf("GetFile() error = %v", err)
	}
	if file == nil || file.FilePath != "documents/report.pdf" {
		t.Fatalf("GetFile() = %#v, want file path documents/report.pdf", file)
	}
}

func TestDownloadFileReturnsBytes(t *testing.T) {
	want := []byte{0x00, 0x01, 0x02, 0x03}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Fatalf("method = %s, want GET", r.Method)
		}
		if r.URL.Path != "/file/documents/report.bin" {
			t.Fatalf("path = %s, want /file/documents/report.bin", r.URL.Path)
		}
		_, _ = w.Write(want)
	}))
	defer server.Close()

	client := newTestClient(server)
	got, err := client.DownloadFile(context.Background(), "documents/report.bin")
	if err != nil {
		t.Fatalf("DownloadFile() error = %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("DownloadFile() = %v, want %v", got, want)
	}
}

func TestGetMeReturnsBotUser(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/getMe" {
			t.Fatalf("path = %s, want /getMe", r.URL.Path)
		}
		if r.Method != http.MethodPost {
			t.Fatalf("method = %s, want POST", r.Method)
		}

		_ = json.NewEncoder(w).Encode(APIResponse[BotUser]{
			Ok: true,
			Result: BotUser{
				ID:        1,
				IsBot:     true,
				FirstName: "Bridge",
				Username:  "bridge_bot",
			},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	me, err := client.GetMe(context.Background())
	if err != nil {
		t.Fatalf("GetMe() error = %v", err)
	}
	if me == nil || me.Username != "bridge_bot" {
		t.Fatalf("GetMe() = %#v, want username bridge_bot", me)
	}
}

func TestRateLimitRetryUsesResponseParameters(t *testing.T) {
	var calls int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := atomic.AddInt32(&calls, 1)
		if current == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(APIResponse[json.RawMessage]{
				Ok:          false,
				Description: "Too Many Requests: retry after 0",
				ErrorCode:   http.StatusTooManyRequests,
				Parameters: &ResponseParameters{
					RetryAfter: 0,
				},
			})
			return
		}

		_ = json.NewEncoder(w).Encode(APIResponse[Message]{
			Ok: true,
			Result: Message{
				MessageID: 56,
				Chat: Chat{
					ID:   1,
					Type: "private",
				},
				Text: "retried-by-body",
			},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	message, err := client.SendMessage(context.Background(), 1, "retried-by-body", nil)
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("request count = %d, want 2", atomic.LoadInt32(&calls))
	}
	if message == nil || message.MessageID != 56 {
		t.Fatalf("SendMessage() = %#v, want MessageID 56", message)
	}
}

func TestRateLimitRetry(t *testing.T) {
	var calls int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current := atomic.AddInt32(&calls, 1)
		if current == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}

		_ = json.NewEncoder(w).Encode(APIResponse[Message]{
			Ok: true,
			Result: Message{
				MessageID: 55,
				Chat: Chat{
					ID:   1,
					Type: "private",
				},
				Text: "retried",
			},
		})
	}))
	defer server.Close()

	client := newTestClient(server)
	message, err := client.SendMessage(context.Background(), 1, "retried", nil)
	if err != nil {
		t.Fatalf("SendMessage() error = %v", err)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("request count = %d, want 2", atomic.LoadInt32(&calls))
	}
	if message == nil || message.MessageID != 55 {
		t.Fatalf("SendMessage() = %#v, want MessageID 55", message)
	}
}

func TestSendMessageHTTPErrorUsesStatusTextForHTMLBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("<html><body>upstream failed</body></html>"))
	}))
	defer server.Close()

	client := newTestClient(server)
	_, err := client.SendMessage(context.Background(), 1, "hello", nil)
	if err == nil {
		t.Fatal("SendMessage() error = nil, want non-nil")
	}

	apiErr, ok := err.(APIError)
	if !ok {
		t.Fatalf("error type = %T, want APIError", err)
	}
	if apiErr.Code != http.StatusBadGateway {
		t.Fatalf("APIError.Code = %d, want %d", apiErr.Code, http.StatusBadGateway)
	}
	if apiErr.Description != http.StatusText(http.StatusBadGateway) {
		t.Fatalf("APIError.Description = %q, want %q", apiErr.Description, http.StatusText(http.StatusBadGateway))
	}
}

func TestDownloadFileHTTPErrorDoesNotLeakToken(t *testing.T) {
	const secret = "SECRET-TOKEN"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("<html><body>failed to fetch /file/bot" + secret + "/documents/private.pdf</body></html>"))
	}))
	defer server.Close()

	client := newTestClient(server)
	client.fileURL = server.URL + "/file/bot" + secret

	_, err := client.DownloadFile(context.Background(), "documents/private.pdf")
	if err == nil {
		t.Fatal("DownloadFile() error = nil, want non-nil")
	}

	apiErr, ok := err.(APIError)
	if !ok {
		t.Fatalf("error type = %T, want APIError", err)
	}
	if apiErr.Code != http.StatusBadRequest {
		t.Fatalf("APIError.Code = %d, want %d", apiErr.Code, http.StatusBadRequest)
	}
	if apiErr.Description != http.StatusText(http.StatusBadRequest) {
		t.Fatalf("APIError.Description = %q, want %q", apiErr.Description, http.StatusText(http.StatusBadRequest))
	}
	if strings.Contains(apiErr.Description, secret) {
		t.Fatalf("APIError.Description = %q, must not contain token", apiErr.Description)
	}
}
