# Telegram Universal Bridge (Go Edition)

![Telegram Universal Bridge (Go Edition) - Logo](./images/logo.png)

[日本語版はこちら](README_ja.md)

A host-agnostic Telegram bridge for MCP-capable terminal agents (Claude Code, Codex, GitHub Copilot CLI). Ships as a single binary with zero external dependencies.

## Features

- **Single binary** — one `go build` and you're done. No runtime required
- **Cross-compilation** — Linux ARM64 (Raspberry Pi), Linux AMD64 (VPS/containers), macOS
- **Zero dependencies** — Go standard library only


## Prerequisites

- [Go](https://go.dev/) 1.24+
- A Telegram bot token from [@BotFather](https://t.me/BotFather)

## Build

```sh
# Native build
make build
# -> bin/telegram-bridge

# Run all tests
make test

# Cross-compile (4 platforms)
make cross
# -> bin/telegram-bridge-linux-amd64
# -> bin/telegram-bridge-linux-arm64
# -> bin/telegram-bridge-darwin-amd64
# -> bin/telegram-bridge-darwin-arm64
```

Binary size is approximately 3.5 MB.

## Quick start

### 1. Validate

```sh
./bin/telegram-bridge check
# -> check: ok
```

### 2. Initialize bridge state

```sh
./bin/telegram-bridge init
```

This creates the following structure under `~/.telegram-universal-bridge/`:

```
~/.telegram-universal-bridge/
├── .env                    # Bot token (mode 0600)
├── access.json             # Access policy (mode 0600)
├── approved/               # Pairing approval markers
├── downloads/              # Attachments
├── inbox/
│   ├── pending/            # Unprocessed messages
│   ├── claimed/            # In-progress messages
│   └── done/               # Completed messages
└── logs/
    └── bridge.jsonl        # Structured event log
```

### 3. Configure the bot token

Write it directly to the `.env` file or pass it as an environment variable:

```sh
# Write to .env file
echo "TELEGRAM_BOT_TOKEN=<your-token>" > ~/.telegram-universal-bridge/.env
chmod 600 ~/.telegram-universal-bridge/.env

# Or pass as environment variable
export TELEGRAM_BOT_TOKEN=<your-token>
```

### 4. Verify setup

```sh
./bin/telegram-bridge status
```

### 5. Pair a Telegram user

1. A user sends a DM to your bot. The bot replies with a 6-character pairing code.
2. Approve from the admin CLI:

```sh
./bin/telegram-bridge status         # view pending codes
./bin/telegram-bridge pair <code>    # approve
```

### 6. Start the bridge

```sh
./bin/telegram-bridge serve          # polling + MCP stdio (default)
./bin/telegram-bridge serve --poll   # polling only (debug)
./bin/telegram-bridge serve --mcp    # MCP stdio only (debug)
```

### 7. Connect to a host agent

**Claude Code** (`.mcp.json` in your project root or `~/.claude.json`):

```json
{
  "mcpServers": {
    "telegram-bridge": {
      "command": "/path/to/telegram-bridge",
      "args": ["serve"],
      "env": {
        "TELEGRAM_BOT_TOKEN": "<your-token>"
      }
    }
  }
}
```

Or via CLI:

```sh
claude mcp add --transport stdio telegram-bridge -- /path/to/telegram-bridge serve
```

**OpenAI Codex CLI** (`~/.codex/config.toml` or `.codex/config.toml`):

```toml
[mcp-servers.telegram-bridge]
type = "stdio"
command = "/path/to/telegram-bridge"
args = ["serve"]
```

**GitHub Copilot CLI** (`~/.copilot/mcp-config.json` or via `/mcp add`):

```json
{
  "mcpServers": {
    "telegram-bridge": {
      "command": "/path/to/telegram-bridge",
      "args": ["serve"]
    }
  }
}
```

### 8. Exchange messages

Ask the host agent:

> "Check for new Telegram messages using poll_inbox, then reply."

The agent calls `poll_inbox` -> reads the message -> calls `reply` to respond.

## Use cases

### Remote control from your phone

Send instructions to your development machine from anywhere via Telegram. The agent reads the message, executes the task, and replies with the result.

```
You (Telegram)  : "Run the tests and tell me the result"
Agent            : go test ./... -> all pass
Agent (Telegram) : "All 42 tests passed in 3.2s"
```

### Periodic task monitoring

Use Claude Code's `/loop` command or a cron job to periodically check for Telegram messages:

```
/loop 10m "Check poll_inbox for new Telegram messages. If there are any, follow the instructions and reply with the result."
```

Examples:
- "Review the latest PR" -> agent runs code review -> sends summary to Telegram
- "What's the deploy status?" -> agent checks CI/CD -> reports back
- "Fix this bug: ..." -> agent modifies code, runs tests -> replies with the diff

### Team collaboration via group chat

Add the bot to a Telegram group and enable group access:

```sh
telegram-bridge group add <groupId> --no-mention --allow id1,id2
```

Multiple team members can send instructions to the agent from a shared group.

### Long-running task notifications

Ask the agent to notify you when something completes:

> "Run the full integration test suite. When it's done, send me the results on Telegram."

The agent runs the tests, then calls `reply` to push the results to your phone.

### Message flow

```
You (Telegram) -> send message
    |
[Poller] receives via getUpdates -> access check -> inbox/pending/
    |
[Agent] calls poll_inbox -> gets message -> executes task
    |
[Agent] calls reply -> sendMessage -> You (Telegram) receive the response
```

The agent can also:
- **`edit_message`** -- update a previously sent message (e.g., progress updates)
- **`react`** -- add an emoji reaction as a quick acknowledgement

## Admin CLI reference

```sh
telegram-bridge help                                          # show help
telegram-bridge status                                        # config & pending list
telegram-bridge paths                                         # path info
telegram-bridge init                                          # initialize

# Pairing
telegram-bridge pair <code>                                   # approve
telegram-bridge deny <code>                                   # reject

# Access control
telegram-bridge allow <senderId>                              # add to allowlist
telegram-bridge remove <senderId>                             # remove from allowlist
telegram-bridge policy <pairing|allowlist|disabled>           # set DM policy

# Groups
telegram-bridge group add <groupId> [--no-mention] [--allow id1,id2]
telegram-bridge group rm <groupId>

# Configuration
telegram-bridge set ackReaction <emoji>
telegram-bridge set replyToMode <off|first|all>
telegram-bridge set textChunkLimit <1-4096>
telegram-bridge set chunkMode <length|newline>
telegram-bridge set mentionPatterns '["^hey bridge\\b"]'

# Profiles
telegram-bridge profile list                                 # list profiles
telegram-bridge profile create <name>                        # create a new profile
telegram-bridge --profile <name> status                      # use a named profile
telegram-bridge --profile <name> init                        # initialize a named profile
```

## MCP tools

Seven MCP tools exposed to host agents:

| Tool | Description |
|---|---|
| `poll_inbox` | Fetch pending Telegram messages (optionally claim with lease) |
| `mark_processed` | Move a message to done state |
| `reply` | Reply to an approved chat |
| `edit_message` | Edit a previously sent message |
| `react` | Add an emoji reaction to a message |
| `download_attachment` | Download an attachment by file ID |
| `get_bridge_status` | Read-only diagnostic summary |

```sh
# Print tool definitions as JSON
./bin/telegram-bridge schemas
```

## Profiles

Manage multiple bots by using named profiles. Each profile has its own bot token, access control, and state directory.

```sh
# Create a profile
telegram-bridge profile create work

# Initialize it
telegram-bridge --profile work init

# Configure the bot token
echo "TELEGRAM_BOT_TOKEN=<your-token>" > ~/.telegram-universal-bridge/profiles/work/.env
chmod 600 ~/.telegram-universal-bridge/profiles/work/.env

# Use any command with the profile
telegram-bridge --profile work status
telegram-bridge --profile work pair a4f91c

# List all profiles
telegram-bridge profile list
```

Without `--profile`, the default state directory (`~/.telegram-universal-bridge/`) is used as before.

### Renaming a profile

There is currently no dedicated `rename` command for profiles. A profile name maps directly to its state directory, so renaming a profile means migrating its state files to a new profile.

- Default profile: `~/.telegram-universal-bridge/`
- Named profile: `~/.telegram-universal-bridge/profiles/<name>/`

Before migrating, stop any running `serve` or poller process.

#### Example: migrate the default profile to `work`

```sh
# Create the new profile
telegram-bridge profile create work

# Copy the required state
cp ~/.telegram-universal-bridge/.env ~/.telegram-universal-bridge/profiles/work/.env
cp ~/.telegram-universal-bridge/access.json ~/.telegram-universal-bridge/profiles/work/access.json
cp -R ~/.telegram-universal-bridge/approved ~/.telegram-universal-bridge/profiles/work/

# Optionally carry over queue / logs
cp -R ~/.telegram-universal-bridge/inbox ~/.telegram-universal-bridge/profiles/work/
cp -R ~/.telegram-universal-bridge/logs ~/.telegram-universal-bridge/profiles/work/

# Verify with the new profile
telegram-bridge --profile work status
```

#### Example: migrate one named profile to another

```sh
# Example: work -> ops
telegram-bridge profile create ops
cp ~/.telegram-universal-bridge/profiles/work/.env ~/.telegram-universal-bridge/profiles/ops/.env
cp ~/.telegram-universal-bridge/profiles/work/access.json ~/.telegram-universal-bridge/profiles/ops/access.json
cp -R ~/.telegram-universal-bridge/profiles/work/approved ~/.telegram-universal-bridge/profiles/ops/
cp -R ~/.telegram-universal-bridge/profiles/work/inbox ~/.telegram-universal-bridge/profiles/ops/
cp -R ~/.telegram-universal-bridge/profiles/work/logs ~/.telegram-universal-bridge/profiles/ops/

telegram-bridge --profile ops status
```

After verifying the new profile works, delete the old profile directory if you no longer need it. For safety, prefer `copy` over `move` on the first migration.

## Access control model

### DM policy

| Mode | Behavior |
|---|---|
| `pairing` (default) | Unknown senders receive a pairing code; operator approves via CLI |
| `allowlist` | Messages from non-allowlisted senders are silently dropped |
| `disabled` | All DMs are ignored |

### Groups

- Enable/disable per group
- `requireMention` (default: true) — only respond when the bot is mentioned
- `allowFrom` — restrict to specific users (empty means allow all)

### Pairing flow

```
Unknown user -> sends DM to bot
        |
Bot replies with 6-char pairing code (expires in 1 hour)
        |
Operator approves: telegram-bridge pair <code>
        |
User added to allowlist; subsequent messages are delivered to the agent
```

## Security

- Bot token stored in plaintext in `.env` (protected by file permission 0600)
- Filename sanitization: path traversal characters, null bytes, and consecutive dots are removed
- Sendable-path guard: prevents sending `.env` or `access.json` to external parties
- Atomic writes: temp file + rename to prevent partial writes
- Pairing codes: max 3 pending at once, max 2 replies per code

## Environment variables

| Variable | Description | Default |
|---|---|---|
| `TELEGRAM_BOT_TOKEN` | Telegram Bot API token | Read from `.env` |
| `TELEGRAM_BRIDGE_STATE_DIR` | State directory path | `~/.telegram-universal-bridge` |
| `TELEGRAM_ACCESS_MODE` | `dynamic` (live pairing) / `static` (snapshot at boot) | `dynamic` |

## Project structure

```
├── main.go                        # Entrypoint (serve, admin, check)
├── go.mod
├── Makefile
├── internal/
│   ├── types/types.go             # All type definitions
│   ├── core/
│   │   ├── access.go              # Access gating & pairing
│   │   ├── accessstore.go         # access.json persistence
│   │   ├── chunk.go               # Text chunking
│   │   ├── attachmentpolicy.go    # Filename sanitization & path guard
│   │   ├── envfile.go             # .env read/write
│   │   ├── inboxqueue.go          # Receipt builder & lease
│   │   ├── statepaths.go          # Path resolution
│   │   └── *_test.go              # Tests for each module
│   ├── telegram/client.go         # Telegram Bot API client
│   ├── bridge/poller.go           # Polling loop (Telegram -> inbox)
│   ├── mcp/
│   │   ├── server.go              # MCP stdio server (JSON-RPC 2.0)
│   │   └── handlers.go            # Tool handlers (7 tools)
│   ├── admin/cli.go               # Admin CLI commands
│   └── schemas/tools.go           # MCP tool definitions
└── Makefile                       # Build / test / cross-compile
```

## Implementation status

- [x] Type definitions and contracts
- [x] Core logic (access control, chunking, path safety)
- [x] Admin CLI (all commands)
- [x] State persistence (access.json, .env, queue directories)
- [x] Validation suite (`telegram-bridge check`)
- [x] Telegram Bot API client (long-polling, rate-limit retry)
- [x] Polling loop (Telegram -> inbox with access control)
- [x] MCP stdio server (JSON-RPC 2.0, 7 tool handlers)
- [x] `serve` subcommand with graceful shutdown

## License

MIT
