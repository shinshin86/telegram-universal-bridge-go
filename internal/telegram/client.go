package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const defaultTimeout = 30 * time.Second

type APIResponse[T any] struct {
	Ok          bool                `json:"ok"`
	Result      T                   `json:"result"`
	Description string              `json:"description"`
	ErrorCode   int                 `json:"error_code"`
	Parameters  *ResponseParameters `json:"parameters"`
}

type ResponseParameters struct {
	RetryAfter int `json:"retry_after"`
}

type Update struct {
	UpdateID int      `json:"update_id"`
	Message  *Message `json:"message"`
}

type Message struct {
	MessageID int         `json:"message_id"`
	From      *User       `json:"from"`
	Chat      Chat        `json:"chat"`
	Text      string      `json:"text"`
	Document  *Document   `json:"document"`
	Photo     []PhotoSize `json:"photo"`
}

type User struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	FirstName string `json:"first_name"`
}

type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type Document struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
}

type PhotoSize struct {
	FileID   string `json:"file_id"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
	FileSize int    `json:"file_size"`
}

type File struct {
	FileID   string `json:"file_id"`
	FileSize int64  `json:"file_size"`
	FilePath string `json:"file_path"`
}

type BotUser struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

type APIError struct {
	Code        int
	Description string
}

func (e APIError) Error() string {
	if e.Code == 0 {
		return e.Description
	}
	return fmt.Sprintf("telegram api error %d: %s", e.Code, e.Description)
}

type SendMessageOpts struct {
	ReplyToMessageID int
	ParseMode        string
}

type Client struct {
	token      string
	httpClient *http.Client
	baseURL    string
	fileURL    string
}

func NewClient(token string) *Client {
	return NewClientWithBaseURL(token, "https://api.telegram.org/bot"+token, "https://api.telegram.org/file/bot"+token)
}

func NewClientWithBaseURL(token, baseURL, fileURL string) *Client {
	return &Client{
		token: token,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
		},
		baseURL: baseURL,
		fileURL: fileURL,
	}
}

func doRequest[T any](ctx context.Context, httpClient *http.Client, baseURL, method, endpoint string, body any) (T, error) {
	var zero T

	payload, err := encodeJSONBody(body)
	if err != nil {
		return zero, err
	}

	for attempt := 0; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, method, baseURL+endpoint, bytes.NewReader(payload))
		if err != nil {
			return zero, err
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := httpClient.Do(req)
		if err != nil {
			return zero, err
		}

		bodyBytes, readErr := io.ReadAll(resp.Body)
		closeErr := resp.Body.Close()
		if readErr != nil {
			return zero, readErr
		}
		if closeErr != nil {
			return zero, closeErr
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt == 3 {
				return zero, APIError{Code: http.StatusTooManyRequests, Description: "rate limited"}
			}
			if err := sleepWithContext(ctx, retryAfterFromResponse(bodyBytes, resp.Header.Get("Retry-After"))); err != nil {
				return zero, err
			}
			continue
		}

		if resp.StatusCode >= http.StatusBadRequest {
			return zero, APIError{
				Code:        resp.StatusCode,
				Description: telegramErrorDescription(bodyBytes, resp.StatusCode),
			}
		}

		var apiResp APIResponse[T]
		if err := json.Unmarshal(bodyBytes, &apiResp); err != nil {
			return zero, err
		}

		if !apiResp.Ok {
			return zero, APIError{Code: apiResp.ErrorCode, Description: apiResp.Description}
		}

		return apiResp.Result, nil
	}

	return zero, APIError{Code: http.StatusTooManyRequests, Description: "rate limited"}
}

func (c *Client) GetUpdates(ctx context.Context, offset, timeout int) ([]Update, error) {
	requestBody := map[string]any{
		"offset":          offset,
		"timeout":         timeout,
		"allowed_updates": []string{"message"},
	}

	httpClient := *c.httpClient
	if timeout > 0 {
		httpClient.Timeout = time.Duration(timeout+5) * time.Second
	}

	return doRequest[[]Update](ctx, &httpClient, c.baseURL, http.MethodPost, "/getUpdates", requestBody)
}

func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, opts *SendMessageOpts) (*Message, error) {
	requestBody := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	if opts != nil {
		if opts.ReplyToMessageID != 0 {
			requestBody["reply_to_message_id"] = opts.ReplyToMessageID
		}
		if opts.ParseMode != "" {
			requestBody["parse_mode"] = opts.ParseMode
		}
	}

	message, err := doRequest[Message](ctx, c.httpClient, c.baseURL, http.MethodPost, "/sendMessage", requestBody)
	if err != nil {
		return nil, err
	}
	return &message, nil
}

func (c *Client) EditMessage(ctx context.Context, chatID int64, messageID int, text string, opts *SendMessageOpts) error {
	requestBody := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       text,
	}
	if opts != nil && opts.ParseMode != "" {
		requestBody["parse_mode"] = opts.ParseMode
	}

	_, err := doRequest[json.RawMessage](ctx, c.httpClient, c.baseURL, http.MethodPost, "/editMessageText", requestBody)
	return err
}

func (c *Client) SetReaction(ctx context.Context, chatID int64, messageID int, emoji string) error {
	requestBody := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"reaction": []map[string]string{
			{
				"type":  "emoji",
				"emoji": emoji,
			},
		},
	}

	_, err := doRequest[json.RawMessage](ctx, c.httpClient, c.baseURL, http.MethodPost, "/setMessageReaction", requestBody)
	return err
}

func (c *Client) GetFile(ctx context.Context, fileID string) (*File, error) {
	file, err := doRequest[File](ctx, c.httpClient, c.baseURL, http.MethodPost, "/getFile", map[string]any{"file_id": fileID})
	if err != nil {
		return nil, err
	}
	return &file, nil
}

func (c *Client) DownloadFile(ctx context.Context, filePath string) ([]byte, error) {
	url := strings.TrimRight(c.fileURL, "/") + "/" + strings.TrimLeft(filePath, "/")

	for attempt := 0; attempt <= 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			return nil, err
		}

		body, readErr := io.ReadAll(resp.Body)
		closeErr := resp.Body.Close()
		if readErr != nil {
			return nil, readErr
		}
		if closeErr != nil {
			return nil, closeErr
		}

		if resp.StatusCode == http.StatusTooManyRequests {
			if attempt == 3 {
				return nil, APIError{Code: http.StatusTooManyRequests, Description: "rate limited"}
			}
			if err := sleepWithContext(ctx, retryAfterFromResponse(body, resp.Header.Get("Retry-After"))); err != nil {
				return nil, err
			}
			continue
		}

		if resp.StatusCode >= http.StatusBadRequest {
			return nil, APIError{
				Code:        resp.StatusCode,
				Description: telegramErrorDescription(body, resp.StatusCode),
			}
		}

		return body, nil
	}

	return nil, APIError{Code: http.StatusTooManyRequests, Description: "rate limited"}
}

func (c *Client) GetMe(ctx context.Context) (*BotUser, error) {
	user, err := doRequest[BotUser](ctx, c.httpClient, c.baseURL, http.MethodPost, "/getMe", map[string]any{})
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func encodeJSONBody(body any) ([]byte, error) {
	if body == nil {
		return []byte("{}"), nil
	}
	return json.Marshal(body)
}

func retryAfterDelay(header string) time.Duration {
	seconds, err := strconv.Atoi(header)
	if err != nil || seconds < 0 {
		return time.Second
	}
	return time.Duration(seconds) * time.Second
}

func retryAfterFromResponse(body []byte, header string) time.Duration {
	var apiResp APIResponse[json.RawMessage]
	if err := json.Unmarshal(body, &apiResp); err == nil && apiResp.Parameters != nil && apiResp.Parameters.RetryAfter >= 0 {
		return time.Duration(apiResp.Parameters.RetryAfter) * time.Second
	}
	return retryAfterDelay(header)
}

func telegramErrorDescription(body []byte, statusCode int) string {
	var apiResp APIResponse[json.RawMessage]
	if err := json.Unmarshal(body, &apiResp); err == nil && apiResp.Description != "" {
		return apiResp.Description
	}
	return http.StatusText(statusCode)
}

func sleepWithContext(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
