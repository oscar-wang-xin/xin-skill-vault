package vault

import (
	"encoding/json"
	"strings"
	"testing"
)

// P0-2：便携版客户端配置片段必须带 env.XIN_HOME（绝对路径），非便携版保持简洁。
func TestMcpClientConfigSnippetPortableVsNormal(t *testing.T) {
	exe := `C:\Program Files\Xin Skill Vault\xinskillvault-mcp.exe`
	data := `C:\Program Files\Xin Skill Vault\data`

	portable := mcpClientConfigSnippet(exe, data, true)
	var parsed map[string]any
	if err := json.Unmarshal([]byte(portable), &parsed); err != nil {
		t.Fatalf("portable snippet is not valid JSON: %v", err)
	}
	entry := parsed["mcpServers"].(map[string]any)["xin-skill-vault"].(map[string]any)
	if entry["command"] != strings.ReplaceAll(exe, `\`, "/") {
		t.Fatalf("command = %v", entry["command"])
	}
	env, ok := entry["env"].(map[string]any)
	if !ok || env["XIN_HOME"] != strings.ReplaceAll(data, `\`, "/") {
		t.Fatalf("portable snippet missing XIN_HOME: %v", entry)
	}

	normal := mcpClientConfigSnippet(exe, `C:\Users\me`, false)
	var parsedNormal map[string]any
	if err := json.Unmarshal([]byte(normal), &parsedNormal); err != nil {
		t.Fatal(err)
	}
	normalEntry := parsedNormal["mcpServers"].(map[string]any)["xin-skill-vault"].(map[string]any)
	if _, exists := normalEntry["env"]; exists {
		t.Fatalf("non-portable snippet should stay minimal: %v", normalEntry)
	}
}
