package schemas

import "github.com/shinshin86/telegram-universal-bridge-go/internal/types"

var ToolDefinitions = []types.ToolDefinition{
	{
		Name:        "poll_inbox",
		Description: "Return pending Telegram receipts. Optionally claim them for the current host session.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"limit": map[string]any{
					"type":    "number",
					"minimum": 1,
					"maximum": 100,
				},
				"claim": map[string]any{
					"type": "boolean",
				},
				"lease_seconds": map[string]any{
					"type":    "number",
					"minimum": 30,
					"maximum": 3600,
				},
				"host_session_id": map[string]any{
					"type":        "string",
					"description": "Required when claim is true. Identifies the host session for lease tracking.",
				},
			},
		},
	},
	{
		Name:        "mark_processed",
		Description: "Move a claimed receipt into the done state with an operator-visible outcome string.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"receipt_id": map[string]any{
					"type": "string",
				},
				"outcome": map[string]any{
					"type": "string",
				},
			},
			"required": []string{"receipt_id", "outcome"},
		},
	},
	{
		Name:        "reply",
		Description: "Send a Telegram reply to an already-approved chat.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"chat_id": map[string]any{
					"type": "string",
				},
				"text": map[string]any{
					"type": "string",
				},
				"reply_to": map[string]any{
					"type": "string",
				},
				"files": map[string]any{
					"type": "array",
					"items": map[string]any{
						"type": "string",
					},
				},
				"format": map[string]any{
					"type": "string",
					"enum": []string{"text", "markdownv2"},
				},
			},
			"required": []string{"chat_id", "text"},
		},
	},
	{
		Name:        "edit_message",
		Description: "Edit a previously sent Telegram bot message.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"chat_id": map[string]any{
					"type": "string",
				},
				"message_id": map[string]any{
					"type": "string",
				},
				"text": map[string]any{
					"type": "string",
				},
				"format": map[string]any{
					"type": "string",
					"enum": []string{"text", "markdownv2"},
				},
			},
			"required": []string{"chat_id", "message_id", "text"},
		},
	},
	{
		Name:        "react",
		Description: "Apply a Telegram emoji reaction to a specific message.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"chat_id": map[string]any{
					"type": "string",
				},
				"message_id": map[string]any{
					"type": "string",
				},
				"emoji": map[string]any{
					"type": "string",
				},
			},
			"required": []string{"chat_id", "message_id", "emoji"},
		},
	},
	{
		Name:        "download_attachment",
		Description: "Download a Telegram attachment referenced by file_id into the local downloads directory.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"file_id": map[string]any{
					"type": "string",
				},
			},
			"required": []string{"file_id"},
		},
	},
	{
		Name:        "get_bridge_status",
		Description: "Read-only diagnostic summary of queue, pairing, and state-path information.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{},
		},
	},
}
