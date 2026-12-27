// Package mcpserver 是一个本地只读的 MCP（Model Context Protocol）server。
//
// 设计约束（见 dev/plans/2026-12-25-mcp-server.md）：
//   - 仅 stdio（JSON-RPC 2.0，按行分隔），不申请端口、不联网、不要 token
//   - 纯文件读取，不碰 vault.db、不取 vault.lock、不 import filelock
//   - 权限白名单：技能库 + 提示词目录；枚举再匹配，绝不把入参拼进路径
package mcpserver

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"

	"xinskillvault/internal/errmsg"
)

const (
	// protocolVersion 是我们支持的最新版本。
	// 协商时不写死：客户端给什么版本就回什么版本，不认识的回落到这个。
	protocolVersion = "2025-06-18"
	serverName      = "xin-skill-vault"
)

// 方法名。
const (
	methodInitialize = "initialize"
	methodToolsList  = "tools/list"
	methodToolsCall  = "tools/call"
	methodPing       = "ping"
)

// JSON-RPC 错误码（规范内建 + MCP 扩展）。
const (
	codeParseError     = -32700
	codeInvalidRequest = -32600
	codeMethodNotFound = -32601
	codeInvalidParams  = -32602
	codeInternalError  = -32603
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// isNotification 返回 true 表示这条请求没有 id，按规范不回响应。
func (r rpcRequest) isNotification() bool {
	return len(r.ID) == 0 || string(r.ID) == "null"
}

type toolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResult struct {
	Content    []toolContent `json:"content"`
	IsError    bool          `json:"isError,omitempty"`
	Structured any           `json:"-"`
}

// Serve 在 stdin / stdout 上跑 stdio 循环，直到 EOF 或读错误。
//
// stdout 只允许写 JSON-RPC 帧：任何日志都必须走 stderr，否则客户端会解析失败。
func (s *Server) Serve(in io.Reader, out io.Writer) error {
	reader := bufio.NewReaderSize(in, 1024*1024)
	writer := bufio.NewWriter(out)
	defer writer.Flush()

	for {
		line, err := reader.ReadBytes('\n')
		if len(strings.TrimSpace(string(line))) > 0 {
			if resp := s.handleFrame(line); resp != nil {
				encoded, marshalErr := json.Marshal(resp)
				if marshalErr == nil {
					if _, writeErr := writer.Write(append(encoded, '\n')); writeErr != nil {
						return writeErr
					}
					_ = writer.Flush()
				}
			}
		}
		if err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
	}
}

func (s *Server) handleFrame(raw []byte) *rpcResponse {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      json.RawMessage("null"),
			Error:   &rpcError{Code: codeParseError, Message: "invalid JSON"},
		}
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return &rpcResponse{
			JSONRPC: "2.0",
			ID:      reqIDOrNull(req.ID),
			Error:   &rpcError{Code: codeInvalidRequest, Message: "invalid JSON-RPC request"},
		}
	}
	if req.isNotification() {
		// 通知不回响应；包括 notifications/initialized 这类握手通知。
		return nil
	}

	result, rpcErr := s.dispatch(req)
	resp := &rpcResponse{JSONRPC: "2.0", ID: reqIDOrNull(req.ID)}
	if rpcErr != nil {
		resp.Error = rpcErr
	} else {
		resp.Result = result
	}
	return resp
}

func reqIDOrNull(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("null")
	}
	return raw
}

func (s *Server) dispatch(req rpcRequest) (any, *rpcError) {
	switch req.Method {
	case methodInitialize:
		var params struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if len(req.Params) > 0 {
			if err := json.Unmarshal(req.Params, &params); err != nil {
				return nil, &rpcError{Code: codeInvalidParams, Message: "invalid initialize params"}
			}
		}
		version := params.ProtocolVersion
		if version == "" || !s.supportsVersion(version) {
			version = protocolVersion
		}
		return map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools": map[string]any{"listChanged": false},
			},
			"serverInfo": map[string]any{
				"name":    serverName,
				"version": s.version,
			},
		}, nil

	case methodPing:
		return map[string]any{}, nil

	case methodToolsList:
		return map[string]any{"tools": s.tools()}, nil

	case methodToolsCall:
		var params struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return nil, &rpcError{Code: codeInvalidParams, Message: "invalid tools/call params"}
		}
		args := map[string]any{}
		if len(params.Arguments) > 0 {
			if err := json.Unmarshal(params.Arguments, &args); err != nil {
				return nil, &rpcError{Code: codeInvalidParams, Message: "arguments must be an object"}
			}
		}
		res, err := s.callTool(params.Name, args)
		if err != nil {
			// 工具级错误按 MCP 规范放在 result.isError，而不是 JSON-RPC error；
			// 消息用 json.Marshal 编码，避免 %q 产出非法 JSON 转义。
			payload, _ := json.Marshal(map[string]string{"error": errmsg.Translate(err.Error())})
			return map[string]any{
				"content": []toolContent{{Type: "text", Text: string(payload)}},
				"isError": true,
			}, nil
		}
		return res, nil

	default:
		// 规范里「不支持的方法」必须回 -32601，不能沉默——沉默会让客户端等超时。
		return nil, &rpcError{Code: codeMethodNotFound, Message: "method not found: " + req.Method}
	}
}

// supportsVersion 声明我们认识的协议版本。v1 只实现 initialize/tools/list/tools/call，
// 这些在 2024-11-05 及之后的版本里语义一致。
func (s *Server) supportsVersion(v string) bool {
	switch v {
	case "2024-11-05", "2025-03-26", "2025-06-18":
		return true
	default:
		return false
	}
}
