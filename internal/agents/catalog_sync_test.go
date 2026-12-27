package agents

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// 清单单一事实：Go Entries、前端 ROWS、两份 README 必须同步，
// 防止新增 Agent 时只改了一处导致界面、扫描与文档不一致。
func TestCatalogSynchronizedAcrossFrontendAndReadme(t *testing.T) {
	var goIDs, goPaths []string
	for _, e := range Entries {
		goIDs = append(goIDs, e.ID)
		goPaths = append(goPaths, e.Path)
	}

	front, err := os.ReadFile(filepath.Join("..", "..", "frontend", "src", "lib", "agent-catalog.ts"))
	if err != nil {
		t.Fatal(err)
	}
	start := strings.Index(string(front), "const ROWS: Row[] = [")
	if start < 0 {
		t.Fatal("frontend ROWS not found")
	}
	body := string(front)[start:]
	end := strings.Index(body, "\n];")
	if end < 0 {
		t.Fatal("frontend ROWS end not found")
	}
	body = body[:end]
	rowRe := regexp.MustCompile(`^\s*\["([^"]+)",\s*"([^"]+)",\s*"([^"]+)",\s*"[^"]+",\s*"[^"]+"\],`)
	var frontIDs, frontPaths []string
	for _, line := range strings.Split(body, "\n") {
		m := rowRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		frontIDs = append(frontIDs, m[1])
		frontPaths = append(frontPaths, m[3])
	}
	if len(frontIDs) != len(goIDs) {
		t.Fatalf("frontend ROWS = %d, Go Entries = %d", len(frontIDs), len(goIDs))
	}
	for i := range goIDs {
		if frontIDs[i] != goIDs[i] || frontPaths[i] != goPaths[i] {
			t.Fatalf("row %d mismatch: Go=(%s,%s) frontend=(%s,%s)", i, goIDs[i], goPaths[i], frontIDs[i], frontPaths[i])
		}
	}

	for _, name := range []string{"README.md", "README.zh-CN.md"} {
		data, err := os.ReadFile(filepath.Join("..", "..", name))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		titleRe := regexp.MustCompile(`(?m)^#### (?:Auto-detected agents \((\d+)\)|可自动扫描的 Agent（共 (\d+) 个）)`)
		m := titleRe.FindStringSubmatch(text)
		if m == nil {
			t.Fatalf("%s: agent count title not found", name)
		}
		num := m[1]
		if num == "" {
			num = m[2]
		}
		got, err := strconv.Atoi(num)
		if err != nil || got != len(goIDs) {
			t.Fatalf("%s: title says %d, Go Entries = %d", name, got, len(goIDs))
		}
		idRe := regexp.MustCompile("`(" + strings.Join(goIDs, "|") + ")`")
		seen := map[string]bool{}
		for _, hit := range idRe.FindAllStringSubmatch(text, -1) {
			seen[hit[1]] = true
		}
		for _, id := range goIDs {
			if !seen[id] {
				t.Fatalf("%s: missing agent id %q in table", name, id)
			}
		}
	}
}
