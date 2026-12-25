// xin-mcp：Xin Skill Vault 的本地只读 MCP server。
//
// 由编辑器 / CLI 以 stdio 子进程方式拉起：
//
//	{
//	  "mcpServers": {
//	    "xin-skill-vault": {
//	      "command": "C:\\...\\xinskillvault-mcp.exe"
//	    }
//	  }
//	}
//
// 构建必须是 console 子系统（不加 -H windowsgui），否则 stdout 没有可读管道。
// 不申请端口、不联网、不打开 vault.db、不取 vault.lock；只读 config.json 的 mcpAllowWrite 一个键。
// XIN_HOME 由主程序注入，指向数据根：便携版 <exe目录>/data，非便携版为用户家目录。
package main

import (
	"fmt"
	"log/slog"
	"os"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/mcpserver"
	"xinskillvault/internal/version"
)

func main() {
	// stdout 只允许 JSON-RPC 帧；所有日志强制走 stderr。
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})))

	opts := mcpserver.Options{
		Home:                os.Getenv(appdir.EnvXINHome),
		PromptRoot:          os.Getenv("XIN_PROMPT_ROOT"),
		Version:             version.AppVersion,
		ExposeAbsolutePaths: os.Getenv("XIN_MCP_EXPOSE_PATHS") == "1",
	}
	srv, err := mcpserver.New(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "xin-mcp: %v\n", err)
		os.Exit(1)
	}
	if err := srv.Serve(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "xin-mcp: %v\n", err)
		os.Exit(1)
	}
}
