package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"sync"

	"github.com/shinshin86/telegram-universal-bridge-go/internal/core"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/schemas"
	"github.com/shinshin86/telegram-universal-bridge-go/internal/telegram"
)

const (
	jsonRPCVersion   = "2.0"
	mcpProtocol      = "2024-11-05"
	mcpServerName    = "telegram-bridge"
	mcpServerVersion = "0.1.0"
	maxScanTokenSize = 1024 * 1024
)

type jsonRPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type jsonRPCResponse struct {
	JSONRPC string    `json:"jsonrpc"`
	ID      any       `json:"id"`
	Result  any       `json:"result,omitempty"`
	Error   *rpcError `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolResult struct {
	Content []contentBlock `json:"content"`
	IsError bool           `json:"isError,omitempty"`
}

type contentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolEntry struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type Server struct {
	client *telegram.Client
	paths  core.BridgePaths
	reader *bufio.Scanner
	writer io.Writer
	mu     sync.Mutex
}

func NewServer(client *telegram.Client, paths core.BridgePaths, stdin io.Reader, stdout io.Writer) *Server {
	scanner := bufio.NewScanner(stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), maxScanTokenSize)

	return &Server{
		client: client,
		paths:  paths,
		reader: scanner,
		writer: stdout,
	}
}

func (s *Server) Serve(ctx context.Context) error {
	for s.reader.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		resp := s.handleRequest(ctx, s.reader.Bytes())
		if resp == nil {
			continue
		}
		if err := s.writeResponse(resp); err != nil {
			return err
		}
	}

	if err := s.reader.Err(); err != nil {
		return err
	}

	return nil
}

func (s *Server) handleRequest(ctx context.Context, raw []byte) *jsonRPCResponse {
	var req jsonRPCRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return &jsonRPCResponse{
			JSONRPC: jsonRPCVersion,
			Error: &rpcError{
				Code:    -32700,
				Message: "Parse error",
			},
		}
	}

	if req.JSONRPC != "" && req.JSONRPC != jsonRPCVersion {
		return &jsonRPCResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Error: &rpcError{
				Code:    -32600,
				Message: "Invalid Request",
			},
		}
	}

	switch req.Method {
	case "initialize":
		resp := &jsonRPCResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result: map[string]any{
				"protocolVersion": mcpProtocol,
				"capabilities": map[string]any{
					"tools": map[string]any{},
				},
				"serverInfo": map[string]any{
					"name":    mcpServerName,
					"version": mcpServerVersion,
				},
			},
		}
		if req.ID == nil {
			return nil
		}
		return resp
	case "notifications/initialized":
		return nil
	case "tools/list":
		resp := &jsonRPCResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result: map[string]any{
				"tools": allTools(),
			},
		}
		if req.ID == nil {
			return nil
		}
		return resp
	case "tools/call":
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &params); err != nil {
				resp := &jsonRPCResponse{
					JSONRPC: jsonRPCVersion,
					ID:      req.ID,
					Result:  errorToolResult("invalid tools/call params: %v", err),
				}
				if req.ID == nil {
					return nil
				}
				return resp
			}
		}
		if params.Name == "" {
			resp := &jsonRPCResponse{
				JSONRPC: jsonRPCVersion,
				ID:      req.ID,
				Result:  errorToolResult("missing tool name"),
			}
			if req.ID == nil {
				return nil
			}
			return resp
		}
		resp := &jsonRPCResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result:  s.handleToolCall(ctx, params.Name, params.Arguments),
		}
		if req.ID == nil {
			return nil
		}
		return resp
	case "shutdown":
		resp := &jsonRPCResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Result:  map[string]any{},
		}
		if req.ID == nil {
			return nil
		}
		return resp
	default:
		resp := &jsonRPCResponse{
			JSONRPC: jsonRPCVersion,
			ID:      req.ID,
			Error: &rpcError{
				Code:    -32601,
				Message: "Method not found",
			},
		}
		if req.ID == nil {
			return nil
		}
		return resp
	}
}

func (s *Server) writeResponse(resp *jsonRPCResponse) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, err := json.Marshal(resp)
	if err != nil {
		return err
	}

	if _, err := s.writer.Write(append(data, '\n')); err != nil {
		return err
	}

	return nil
}

func allTools() []toolEntry {
	tools := make([]toolEntry, 0, len(schemas.ToolDefinitions))
	for _, tool := range schemas.ToolDefinitions {
		tools = append(tools, toolEntry{
			Name:        tool.Name,
			Description: tool.Description,
			InputSchema: tool.InputSchema,
		})
	}
	return tools
}
