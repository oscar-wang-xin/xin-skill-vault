package vault

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/ipc"
)

// McpDoctor 探测并握手本地 MCP server，给「配置 MCP」引导页用。
// 只探测同目录的 xinskillvault-mcp.exe（安装版与便携版都和主程序同目录），
// 不扫描 PATH、不下载、不启动常驻进程。握手固定发 4 帧：
// initialize、tools/list、list_skills、list_prompts。
// 这一步特意在主程序持有 vault.lock 独占锁时进行，用来证明 MCP 进程
// 不依赖主程序、不与锁冲突。超时 5 秒立刻结束子进程，绝不留后台进程。
func (s *Service) McpDoctor() (ipc.McpDoctorDTO, error) {
	out := ipc.McpDoctorDTO{}
	exe, err := os.Executable()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "无法确定主程序路径", err)
	}
	candidate := filepath.Join(filepath.Dir(exe), "xinskillvault-mcp.exe")
	out.ExePath = candidate
	out.ConfigSnippet = mcpClientConfigSnippet(candidate, s.paths.Home, s.paths.Portable)
	info, statErr := os.Stat(candidate)
	if statErr != nil || info.IsDir() {
		out.Error = "未找到 xinskillvault-mcp.exe（需与主程序放在同一目录）"
		return out, nil
	}
	out.Exists = true

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	stderr := &bytes.Buffer{}
	cmd := exec.CommandContext(ctx, candidate)
	cmd.Env = append(os.Environ(), "XIN_HOME="+s.paths.Home, "XIN_PROMPT_ROOT="+s.promptRoot())
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "无法启动 MCP 进程", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "无法读取 MCP 输出", err)
	}
	if err := cmd.Start(); err != nil {
		return out, ipc.Wrap(ipc.CodeIO, "无法启动 MCP 进程", err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()

	frames := []map[string]any{
		{"jsonrpc": "2.0", "id": 1, "method": "initialize", "params": map[string]any{"protocolVersion": "2025-06-18"}},
		{"jsonrpc": "2.0", "id": 2, "method": "tools/list"},
		{"jsonrpc": "2.0", "id": 3, "method": "tools/call", "params": map[string]any{"name": "list_skills", "arguments": map[string]any{"limit": 1}}},
		{"jsonrpc": "2.0", "id": 4, "method": "tools/call", "params": map[string]any{"name": "list_prompts", "arguments": map[string]any{"limit": 1}}},
	}
	var input bytes.Buffer
	for _, f := range frames {
		b, _ := json.Marshal(f)
		input.Write(b)
		input.WriteByte('\n')
	}
	if _, err := stdin.Write(input.Bytes()); err != nil {
		out.Error = "MCP 进程写入失败: " + err.Error()
		return out, nil
	}
	_ = stdin.Close()

	reader := bufio.NewReader(stdout)
	for i := range frames {
		line, readErr := reader.ReadBytes('\n')
		if readErr != nil {
			// stderr 首 3 行足够定位问题；不做脱敏以外的展开，避免泄露本机路径。
			detail := strings.TrimSpace(stderr.String())
			if detail != "" {
				lines := strings.Split(detail, "\n")
				if len(lines) > 3 {
					lines = lines[:3]
				}
				out.Error = "MCP 握手未完成: " + strings.Join(lines, " | ")
			} else {
				out.Error = "MCP 握手未完成: " + readErr.Error()
			}
			return out, nil
		}
		var resp struct {
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(line, &resp); err != nil {
			out.Error = "MCP 返回了非 JSON 内容"
			return out, nil
		}
		if len(resp.Error) > 0 {
			out.Error = "MCP 返回错误: " + string(resp.Error)
			return out, nil
		}
		if i == 1 {
			var r struct {
				Tools []json.RawMessage `json:"tools"`
			}
			if json.Unmarshal(resp.Result, &r) == nil {
				out.ToolCount = len(r.Tools)
			}
		}
		if i >= 2 {
			var r struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			}
			if json.Unmarshal(resp.Result, &r) == nil && len(r.Content) > 0 {
				var body struct {
					Total int `json:"total"`
				}
				if json.Unmarshal([]byte(r.Content[0].Text), &body) == nil {
					if i == 2 {
						out.SkillCount = body.Total
					} else {
						out.PromptCount = body.Total
					}
				}
			}
		}
	}
	out.OK = true
	return out, nil
}

// mcpClientConfigSnippet 生成给编辑器/CLI 用的 mcpServers 配置片段。
//
// 便携版数据根在 <exe目录>/data，MCP 子进程无法从用户家目录推出来，
// 因此必须带 env.XIN_HOME；非便携版保持只有 command 的简洁配置。
func mcpClientConfigSnippet(exePath, dataHome string, portable bool) string {
	entry := map[string]any{"command": strings.ReplaceAll(exePath, `\`, "/")}
	if portable && strings.TrimSpace(dataHome) != "" {
		// 统一用正斜杠（JSON 配置里 Windows 路径也写成 C:/...）：不依赖 filepath.ToSlash，
		// 它在非 Windows 上是空操作，Linux 上跑测试时反斜杠会留下来。
		entry["env"] = map[string]string{appdir.EnvXINHome: strings.ReplaceAll(filepath.Clean(dataHome), `\`, "/")}
	}
	cfg := map[string]any{"mcpServers": map[string]any{"xin-skill-vault": entry}}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return ""
	}
	return string(raw)
}
