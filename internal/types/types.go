package types

type DmPolicy string

const (
	DmPolicyPairing   DmPolicy = "pairing"
	DmPolicyAllowlist DmPolicy = "allowlist"
	DmPolicyDisabled  DmPolicy = "disabled"
)

type ChunkMode string

const (
	ChunkModeLength  ChunkMode = "length"
	ChunkModeNewline ChunkMode = "newline"
)

type ReplyToMode string

const (
	ReplyToModeOff   ReplyToMode = "off"
	ReplyToModeFirst ReplyToMode = "first"
	ReplyToModeAll   ReplyToMode = "all"
)

type ChatType string

const (
	ChatTypePrivate    ChatType = "private"
	ChatTypeGroup      ChatType = "group"
	ChatTypeSupergroup ChatType = "supergroup"
	ChatTypeUnknown    ChatType = "unknown"
)

type QueueStatus string

const (
	QueueStatusPending QueueStatus = "pending"
	QueueStatusClaimed QueueStatus = "claimed"
	QueueStatusDone    QueueStatus = "done"
)

type PendingEntry struct {
	SenderID  string `json:"senderId"`
	ChatID    string `json:"chatId"`
	CreatedAt int64  `json:"createdAt"`
	ExpiresAt int64  `json:"expiresAt"`
	Replies   int    `json:"replies"`
}

type GroupPolicy struct {
	RequireMention bool     `json:"requireMention"`
	AllowFrom      []string `json:"allowFrom"`
}

type AccessState struct {
	DmPolicy        DmPolicy                `json:"dmPolicy"`
	AllowFrom       []string                `json:"allowFrom"`
	Groups          map[string]GroupPolicy  `json:"groups"`
	Pending         map[string]PendingEntry `json:"pending"`
	MentionPatterns *[]string               `json:"mentionPatterns,omitempty"`
	AckReaction     *string                 `json:"ackReaction,omitempty"`
	ReplyToMode     *ReplyToMode            `json:"replyToMode,omitempty"`
	TextChunkLimit  *int                    `json:"textChunkLimit,omitempty"`
	ChunkMode       *ChunkMode              `json:"chunkMode,omitempty"`
}

type AttachmentMeta struct {
	Kind   string  `json:"kind"`
	FileID string  `json:"fileId"`
	Size   *int64  `json:"size,omitempty"`
	Mime   *string `json:"mime,omitempty"`
	Name   *string `json:"name,omitempty"`
}

type InboundEnvelope struct {
	Source       string          `json:"source"`
	ChatID       string          `json:"chatId"`
	MessageID    string          `json:"messageId"`
	SenderID     string          `json:"senderId"`
	SenderHandle *string         `json:"senderHandle,omitempty"`
	ChatType     ChatType        `json:"chatType"`
	Text         string          `json:"text"`
	Mentioned    bool            `json:"mentioned"`
	ReceivedAt   string          `json:"receivedAt"`
	ImagePath    *string         `json:"imagePath,omitempty"`
	Attachment   *AttachmentMeta `json:"attachment,omitempty"`
}

type QueueLease struct {
	HostSessionID string `json:"hostSessionId"`
	ClaimedAt     string `json:"claimedAt"`
	ExpiresAt     string `json:"expiresAt"`
}

type QueueReceipt struct {
	ReceiptID string `json:"receiptId"`
	Source    string `json:"source"`
	ChatID    string `json:"chatId"`
	MessageID string `json:"messageId"`
	Sender    struct {
		ID     string  `json:"id"`
		Handle *string `json:"handle,omitempty"`
	} `json:"sender"`
	ChatType   ChatType        `json:"chatType"`
	ReceivedAt string          `json:"receivedAt"`
	Text       string          `json:"text"`
	ImagePath  *string         `json:"imagePath,omitempty"`
	Attachment *AttachmentMeta `json:"attachment,omitempty"`
	Status     QueueStatus     `json:"status"`
	Lease      *QueueLease     `json:"lease"`
}

type GateRequest struct {
	SenderID  string   `json:"senderId"`
	ChatID    string   `json:"chatId"`
	ChatType  ChatType `json:"chatType"`
	Mentioned bool     `json:"mentioned"`
}

type GateDecision struct {
	Action   string `json:"action"`
	Code     string `json:"code,omitempty"`
	IsResend bool   `json:"isResend"`
}

type ToolDefinition struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}
