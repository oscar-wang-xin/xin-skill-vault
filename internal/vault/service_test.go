package vault

import (
	"archive/zip"
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"xinskillvault/internal/appdir"
	"xinskillvault/internal/config"
	"xinskillvault/internal/fsx"
	"xinskillvault/internal/ipc"
	"xinskillvault/internal/version"
)

func isolateReleaseRepo(t *testing.T) {
	t.Helper()
	old := version.ReleaseRepo
	version.ReleaseRepo = ""
	t.Cleanup(func() { version.ReleaseRepo = old })
}

func TestStartupDoesNotTouchSkills(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	ping := svc.Ping()
	if !ping.OK {
		t.Fatalf("ping not ok: %+v", ping)
	}
	if ping.SkillsExists {
		t.Fatal("skills dir should not exist in temp home")
	}
	// 具体版本随迁移增长，这里只要求迁移确实跑过。
	if ping.SchemaVersion <= 0 {
		t.Fatalf("schema = %d, want a migrated database", ping.SchemaVersion)
	}
	if ping.AppDir != paths.AppDir {
		t.Fatalf("app dir = %q, want %q", ping.AppDir, paths.AppDir)
	}

	items, err := svc.ListSkills(ipc.ListSkillsRequest{Status: "all", Sort: "name", Dir: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("empty db should list 0 skills, got %d", len(items))
	}
}

func TestExistingSkillsAreNotModified(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	skillDir := filepath.Join(paths.Skills, "demo")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	skillFile := filepath.Join(skillDir, "SKILL.md")
	content := []byte(`---
name: demo
description: keep me
---

body
`)
	if err := os.WriteFile(skillFile, content, 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if !svc.Ping().SkillsExists {
		t.Fatal("skills dir should be detected")
	}
	got, err := os.ReadFile(skillFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(content) {
		t.Fatal("startup must not modify existing skills")
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "demo", "extra")); !os.IsNotExist(err) {
		t.Fatal("startup must not create files inside skills")
	}
}

func TestListSkillsFiltersAndSorts(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	now := "2026-11-26T20:00:00Z"
	if _, err := svc.conn.Exec(`INSERT INTO agents(id,name,path,kind,enabled,detected,writable) VALUES('a1','Agent','~/.a/skills','system',1,1,1)`); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.conn.Exec(`INSERT INTO skills(id,slug,name,description,version,source,path,enabled,size_bytes,file_count,created_at,updated_at) VALUES
		('s1','alpha','Alpha','first','1.0.0','manual','~/.xin/skills/alpha',1,100,1,?,?),
		('s2','beta','Beta','second','1.0.0','manual','~/.xin/skills/beta',0,200,1,?,?)`, now, now, now, now); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.conn.Exec(`INSERT INTO skill_agents(skill_id,agent_id,mode,target_path,installed_at) VALUES('s1','a1','link','~/.a/skills/alpha',?)`, now); err != nil {
		t.Fatal(err)
	}

	all, err := svc.ListSkills(ipc.ListSkillsRequest{Status: "all", Sort: "size", Dir: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || all[0].Slug != "beta" {
		t.Fatalf("sort by size desc failed: %+v", all)
	}

	distributed, err := svc.ListSkills(ipc.ListSkillsRequest{Status: "distributed", Sort: "name", Dir: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(distributed) != 1 || distributed[0].Slug != "alpha" || len(distributed[0].Agents) != 1 {
		t.Fatalf("distributed filter failed: %+v", distributed)
	}

	searched, err := svc.ListSkills(ipc.ListSkillsRequest{Query: "second", Status: "all", Sort: "name", Dir: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(searched) != 1 || searched[0].Slug != "beta" {
		t.Fatalf("search failed: %+v", searched)
	}
}

func TestScanIndexesAndCleansSkills(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	mk := func(slug, name, desc string) {
		dir := filepath.Join(paths.Skills, slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := "---\nname: " + name + "\ndescription: " + desc + "\nversion: 1.0.0\n---\n\nbody\n"
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mk("alpha", "Alpha", "first")
	mk("beta", "Beta", "second")
	mk("draft-skip", "Draft", "ignored")
	if err := os.MkdirAll(filepath.Join(paths.Skills, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	svc.cfg.IgnoreRules = "draft-*"
	defer svc.ServiceShutdown()

	first, err := svc.ScanSkills()
	if err != nil {
		t.Fatal(err)
	}
	if first.Total != 2 || first.Added != 2 || first.Updated != 0 || first.Removed != 0 {
		t.Fatalf("first scan = %+v", first)
	}

	// 内容不变时是更新，不新增
	second, err := svc.ScanSkills()
	if err != nil {
		t.Fatal(err)
	}
	if second.Added != 0 || second.Updated != 2 {
		t.Fatalf("second scan = %+v", second)
	}

	// 删除一个目录（临时 fixture）后，索引应清理，但其他技能文件不动
	if err := os.RemoveAll(filepath.Join(paths.Skills, "beta")); err != nil {
		t.Fatal(err)
	}
	third, err := svc.ScanSkills()
	if err != nil {
		t.Fatal(err)
	}
	if third.Removed != 1 {
		t.Fatalf("third scan = %+v", third)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Status: "all", Sort: "name", Dir: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Slug != "alpha" {
		t.Fatalf("list after scan = %+v", list)
	}
	content, err := os.ReadFile(filepath.Join(paths.Skills, "alpha", "SKILL.md"))
	if err != nil || !strings.Contains(string(content), "name: Alpha") {
		t.Fatalf("skill file changed: %v", err)
	}
}

func BenchmarkScanSkills(b *testing.B) {
	home := b.TempDir()
	paths := appdir.At(home)
	for i := 0; i < 1000; i++ {
		dir := filepath.Join(paths.Skills, fmt.Sprintf("skill-%04d", i))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			b.Fatal(err)
		}
		body := fmt.Sprintf("---\nname: Skill %d\ndescription: fixture\nversion: 1.0.0\n---\n\nbody\n", i)
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
			b.Fatal(err)
		}
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		b.Fatal(err)
	}
	defer svc.ServiceShutdown()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := svc.ScanSkills(); err != nil {
			b.Fatal(err)
		}
	}
}

func TestDetectDistributeAndSkip(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(paths.Skills, "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nname: Alpha\ndescription: first\nversion: 1.0.0\n---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	targetDir := filepath.Join(t.TempDir(), "agent skills")
	statuses := svc.DetectAgents([]string{targetDir, "~/definitely-not-here"})
	if len(statuses) != 2 || statuses[0].Exists || statuses[1].Exists {
		t.Fatalf("unexpected detect: %+v", statuses)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	statuses = svc.DetectAgents([]string{targetDir})
	if len(statuses) != 1 || !statuses[0].Exists || !statuses[0].IsDir || !statuses[0].Writable {
		t.Fatalf("unexpected detect after mkdir: %+v", statuses)
	}

	req := ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "demo", Name: "Demo", Path: targetDir}},
		Mode:     "link",
	}
	first, err := svc.Distribute(req)
	if err != nil {
		t.Fatal(err)
	}
	if first.Distributed != 1 || first.Skipped != 0 || len(first.Errors) != 0 {
		t.Fatalf("first distribute = %+v", first)
	}
	content, err := os.ReadFile(filepath.Join(targetDir, "alpha", "SKILL.md"))
	if err != nil || !strings.Contains(string(content), "name: Alpha") {
		t.Fatalf("target content wrong: %v", err)
	}

	second, err := svc.Distribute(req)
	if err != nil {
		t.Fatal(err)
	}
	if second.Distributed != 0 || second.Skipped != 1 {
		t.Fatalf("second distribute = %+v", second)
	}

	bad := req
	bad.Targets = []ipc.DistributeTarget{{ID: "bad", Name: "Bad", Path: paths.Skills}}
	rejected, err := svc.Distribute(bad)
	if err != nil {
		t.Fatal(err)
	}
	if len(rejected.Errors) != 1 || rejected.Distributed != 0 {
		t.Fatalf("inside-root target should be rejected: %+v", rejected)
	}
}

func TestDistributeCopy(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(paths.Skills, "alpha")
	if err := os.MkdirAll(filepath.Join(dir, "extra"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(`---
name: Manual
---
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extra", "note.txt"), []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	targetDir := filepath.Join(t.TempDir(), "copy-target")
	result, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "demo", Name: "Demo", Path: targetDir}},
		Mode:     "copy",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Distributed != 1 || len(result.Errors) != 0 {
		t.Fatalf("copy distribute = %+v", result)
	}
	content, err := os.ReadFile(filepath.Join(targetDir, "alpha", "extra", "note.txt"))
	if err != nil || string(content) != "keep" {
		t.Fatalf("copied file wrong: %v", err)
	}
}

func TestLinkModeSetting(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if got := svc.GetLinkMode(); got != "junction" {
		t.Fatalf("default link mode = %q", got)
	}
	if err := svc.SetLinkMode("symlink"); err != nil {
		t.Fatal(err)
	}
	if got := svc.GetLinkMode(); got != "symlink" {
		t.Fatalf("link mode = %q", got)
	}
	cfg, err := config.Load(paths.ConfigFile, paths.Prompts)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.LinkMode != "symlink" {
		t.Fatalf("persisted link mode = %q", cfg.LinkMode)
	}
	if err := svc.SetLinkMode("bad"); err == nil {
		t.Fatal("invalid link mode should fail")
	}
}

func TestRemoveDistribution(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(paths.Skills, "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(`---
name: Manual
---
`), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	targetDir := filepath.Join(t.TempDir(), "agent-skills")
	result, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "demo", Name: "Demo", Path: targetDir}},
		Mode:     "link",
	})
	if err != nil || result.Distributed != 1 {
		t.Fatalf("distribute: %+v %v", result, err)
	}
	target := filepath.Join(targetDir, "alpha")
	if _, err := os.Lstat(target); err != nil {
		t.Fatal(err)
	}

	removed, err := svc.RemoveDistribution(ipc.RemoveDistributionRequest{SkillIDs: []string{"sk_alpha"}, AgentID: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if removed.Removed != 1 || len(removed.Errors) != 0 {
		t.Fatalf("remove: %+v", removed)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("target still exists: %v", err)
	}
	// 源技能不能被移除
	if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
		t.Fatal("source skill was removed")
	}
	var count int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM skill_agents").Scan(&count); err != nil || count != 0 {
		t.Fatalf("relations = %d, err = %v", count, err)
	}
}

func TestRemoveDistributionDeletesCopy(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(paths.Skills, "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: Alpha\n---\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	targetDir := filepath.Join(t.TempDir(), "agent-skills")
	req := ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "demo", Name: "Demo", Path: targetDir}},
		Mode:     "copy",
	}
	if _, err := svc.Distribute(req); err != nil {
		t.Fatal(err)
	}

	target := filepath.Join(targetDir, "alpha")
	removed, err := svc.RemoveDistribution(ipc.RemoveDistributionRequest{SkillIDs: []string{"sk_alpha"}, AgentID: "demo"})
	if err != nil {
		t.Fatal(err)
	}
	if removed.Removed != 1 {
		t.Fatalf("remove copy = %+v", removed)
	}
	if _, err := os.Lstat(target); !os.IsNotExist(err) {
		t.Fatalf("copy target still exists: %v", err)
	}
}
func makeSkillZip(t *testing.T, files map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "skill.zip")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, body := range files {
		entry, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}
func TestInstallAndUninstallMarketSkill(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	archive := makeSkillZip(t, map[string]string{
		"demo/SKILL.md": `---
name: Demo Market
description: from zip
version: 2.0.0
---

body
`,
		"demo/notes.md": "hello",
	})
	installed, err := svc.InstallArchive(ipc.InstallArchiveRequest{
		ArchivePath: archive, Slug: "demo-market", Version: "2.0.0", SourceURL: "https://example.com/demo.zip",
	})
	if err != nil {
		t.Fatal(err)
	}
	if installed.Slug != "demo-market" || installed.Files != 2 {
		t.Fatalf("install = %+v", installed)
	}
	var source, name string
	if err := svc.conn.QueryRow("SELECT source, name FROM skills WHERE slug = ?", "demo-market").Scan(&source, &name); err != nil {
		t.Fatal(err)
	}
	if source != "market" || name != "Demo Market" {
		t.Fatalf("db source/name = %s/%s", source, name)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "demo-market", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	// 分发后再卸载，链接必须被移除
	targetDir := filepath.Join(t.TempDir(), "agent")
	if _, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_demo-market"},
		Targets:  []ipc.DistributeTarget{{ID: "demo", Name: "Demo", Path: targetDir}},
		Mode:     "link",
	}); err != nil {
		t.Fatal(err)
	}

	removed, err := svc.UninstallSkill("sk_demo-market")
	if err != nil {
		t.Fatal(err)
	}
	if removed.Removed < 1 || len(removed.Errors) != 0 {
		t.Fatalf("uninstall = %+v", removed)
	}
	if _, err := os.Lstat(filepath.Join(targetDir, "demo-market")); !os.IsNotExist(err) {
		t.Fatalf("distribution target still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "demo-market")); !os.IsNotExist(err) {
		t.Fatalf("skill dir still exists: %v", err)
	}
}

func TestUninstallRejectsManualSkill(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(paths.Skills, "manual")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(`---
name: Manual
---
`), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UninstallSkill("sk_manual"); err == nil {
		t.Fatal("manual skill must not be uninstalled")
	}
}

func TestInstallFromURL(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	archive := makeSkillZip(t, map[string]string{
		"skill/SKILL.md": `---
name: URL Skill
version: 1.0.0
---
`,
	})
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/skill.zip" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		_, _ = w.Write(data)
	}))
	defer server.Close()

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	result, err := svc.InstallFromURL(ipc.InstallURLRequest{
		URL: server.URL + "/skill.zip", Slug: "url-skill", Version: "1.0.0", SourceURL: server.URL + "/skill.zip",
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Slug != "url-skill" {
		t.Fatalf("install = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "url-skill", "SKILL.md")); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.InstallFromURL(ipc.InstallURLRequest{URL: server.URL + "/missing.zip", Slug: "missing"}); err == nil {
		t.Fatal("expected 404 error")
	}
	if _, err := svc.InstallFromURL(ipc.InstallURLRequest{URL: "http://example.com/skill.zip"}); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("want HTTPS-only error, got %v", err)
	}
}

func TestListMarketAndCache(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"Local Market","skills":[{"slug":"demo","name":"Demo","version":"1.0.0","downloadUrl":"https://example.com/demo.zip"}]}`))
	}))
	defer server.Close()

	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	first, err := svc.ListMarket(ipc.MarketListRequest{SourceURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Items) != 1 || first.Items[0].Slug != "demo" || first.Cached {
		t.Fatalf("first market = %+v", first)
	}
	second, err := svc.ListMarket(ipc.MarketListRequest{SourceURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Items) != 1 || !second.Cached {
		t.Fatalf("cached market = %+v", second)
	}

	server.Close()
	stale, err := svc.ListMarket(ipc.MarketListRequest{SourceURL: server.URL, Refresh: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(stale.Items) != 1 || !stale.Stale {
		t.Fatalf("stale market = %+v", stale)
	}
}

func TestMarketSourcesPersistence(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if got := svc.GetMarketSources(); len(got) != 1 || got[0].Name != "skills.sh" || got[0].Kind != "skills.sh" {
		t.Fatalf("default sources = %+v", got)
	}
	saved, err := svc.SetMarketSources([]ipc.MarketSourceDTO{
		{ID: "a", Name: "A", URL: "https://example.com/index.json", Kind: "json", Enabled: true},
		{ID: "b", Name: "B", URL: "https://example.com/b", Kind: "unknown", Enabled: false},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || saved[1].Kind != "json" || saved[1].Priority != 2 {
		t.Fatalf("saved = %+v", saved)
	}
	cfg, err := config.Load(paths.ConfigFile, paths.Prompts)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.MarketSources) != 2 || cfg.MarketSources[0].Name != "A" {
		t.Fatalf("persisted = %+v", cfg.MarketSources)
	}
	if _, err := svc.SetMarketSources([]ipc.MarketSourceDTO{{ID: "x", Name: "X", URL: "ftp://x"}}); err == nil {
		t.Fatal("invalid scheme should fail")
	}
}

func TestProjectCRUD(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	skillDir := filepath.Join(paths.Skills, "alpha")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(`---
name: Alpha
---
`), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Demo Project", Path: filepath.Join(home, "project")})
	if err != nil {
		t.Fatal(err)
	}
	if project.ID == "" || project.Path == "" {
		t.Fatalf("project = %+v", project)
	}
	list, err := svc.ListProjects()
	if err != nil || len(list) != 1 || list[0].Name != "Demo Project" {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	updated, err := svc.UpdateProject(ipc.UpdateProjectRequest{ID: project.ID, Name: "Renamed"})
	if err != nil || updated.Name != "Renamed" {
		t.Fatalf("update = %+v, err = %v", updated, err)
	}
	if _, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Renamed", Path: filepath.Join(home, "other")}); err == nil {
		t.Fatal("duplicate name should fail")
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code", "codex"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectSkills(project.ID, []ipc.ProjectSkillDTO{{SkillID: "sk_alpha", Mode: "copy"}}); err != nil {
		t.Fatal(err)
	}
	list, err = svc.ListProjects()
	if err != nil || len(list) != 1 || len(list[0].Agents) != 2 || len(list[0].Skills) != 1 {
		t.Fatalf("relations = %+v, err = %v", list, err)
	}
	if err := svc.DeleteProject(project.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = svc.ListProjects()
	if len(list) != 0 {
		t.Fatalf("project not deleted: %+v", list)
	}
}

func TestProjectDistribution(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	skillDir := filepath.Join(paths.Skills, "alpha")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte(`---
name: Alpha
---
`), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	projectPath := filepath.Join(home, "project")
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "P", Path: projectPath})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code", "agents"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_alpha"}, Mode: "link"})
	if err != nil {
		t.Fatal(err)
	}
	if result.Distributed != 2 || len(result.Errors) != 0 {
		t.Fatalf("project distribute = %+v", result)
	}
	for _, path := range []string{
		filepath.Join(projectPath, ".claude", "skills", "alpha", "SKILL.md"),
		filepath.Join(projectPath, ".agents", "skills", "alpha", "SKILL.md"),
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("missing project target %s: %v", path, err)
		}
	}
	var count int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM project_distributions").Scan(&count); err != nil || count != 2 {
		t.Fatalf("project distributions = %d, err = %v", count, err)
	}

	removed, err := svc.RemoveProjectDistribution(ipc.ProjectRemoveRequest{ProjectID: project.ID, SkillIDs: []string{"sk_alpha"}})
	if err != nil {
		t.Fatal(err)
	}
	if removed.Removed != 2 {
		t.Fatalf("project remove = %+v", removed)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Fatalf("target still exists: %v", err)
	}

	// 重新分发后删除项目：安装件清掉，项目目录保留
	if _, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_alpha"}, Mode: "link"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteProject(project.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Fatalf("project target survived delete: %v", err)
	}
	if _, err := os.Stat(projectPath); err != nil {
		t.Fatalf("project directory should remain: %v", err)
	}
}

func TestPromptCRUD(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "Demo Prompt", Category: "写作", Body: "body v1", Tags: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == "" || created.Version != 1 || len(created.Versions) != 1 {
		t.Fatalf("created = %+v", created)
	}
	promptFile := filepath.Join(paths.Prompts, "写作", created.ID+"-v1.md")
	if data, err := os.ReadFile(promptFile); err != nil || !strings.Contains(string(data), "title: Demo Prompt") {
		t.Fatalf("prompt file missing: %v", err)
	}
	updated, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{ID: created.ID, Title: "Demo Prompt", Category: "写作", Body: "body v2", Tags: []string{"a", "b"}, Note: "改稿", NewVersion: true})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Version != 2 || len(updated.Versions) != 2 {
		t.Fatalf("updated = %+v", updated)
	}
	if _, err := os.Stat(filepath.Join(paths.Prompts, "写作", created.ID+"-v2.md")); err != nil {
		t.Fatalf("v2 file missing: %v", err)
	}
	list, err := svc.ListPrompts()
	if err != nil || len(list) != 1 || list[0].Body != "body v2" {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if err := svc.DeletePrompt(created.ID); err != nil {
		t.Fatal(err)
	}
	list, _ = svc.ListPrompts()
	if len(list) != 0 {
		t.Fatalf("prompt not deleted: %+v", list)
	}
}

func TestDeletePromptVersion(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	created, err := svc.CreatePrompt(ipc.CreatePromptRequest{Title: "P", Category: "写作", Body: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := svc.UpdatePrompt(ipc.UpdatePromptRequest{ID: created.ID, Title: "P", Category: "写作", Body: "v2", NewVersion: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Prompts, "写作", created.ID+"-v2.md")); err != nil {
		t.Fatal(err)
	}
	after, err := svc.DeletePromptVersion(ipc.DeletePromptVersionRequest{PromptID: created.ID, Tag: "v2"})
	if err != nil {
		t.Fatal(err)
	}
	if after.Version != 1 || len(after.Versions) != 1 {
		t.Fatalf("after delete = %+v", after)
	}
	if _, err := os.Stat(filepath.Join(paths.Prompts, "写作", created.ID+"-v2.md")); !os.IsNotExist(err) {
		t.Fatalf("v2 file still exists: %v", err)
	}
	if _, err := svc.DeletePromptVersion(ipc.DeletePromptVersionRequest{PromptID: created.ID, Tag: "v1"}); err == nil {
		t.Fatal("last version should not be deleted")
	}
	_ = updated
}

func TestAppConfigPersistence(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	cfg := svc.GetConfig()
	if cfg.DistributeMode != "link" || cfg.ConflictBehavior != "ask" || cfg.LinkMode != "junction" {
		t.Fatalf("defaults = %+v", cfg)
	}
	cfg.PromptRoot = "~/custom-prompts"
	cfg.DistributeMode = "copy"
	cfg.ConflictBehavior = "skip"
	cfg.DriftBehavior = "overwrite"
	cfg.IgnoreRules = ".git, tmp"
	cfg.BatchAbort = true
	if _, err := svc.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := config.Load(paths.ConfigFile, paths.Prompts)
	if err != nil {
		t.Fatal(err)
	}
	if got.DistributeMode != "copy" || got.ConflictBehavior != "skip" || !got.BatchAbort || got.PromptRoot != "~/custom-prompts" {
		t.Fatalf("persisted = %+v", got)
	}
	bad := svc.GetConfig()
	bad.DistributeMode = "weird"
	bad.ConflictBehavior = "weird"
	normalized, err := svc.SaveConfig(bad)
	if err != nil {
		t.Fatal(err)
	}
	if normalized.DistributeMode != "link" || normalized.ConflictBehavior != "ask" {
		t.Fatalf("normalized = %+v", normalized)
	}
}

func TestDistributeConflictPolicy(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(paths.Skills, "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(`---
name: Alpha
---
`), 0o644); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	targetDir := filepath.Join(t.TempDir(), "agent")
	dest := filepath.Join(targetDir, "alpha")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	req := ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "demo", Name: "Demo", Path: targetDir}},
		Mode:     "link",
	}
	svc.cfg.ConflictBehavior = "skip"
	skipped, err := svc.Distribute(req)
	if err != nil || skipped.Skipped != 1 || skipped.Distributed != 0 {
		t.Fatalf("skip = %+v, err = %v", skipped, err)
	}
	svc.cfg.ConflictBehavior = "overwrite"
	overwritten, err := svc.Distribute(req)
	if err != nil || overwritten.Distributed != 1 {
		t.Fatalf("overwrite = %+v, err = %v", overwritten, err)
	}
	if _, err := os.Stat(filepath.Join(dest, "SKILL.md")); err != nil {
		t.Fatalf("target not replaced: %v", err)
	}
}

func TestCheckUpdate(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v9.0.0","html_url":"https://example.com/release","body":"notes","published_at":"2026-11-27T00:00:00Z","assets":[{"name":"XinSkillVault-9.0.0-linux.tar.gz","browser_download_url":"https://example.com/linux.tar.gz","size":10},{"name":"XinSkillVault-9.0.0-setup.exe","browser_download_url":"https://example.com/setup.exe","size":1234}]}`))
	}))
	defer server.Close()
	info, err := svc.checkUpdateAt(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !info.HasUpdate || info.Latest != "v9.0.0" || info.URL == "" {
		t.Fatalf("update = %+v", info)
	}
	if info.DownloadURL != "https://example.com/setup.exe" || info.AssetName != "XinSkillVault-9.0.0-setup.exe" || info.AssetSize != 1234 {
		t.Fatalf("asset = %+v", info)
	}

	notFound := httptest.NewServer(http.NotFoundHandler())
	defer notFound.Close()
	info, err = svc.checkUpdateAt(context.Background(), notFound.URL)
	if err != nil || info.HasUpdate {
		t.Fatalf("404 = %+v, err = %v", info, err)
	}
}

func TestEmptyTrash(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if err := os.MkdirAll(filepath.Join(paths.AppDir, "trash", "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.AppDir, "trash", "a", "x"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(paths.AppDir, "trash", "b"), 0o755); err != nil {
		t.Fatal(err)
	}
	stats, err := svc.TrashStats()
	if err != nil || stats.Count != 2 || stats.Bytes != 1 {
		t.Fatalf("stats = %+v, err = %v", stats, err)
	}
	removed, err := svc.EmptyTrash()
	if err != nil || removed != 2 {
		t.Fatalf("removed = %d, err = %v", removed, err)
	}
	entries, _ := os.ReadDir(filepath.Join(paths.AppDir, "trash"))
	if len(entries) != 0 {
		t.Fatalf("trash not empty: %d", len(entries))
	}
}

func TestScanReconcilesDeletedDistribution(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "alpha")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	agentRoot := filepath.Join(home, "agent-skills")
	if _, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "agent-test", Name: "Test", Path: agentRoot, Kind: "agent"}},
		Mode:     "copy",
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(agentRoot, "alpha")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 || len(list[0].Agents) != 0 {
		t.Fatalf("list after reconcile = %+v, err = %v", list, err)
	}
}

func TestDistributeOverwriteExisting(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "alpha")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	agentRoot := filepath.Join(home, "agent-skills")
	req := ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "agent-test", Name: "Test", Path: agentRoot, Kind: "agent"}},
		Mode:     "copy",
	}
	if _, err := svc.Distribute(req); err != nil {
		t.Fatal(err)
	}
	req.Overwrite = true
	result, err := svc.Distribute(req)
	if err != nil || result.Distributed != 1 {
		t.Fatalf("overwrite result = %+v, err = %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, "alpha", "SKILL.md")); err != nil {
		t.Fatalf("overwritten copy missing: %v", err)
	}
}

func TestPurgeTrashSelected(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	disabled := paths.DisabledSkills
	for _, name := range []string{"a", "b"} {
		if err := os.MkdirAll(filepath.Join(disabled, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(disabled, name, "x"), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	result, err := svc.PurgeTrash(ipc.PurgeTrashRequest{Names: []string{"a", "../b", ""}})
	if err != nil || result.Removed != 1 || len(result.Failed) != 2 {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(disabled, "a")); !os.IsNotExist(err) {
		t.Fatalf("purged item still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(disabled, "b")); err != nil {
		t.Fatalf("untouched item missing: %v", err)
	}
}

func TestProjectSkillAgentRelations(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "alpha")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(home, "project")
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "P", Path: projectPath})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code", "agents"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectSkills(project.ID, []ipc.ProjectSkillDTO{{SkillID: "sk_alpha", Mode: "link", Agents: []string{"agents"}}}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListProjects()
	if err != nil || len(list) != 1 || len(list[0].Skills) != 1 || len(list[0].Skills[0].Agents) != 1 {
		t.Fatalf("project relations = %+v, err = %v", list, err)
	}
	result, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_alpha"}, Mode: "link"})
	if err != nil || result.Distributed != 1 || len(result.Errors) != 0 {
		t.Fatalf("project distribute = %+v, err = %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".agents", "skills", "alpha", "SKILL.md")); err != nil {
		t.Fatalf("missing selected agent target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".claude", "skills", "alpha")); !os.IsNotExist(err) {
		t.Fatalf("unselected agent should not receive skill: %v", err)
	}
}

func TestProjectDistributionPerSkillMode(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	for _, slug := range []string{"alpha", "beta"} {
		dir := filepath.Join(paths.Skills, slug)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		body := `---
name: ` + slug + `
---

# ` + slug + `
`
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(home, "project")
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "P", Path: projectPath})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.DistributeProject(ipc.ProjectDistributeRequest{
		ProjectID: project.ID,
		SkillIDs:  []string{"sk_alpha", "sk_beta"},
		Mode:      "link",
		Modes:     map[string]string{"sk_beta": "copy"},
	})
	if err != nil || result.Distributed != 2 || len(result.Errors) != 0 {
		t.Fatalf("distribute = %+v, err = %v", result, err)
	}
	alpha := filepath.Join(projectPath, ".claude", "skills", "alpha")
	beta := filepath.Join(projectPath, ".claude", "skills", "beta")
	alphaSource := filepath.Join(paths.Skills, "alpha")
	betaSource := filepath.Join(paths.Skills, "beta")
	if !fsx.IsLinkTo(alpha, alphaSource) {
		t.Fatal("alpha should be a link")
	}
	if fsx.IsLinkTo(beta, betaSource) {
		t.Fatal("beta should be a copy")
	}
	if _, err := os.Stat(filepath.Join(beta, "SKILL.md")); err != nil {
		t.Fatalf("beta copy missing: %v", err)
	}
}

func TestListSkillsNoLimit(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	for i := 0; i < 600; i++ {
		id := fmt.Sprintf("sk_bulk_%03d", i)
		slug := fmt.Sprintf("bulk-%03d", i)
		if _, err := svc.conn.Exec(`INSERT INTO skills
(id, slug, name, description, version, source, path, enabled, size_bytes, file_count, created_at, updated_at)
VALUES (?, ?, ?, '', '1.0.0', 'manual', ?, 1, 0, 1, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
			id, slug, slug, filepath.Join(paths.Skills, slug)); err != nil {
			t.Fatal(err)
		}
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 600 {
		t.Fatalf("no-limit list = %d, want 600", len(list))
	}
	if limited, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: 100}); err != nil || len(limited) != 100 {
		t.Fatalf("limited list = %d, err = %v", len(limited), err)
	}
}

func TestAuditLogRecordsOperations(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "audit"), "audit", "audit")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	entries, err := svc.ListAudit(20)
	if err != nil || len(entries) == 0 {
		t.Fatalf("audit entries = %+v, err = %v", entries, err)
	}
	if entries[0].Kind != "scan" {
		t.Fatalf("latest audit = %+v", entries[0])
	}
}

func TestDistributeToCustomDirectory(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "custom-dir"), "custom-dir", "custom-dir")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(home, "external-skills")
	result, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_custom-dir"},
		Targets:  []ipc.DistributeTarget{{ID: "dir:external", Name: "自定义目录", Path: target, Kind: "dir"}},
		Mode:     "link",
	})
	if err != nil || result.Distributed != 1 || len(result.Errors) != 0 {
		t.Fatalf("distribute = %+v, err = %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(target, "custom-dir", "SKILL.md")); err != nil {
		t.Fatalf("custom directory target missing: %v", err)
	}
	var count int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM skill_agents").Scan(&count); err != nil || count != 0 {
		t.Fatalf("directory target should not record agent relation: count=%d err=%v", count, err)
	}
}

func TestSetSkillEnabledAndTags(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "actions"), "actions", "actions")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSkillTags(ipc.SetSkillTagsRequest{SkillID: "sk_actions", Tags: []string{"设计", "前端"}}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_actions", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.DisabledSkills, "actions", "SKILL.md")); err != nil {
		t.Fatalf("disabled skill not moved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "actions")); !os.IsNotExist(err) {
		t.Fatalf("enabled path should be gone: %v", err)
	}
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	disabledList, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(disabledList) != 1 || disabledList[0].Enabled {
		t.Fatalf("disabled scan list = %+v, err = %v", disabledList, err)
	}
	if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_actions", Enabled: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "actions", "SKILL.md")); err != nil {
		t.Fatalf("enabled skill not moved back: %v", err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if !list[0].Enabled || len(list[0].Tags) != 2 {
		t.Fatalf("skill after actions = %+v", list[0])
	}
	tagSet := map[string]bool{}
	for _, tag := range list[0].Tags {
		tagSet[tag] = true
	}
	if !tagSet["设计"] || !tagSet["前端"] {
		t.Fatalf("tags = %+v", list[0].Tags)
	}
	if err := svc.SetSkillTags(ipc.SetSkillTagsRequest{SkillID: "sk_actions", Tags: []string{"a,b"}}); err == nil {
		t.Fatal("expected comma tag to be rejected")
	}
	if err := svc.SetTagColor(ipc.SetTagColorRequest{Tag: "设计", Color: "#123456"}); err != nil {
		t.Fatal(err)
	}
	colors, err := svc.ListTagColors()
	if err != nil || len(colors) != 1 || colors[0].Color != "#123456" {
		t.Fatalf("tag colors = %+v, err = %v", colors, err)
	}
	if err := svc.SetTagColor(ipc.SetTagColorRequest{Tag: "bad", Color: "red"}); err == nil {
		t.Fatal("expected invalid color to be rejected")
	}
}

func TestSetDistributionModeRebuildsTarget(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "mode"), "mode", "mode")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	targetRoot := filepath.Join(home, "agent")
	result, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_mode"},
		Targets:  []ipc.DistributeTarget{{ID: "a1", Name: "Agent", Path: targetRoot}},
		Mode:     "link",
	})
	if err != nil || result.Distributed != 1 {
		t.Fatalf("distribute = %+v, err = %v", result, err)
	}
	source := filepath.Join(paths.Skills, "mode")
	target := filepath.Join(targetRoot, "mode")
	if !fsx.IsLinkTo(target, source) {
		t.Fatal("expected link target")
	}
	mode, err := svc.SetDistributionMode(ipc.SetDistributionModeRequest{SkillID: "sk_mode", AgentID: "a1", Mode: "copy"})
	if err != nil || mode.Mode != "copy" {
		t.Fatalf("set copy = %+v, err = %v", mode, err)
	}
	if fsx.IsLinkTo(target, source) {
		t.Fatal("target should no longer be a link")
	}
	if _, err := os.Stat(filepath.Join(target, "SKILL.md")); err != nil {
		t.Fatalf("copy target missing: %v", err)
	}
	mode, err = svc.SetDistributionMode(ipc.SetDistributionModeRequest{SkillID: "sk_mode", AgentID: "a1", Mode: "link"})
	if err != nil || mode.Mode != "link" || !fsx.IsLinkTo(target, source) {
		t.Fatalf("set link = %+v, err = %v", mode, err)
	}
}

func TestBatchAbortStopsAfterFirstError(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "abort"), "abort", "abort")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	svc.cfg.BatchAbort = true
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	valid := filepath.Join(home, "valid-agent")
	result, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_abort"},
		Targets: []ipc.DistributeTarget{
			{ID: "bad", Name: "Bad", Path: filepath.VolumeName(home) + string(os.PathSeparator)},
			{ID: "good", Name: "Good", Path: valid},
		},
		Mode: "link",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) != 1 || result.Distributed != 0 {
		t.Fatalf("batch abort result = %+v", result)
	}
	if _, err := os.Stat(filepath.Join(valid, "abort")); !os.IsNotExist(err) {
		t.Fatalf("second target should not be written: %v", err)
	}
}

func TestUpdateProjectPathBlockedByDistributions(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "project-path"), "project-path", "project-path")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "P", Path: filepath.Join(home, "p1")})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.DistributeProject(ipc.ProjectDistributeRequest{
		ProjectID: project.ID,
		SkillIDs:  []string{"sk_project-path"},
		Mode:      "link",
	})
	if err != nil || result.Distributed != 1 {
		t.Fatalf("distribute = %+v, err = %v", result, err)
	}
	if _, err := svc.UpdateProject(ipc.UpdateProjectRequest{ID: project.ID, Path: filepath.Join(home, "p2")}); err == nil {
		t.Fatal("expected project path change to be rejected while distributions exist")
	}
}

func TestScanImportsFrontmatterTags(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(paths.Skills, "tagged")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	content := "---\nname: Tagged\ndescription: tagged skill\ntags:\n  - design\n  - frontend\n---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
	if len(list[0].Tags) != 2 {
		t.Fatalf("frontmatter tags = %+v", list[0].Tags)
	}
	if err := svc.SetSkillTags(ipc.SetSkillTagsRequest{SkillID: list[0].ID, Tags: []string{"manual"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	list, err = svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 {
		t.Fatalf("list after rescan = %+v, err = %v", list, err)
	}
	hasManual := false
	for _, tag := range list[0].Tags {
		if tag == "manual" {
			hasManual = true
		}
	}
	if !hasManual {
		t.Fatalf("manual tag lost after scan: %+v", list[0].Tags)
	}
}

func TestDeleteSkillMovesToTrash(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "delete-me"), "delete-me", "delete-me")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	result, err := svc.DeleteSkill("sk_delete-me")
	if err != nil || result.Removed != 1 {
		t.Fatalf("delete = %+v, err = %v", result, err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 0 {
		t.Fatalf("list after delete = %+v, err = %v", list, err)
	}
	entries, err := os.ReadDir(filepath.Join(paths.AppDir, "trash"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("trash = %v, err = %v", entries, err)
	}
}

func TestDisableOverwritesExistingDisabledCopy(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "enabled")
	writeSkill(t, filepath.Join(paths.DisabledSkills, "alpha"), "alpha", "old-disabled")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_alpha", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(filepath.Join(paths.DisabledSkills, "alpha", "SKILL.md"))
	if err != nil || !strings.Contains(string(body), "description: enabled") {
		t.Fatalf("disabled copy was not overwritten: %s, err = %v", body, err)
	}
	page, err := svc.ListTrashPage(ipc.TrashListRequest{Limit: -1})
	items := page.Items
	if err != nil || len(items) != 1 || items[0].Name != "alpha" {
		t.Fatalf("trash items = %+v, err = %v", items, err)
	}
	at, err := time.Parse(time.RFC3339, items[0].ModifiedAt)
	if err != nil || time.Since(at) > time.Minute {
		t.Fatalf("disabled time not updated: %q, err = %v", items[0].ModifiedAt, err)
	}
}

func TestPurgeTrashRemovesDisabledSkillIndex(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "purge-disabled"), "purge-disabled", "purge-disabled")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_purge-disabled", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.PurgeTrash(ipc.PurgeTrashRequest{Names: []string{"purge-disabled"}})
	if err != nil || result.Removed != 1 {
		t.Fatalf("purge result = %+v, err = %v", result, err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 0 {
		t.Fatalf("disabled index should be removed: %+v, err = %v", list, err)
	}
	page, err := svc.ListTrashPage(ipc.TrashListRequest{Limit: -1})
	items := page.Items
	if err != nil || len(items) != 0 {
		t.Fatalf("trash should be empty: %+v, err = %v", items, err)
	}
}

func TestTrashListAndRestore(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "restore-me"), "restore-me", "restore-me")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_restore-me", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListTrashPage(ipc.TrashListRequest{Limit: -1})
	items := page.Items
	if err != nil || len(items) != 1 || !items[0].IsSkill || items[0].Slug != "restore-me" {
		t.Fatalf("trash items = %+v, err = %v", items, err)
	}
	if err := svc.RestoreTrash(ipc.RestoreTrashRequest{Name: items[0].Name}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 || list[0].Slug != "restore-me" {
		t.Fatalf("restored list = %+v, err = %v", list, err)
	}
}

func TestImportProjectSkillBackIntoVault(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "sync-project"), "sync-project", "sync-project")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(home, "project")
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Sync", Path: projectPath})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_sync-project"}, Mode: "copy"}); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(projectPath, ".claude", "skills", "sync-project", "SKILL.md")
	if err := os.WriteFile(target, []byte("---\nname: sync-project\ndescription: from-project\n---\n\nproject body\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	result, err := svc.ImportProjectSkill(ipc.ImportProjectSkillRequest{
		ProjectID: project.ID, AgentID: "claude-code", Slug: "sync-project", Update: true,
	})
	if err != nil || result.Action != "updated" {
		t.Fatalf("import project skill = %+v, err = %v", result, err)
	}
	body, err := os.ReadFile(filepath.Join(paths.Skills, "sync-project", "SKILL.md"))
	if err != nil || !strings.Contains(string(body), "from-project") {
		t.Fatalf("library copy not updated: %s, err = %v", body, err)
	}
}

func TestTrashRestoreKeepsNumericSlug(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "skill-2"), "skill-2", "skill-2")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_skill-2", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	page, err := svc.ListTrashPage(ipc.TrashListRequest{Limit: -1})
	items := page.Items
	if err != nil || len(items) != 1 || items[0].Slug != "skill-2" {
		t.Fatalf("trash items = %+v, err = %v", items, err)
	}
	if err := svc.RestoreTrash(ipc.RestoreTrashRequest{Name: items[0].Name}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Skills, "skill-2", "SKILL.md")); err != nil {
		t.Fatalf("numeric slug was not restored: %v", err)
	}
}

func TestScanPrefersEnabledDuplicateOverDisabled(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "dupe"), "dupe", "enabled")
	writeSkill(t, filepath.Join(paths.DisabledSkills, "dupe"), "dupe", "disabled")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	result, err := svc.ScanSkills()
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Errors) == 0 {
		t.Fatal("expected duplicate disabled finding")
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 || !list[0].Enabled || !strings.HasSuffix(filepath.Clean(list[0].Path), filepath.Join("skills", "dupe")) {
		t.Fatalf("list = %+v, err = %v", list, err)
	}
}

func TestDisablePreflightLeavesValidDistributionsAlone(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "alpha")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(home, "agents-a")
	second := filepath.Join(home, "agents-b")
	for _, dir := range []string{first, second} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_alpha"},
		Targets:  []ipc.DistributeTarget{{ID: "a", Name: "A", Path: first}, {ID: "b", Name: "B", Path: second}},
		Mode:     "link",
	}); err != nil {
		t.Fatal(err)
	}
	// 把第二个目标换成普通目录，模拟被用户手动改坏的分发目标。
	broken := filepath.Join(second, "alpha")
	if err := os.Remove(broken); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(broken, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "SKILL.md"), []byte("---\nname: alpha\n---\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_alpha", Enabled: false}); err == nil {
		t.Fatal("expected preflight failure")
	}
	if _, err := os.Lstat(filepath.Join(first, "alpha")); err != nil {
		t.Fatalf("valid distribution was removed despite failed preflight: %v", err)
	}
	var enabled int
	if err := svc.conn.QueryRow("SELECT enabled FROM skills WHERE id = 'sk_alpha'").Scan(&enabled); err != nil || enabled != 1 {
		t.Fatalf("skill should stay enabled: enabled=%d err=%v", enabled, err)
	}
}

func TestProjectSyncRejectsLinkedCopy(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "linked-sync"), "linked-sync", "linked-sync")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Linked", Path: filepath.Join(home, "linked-project")})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_linked-sync"}, Mode: "link"}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.ImportProjectSkill(ipc.ImportProjectSkillRequest{
		ProjectID: project.ID, AgentID: "claude-code", Slug: "linked-sync", Update: true,
	})
	if err == nil {
		t.Fatal("expected linked project copy to be rejected")
	}
}

func TestCompareProjectSkillDirections(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "diff-skill"), "diff-skill", "diff-skill")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Diff", Path: filepath.Join(home, "diff-project")})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_diff-skill"}, Mode: "copy"}); err != nil {
		t.Fatal(err)
	}
	req := ipc.ProjectSkillDiffRequest{ProjectID: project.ID, AgentID: "claude-code", Slug: "diff-skill"}
	diff, err := svc.CompareProjectSkill(req)
	if err != nil || diff.Status != "same" {
		t.Fatalf("initial diff = %+v, err = %v", diff, err)
	}
	target := filepath.Join(home, "diff-project", ".claude", "skills", "diff-skill", "SKILL.md")
	body, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, append(body, []byte("\nproject edit\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	diff, err = svc.CompareProjectSkill(req)
	if err != nil || diff.Status != "project-newer" {
		t.Fatalf("edited diff = %+v, err = %v", diff, err)
	}
	if _, err := svc.ImportProjectSkill(ipc.ImportProjectSkillRequest{ProjectID: project.ID, AgentID: "claude-code", Slug: "diff-skill", Update: true}); err != nil {
		t.Fatal(err)
	}
	diff, err = svc.CompareProjectSkill(req)
	if err != nil || diff.Status != "same" {
		t.Fatalf("after pull diff = %+v, err = %v", diff, err)
	}
}

func TestAdoptAgentSkillRecordsDistribution(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	agentRoot := filepath.Join(home, "agent")
	writeSkill(t, filepath.Join(agentRoot, "adopt-me"), "adopt-me", "adopt-me")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	result, err := svc.AdoptAgentSkill(ipc.AgentSkillRequest{AgentID: "demo", AgentPath: agentRoot, Slug: "adopt-me"})
	if err != nil || result.SkillID == "" {
		t.Fatalf("adopt result = %+v, err = %v", result, err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil || len(list) != 1 || len(list[0].Agents) != 1 || list[0].Agents[0] != "demo" {
		t.Fatalf("adopted skill = %+v, err = %v", list, err)
	}
}

func TestTrashPageReturnsTotalAndSlice(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	for _, slug := range []string{"trash-a", "trash-b", "trash-c"} {
		writeSkill(t, filepath.Join(paths.Skills, slug), slug, slug)
	}
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"trash-a", "trash-b", "trash-c"} {
		if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_" + slug, Enabled: false}); err != nil {
			t.Fatal(err)
		}
	}
	page, err := svc.ListTrashPage(ipc.TrashListRequest{Limit: 2})
	if err != nil || page.Total != 3 || len(page.Items) != 2 {
		t.Fatalf("page = %+v, err = %v", page, err)
	}
	next, err := svc.ListTrashPage(ipc.TrashListRequest{Offset: 2, Limit: 2})
	if err != nil || next.Total != 3 || len(next.Items) != 1 {
		t.Fatalf("next = %+v, err = %v", next, err)
	}
}

func TestCompareProjectSkillsBatch(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "batch-diff"), "batch-diff", "batch-diff")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Batch", Path: filepath.Join(home, "batch-project")})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code", "agents"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectSkills(project.ID, []ipc.ProjectSkillDTO{{SkillID: "sk_batch-diff", Mode: "copy", Agents: []string{"claude-code", "agents"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_batch-diff"}, Mode: "copy"}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.CompareProjectSkills(project.ID)
	if err != nil || len(list) != 2 {
		t.Fatalf("batch diff = %+v, err = %v", list, err)
	}
}

func TestExportBackupToFolder(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	dest := filepath.Join(home, "external-backups")
	result, err := svc.ExportBackupToFolder(dest)
	if err != nil || result.Path == "" {
		t.Fatalf("backup = %+v, err = %v", result, err)
	}
	if info, err := os.Stat(result.Path); err != nil || info.Size() == 0 {
		t.Fatalf("backup file missing: %v", err)
	}
}

func TestSetProjectAgentsRemovesOrphanDistributions(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "orphan"), "orphan", "orphan")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(home, "orphan-project")
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Orphan", Path: projectPath})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code", "agents"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectSkills(project.ID, []ipc.ProjectSkillDTO{{SkillID: "sk_orphan", Mode: "copy", Agents: []string{"claude-code", "agents"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_orphan"}, Mode: "copy"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".agents", "skills", "orphan")); !os.IsNotExist(err) {
		t.Fatalf("removed agent target still exists: %v", err)
	}
	var count int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM project_distributions WHERE project_id = ? AND agent_id = 'agents'", project.ID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orphan distribution rows = %d, err = %v", count, err)
	}
}

func TestRemoveProjectDistributionForSingleAgent(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "one-agent"), "one-agent", "one-agent")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(home, "one-agent-project")
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "One", Path: projectPath})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code", "agents"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectSkills(project.ID, []ipc.ProjectSkillDTO{{SkillID: "sk_one-agent", Mode: "copy", Agents: []string{"claude-code", "agents"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_one-agent"}, Mode: "copy"}); err != nil {
		t.Fatal(err)
	}
	result, err := svc.RemoveProjectDistribution(ipc.ProjectRemoveRequest{ProjectID: project.ID, SkillIDs: []string{"sk_one-agent"}, AgentID: "claude-code"})
	if err != nil || result.Removed != 1 {
		t.Fatalf("remove = %+v, err = %v", result, err)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".claude", "skills", "one-agent")); !os.IsNotExist(err) {
		t.Fatalf("removed agent still has target: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".agents", "skills", "one-agent")); err != nil {
		t.Fatalf("kept agent target missing: %v", err)
	}
}

func TestPruneBackupsOnlyRemovesOwnOldArchives(t *testing.T) {
	dir := t.TempDir()
	svc := NewService()
	now := time.Now()
	for i, name := range []string{
		"xin-skill-vault-backup-20260101-000000.zip",
		"xin-skill-vault-backup-20260102-000000.zip",
		"xin-skill-vault-backup-20260103-000000.zip",
		"notes.txt",
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if name != "notes.txt" {
			_ = os.Chtimes(path, now.Add(time.Duration(i)*time.Hour), now.Add(time.Duration(i)*time.Hour))
		}
	}
	svc.pruneBackups(dir, 2)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 {
		t.Fatalf("expected 2 backups + notes, got %d", len(entries))
	}
	if _, err := os.Stat(filepath.Join(dir, "notes.txt")); err != nil {
		t.Fatal("unrelated file was removed")
	}
}

func TestDisableDetachesCopyDistribution(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "detach-copy"), "detach-copy", "detach-copy")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	agentRoot := filepath.Join(home, "detach-agent")
	if err := os.MkdirAll(agentRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Distribute(ipc.DistributeRequest{
		SkillIDs: []string{"sk_detach-copy"},
		Targets:  []ipc.DistributeTarget{{ID: "detach-agent", Name: "Detach", Path: agentRoot}},
		Mode:     "copy",
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetSkillEnabled(ipc.SetSkillEnabledRequest{SkillID: "sk_detach-copy", Enabled: false}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(agentRoot, "detach-copy")); !os.IsNotExist(err) {
		t.Fatalf("copy target still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.DisabledSkills, "detach-copy", "SKILL.md")); err != nil {
		t.Fatalf("disabled skill missing: %v", err)
	}
}

func TestSetProjectSkillsRemovesUnselectedAgentTarget(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "partial-agent"), "partial-agent", "partial-agent")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	projectPath := filepath.Join(home, "partial-project")
	project, err := svc.CreateProject(ipc.CreateProjectRequest{Name: "Partial", Path: projectPath})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectAgents(project.ID, []string{"claude-code", "agents"}); err != nil {
		t.Fatal(err)
	}
	item := ipc.ProjectSkillDTO{SkillID: "sk_partial-agent", Mode: "copy", Agents: []string{"claude-code", "agents"}}
	if err := svc.SetProjectSkills(project.ID, []ipc.ProjectSkillDTO{item}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.DistributeProject(ipc.ProjectDistributeRequest{ProjectID: project.ID, SkillIDs: []string{"sk_partial-agent"}, Mode: "copy"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetProjectSkills(project.ID, []ipc.ProjectSkillDTO{{SkillID: "sk_partial-agent", Mode: "copy", Agents: []string{"agents"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".claude", "skills", "partial-agent")); !os.IsNotExist(err) {
		t.Fatalf("unselected agent target still exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projectPath, ".agents", "skills", "partial-agent")); err != nil {
		t.Fatalf("kept agent target missing: %v", err)
	}
}

func TestCheckUpdateFallsBackToManifest(t *testing.T) {
	isolateReleaseRepo(t)
	home := t.TempDir()
	paths := appdir.At(home)
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":"v3.2.0","url":"https://example.com/download","notes":"manifest notes","publishedAt":"2026-11-28T00:00:00Z"}`))
	}))
	defer server.Close()
	svc.cfg.UpdateRepo = ""
	svc.cfg.UpdateManifests = []string{server.URL}
	info, err := svc.CheckUpdate()
	if err != nil {
		t.Fatal(err)
	}
	if !info.HasUpdate || info.Latest != "v3.2.0" || info.Source != "自定义源 1" || info.URL == "" {
		t.Fatalf("manifest update = %+v", info)
	}
}

func TestMirrorUpdateURL(t *testing.T) {
	raw := "https://api.github.com/repos/a/b/releases/latest"
	if got := mirrorUpdateURL("https://ghfast.top/", raw); got != "https://ghfast.top/"+raw {
		t.Fatalf("mirror = %s", got)
	}
	if got := mirrorUpdateURL("https://proxy.example/{url}", raw); got != "https://proxy.example/"+raw {
		t.Fatalf("template mirror = %s", got)
	}
}

func TestOpenExternalURLRejectsNonHTTP(t *testing.T) {
	svc := NewService()
	if err := svc.OpenExternalURL("file:///C:/secret.txt"); err == nil {
		t.Fatal("expected non-http URL to be rejected")
	}
}

func TestShutdownStopsUpstreamBackfillPromptly(t *testing.T) {
	paths := appdir.At(t.TempDir())
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}

	started := time.Now()
	if err := svc.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("shutdown waited for the backfill delay: %s", elapsed)
	}
}

func TestStartupRejectsSecondProcessLock(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	first := NewService()
	if err := first.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	second := NewService()
	if err := second.startupAt(paths); err == nil {
		t.Fatal("second service should not acquire the vault lock")
	}
	if err := first.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if err := second.startupAt(paths); err != nil {
		t.Fatalf("lock should be released: %v", err)
	}
	_ = second.ServiceShutdown()
}

func TestSetSkillFavoriteAndFilter(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	writeSkill(t, filepath.Join(paths.Skills, "alpha"), "alpha", "alpha")
	writeSkill(t, filepath.Join(paths.Skills, "beta"), "beta", "beta")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}

	if err := svc.SetSkillFavorite(ipc.SetSkillFavoriteRequest{SkillID: "sk_alpha", Favorite: true}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListSkills(ipc.ListSkillsRequest{Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	var alpha ipc.SkillDTO
	for _, item := range list {
		if item.ID == "sk_alpha" {
			alpha = item
		}
	}
	if !alpha.Favorite {
		t.Fatalf("alpha favorite = false, want true")
	}

	favorites, err := svc.ListSkills(ipc.ListSkillsRequest{Status: "favorite", Limit: -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(favorites) != 1 || favorites[0].ID != "sk_alpha" {
		t.Fatalf("favorite filter = %+v", favorites)
	}

	// 重复收藏是幂等的，不会写重复行。
	if err := svc.SetSkillFavorite(ipc.SetSkillFavoriteRequest{SkillID: "sk_alpha", Favorite: true}); err != nil {
		t.Fatal(err)
	}
	var rows int
	if err := svc.conn.QueryRow("SELECT COUNT(*) FROM skill_favorites").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("favorite rows = %d, want 1", rows)
	}

	if err := svc.SetSkillFavorite(ipc.SetSkillFavoriteRequest{SkillID: "sk_alpha", Favorite: false}); err != nil {
		t.Fatal(err)
	}
	favorites, err = svc.ListSkills(ipc.ListSkillsRequest{Status: "favorite", Limit: -1})
	if err != nil || len(favorites) != 0 {
		t.Fatalf("favorites after clear = %+v, err = %v", favorites, err)
	}
}

func TestScanStoresFingerprintAndRehashesChangedContent(t *testing.T) {
	home := t.TempDir()
	paths := appdir.At(home)
	dir := filepath.Join(paths.Skills, "alpha")
	writeSkill(t, dir, "alpha", "alpha")
	svc := NewService()
	if err := svc.startupAt(paths); err != nil {
		t.Fatal(err)
	}
	defer svc.ServiceShutdown()

	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	read := func() (fingerprint, hash string) {
		t.Helper()
		if err := svc.conn.QueryRow("SELECT COALESCE(dir_fingerprint,''), COALESCE(content_hash,'') FROM skills WHERE id = 'sk_alpha'").
			Scan(&fingerprint, &hash); err != nil {
			t.Fatal(err)
		}
		return fingerprint, hash
	}

	firstFP, firstHash := read()
	if firstFP == "" || firstHash == "" {
		t.Fatalf("fingerprint = %q, hash = %q", firstFP, firstHash)
	}

	// 原样再扫一次：指纹与哈希都不应变化。
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	secondFP, secondHash := read()
	if secondFP != firstFP || secondHash != firstHash {
		t.Fatalf("unchanged scan moved: fp %q -> %q, hash %q -> %q", firstFP, secondFP, firstHash, secondHash)
	}

	// 改内容：指纹变化时必须重新哈希。
	appended := "---\nname: alpha\ndescription: alpha\n---\n\nbody changed\n"
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(appended), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ScanSkills(); err != nil {
		t.Fatal(err)
	}
	thirdFP, thirdHash := read()
	if thirdFP == firstFP {
		t.Fatalf("fingerprint did not change after edit: %q", thirdFP)
	}
	if thirdHash == firstHash {
		t.Fatal("content hash was reused after content changed")
	}
}
