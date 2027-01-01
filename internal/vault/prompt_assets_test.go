package vault

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"xinskillvault/internal/ipc"
)

// testPNG 生成一张 w×h 的纯色 PNG，base64 编码后用来当效果附件。
func testPNG(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 220, G: 40, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

// 图片附件：存盘、生成缩略图、可改备注、可删。
func TestPromptAssetImageLifecycle(t *testing.T) {
	svc, paths := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	added, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{
		PromptID: created.ID, Tag: "v2", FileName: "效果截图.png", DataBase64: testPNG(t, 800, 600),
	})
	if err != nil {
		t.Fatal(err)
	}
	if added.Kind != "image" || added.Mime != "image/png" || !added.HasThumb || added.Tag != "v2" {
		t.Fatalf("unexpected asset: %+v", added)
	}
	dir := filepath.Join(paths.PromptAssets, created.ID)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 { // 原件 + 缩略图
		t.Fatalf("dir entries = %d, want 2", len(entries))
	}

	// 缩略图：JPEG，最长边 360（800×600 → 360×270）。
	thumb, err := svc.PromptAssetFile(added.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	if thumb.Mime != "image/jpeg" {
		t.Fatalf("thumb mime = %q, want image/jpeg", thumb.Mime)
	}
	f2, err := os.Open(thumb.Path)
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := image.Decode(f2)
	f2.Close()
	if err != nil {
		t.Fatalf("thumb decode: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 360 || b.Dy() != 270 {
		t.Fatalf("thumb size = %dx%d, want 360x270", b.Dx(), b.Dy())
	}

	if err := svc.UpdatePromptAssetNote(ipc.UpdatePromptAssetNoteRequest{ID: added.ID, Note: "  用新提示词跑出来的效果  "}); err != nil {
		t.Fatal(err)
	}
	list, err := svc.ListPromptAssets(created.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, err = %v", list, err)
	}
	if list[0].Note != "用新提示词跑出来的效果" {
		t.Fatalf("note = %q", list[0].Note)
	}

	if err := svc.DeletePromptAsset(added.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.ListPromptAssets(created.ID); len(list) != 0 {
		t.Fatalf("assets left after delete: %+v", list)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Fatalf("asset files left after delete: %v", entries)
		}
	}
}

// 未知类型归 other、不带缩略图；base64 非法 / 空内容 / 超限要报错。
func TestPromptAssetValidation(t *testing.T) {
	svc, _ := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	other, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{
		PromptID: created.ID, Tag: "v1", FileName: "输出.txt", DataBase64: b64("hello"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if other.Kind != "other" || other.HasThumb {
		t.Fatalf("unexpected kind: %+v", other)
	}
	if _, err := svc.PromptAssetFile(other.ID, true); err == nil {
		t.Fatal("other 类型不该有缩略图")
	}

	if _, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v1", FileName: "a.png", DataBase64: "!!!not-base64"}); err == nil {
		t.Fatal("非法 base64 应该报错")
	}
	if _, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v1", FileName: "a.png", DataBase64: ""}); err == nil {
		t.Fatal("空内容应该报错")
	}
	if _, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v9", FileName: "a.png", DataBase64: b64("x")}); err == nil {
		t.Fatal("不存在的版本应该报错")
	}
	if _, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: "p_missing", Tag: "v1", FileName: "a.png", DataBase64: b64("x")}); err == nil {
		t.Fatal("不存在的提示词应该报错")
	}
	big := base64.StdEncoding.EncodeToString(make([]byte, maxPromptAssetSize+1))
	if _, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v1", FileName: "big.bin", DataBase64: big}); err == nil {
		t.Fatal("超过 50MB 应该报错")
	}

	// 数量上限 20：已放 1 个 other，再加 19 个成功，第 21 个报错。
	for i := 0; i < maxPromptAssetsPerPrompt-1; i++ {
		if _, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v1", FileName: "n.txt", DataBase64: b64("n")}); err != nil {
			t.Fatalf("add #%d: %v", i+2, err)
		}
	}
	if _, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v1", FileName: "extra.txt", DataBase64: b64("n")}); err == nil {
		t.Fatal("超过 20 个应该报错")
	}
}

// 删版本 / 删提示词时，对应的效果附件跟着清掉（文件 + 记录）。
func TestPromptAssetsRemovedWithVersionAndPrompt(t *testing.T) {
	svc, paths := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	v1, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v1", FileName: "a.png", DataBase64: testPNG(t, 10, 10)})
	if err != nil {
		t.Fatal(err)
	}
	v2, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v2", FileName: "b.png", DataBase64: testPNG(t, 10, 10)})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.DeletePromptVersion(ipc.DeletePromptVersionRequest{PromptID: created.ID, Tag: "v2"}); err != nil {
		t.Fatal(err)
	}
	list, _ := svc.ListPromptAssets(created.ID)
	if len(list) != 1 || list[0].ID != v1.ID {
		t.Fatalf("after deleting v2, assets = %+v", list)
	}
	if _, err := svc.PromptAssetFile(v2.ID, false); err == nil {
		t.Fatal("v2 的附件应该随版本删掉")
	}

	if err := svc.DeletePrompt(created.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.ListPromptAssets(created.ID); len(list) != 0 {
		t.Fatalf("assets left after DeletePrompt: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(paths.PromptAssets, created.ID)); !os.IsNotExist(err) {
		t.Fatalf("asset dir should be removed: %v", err)
	}
}

func TestPromptAssetKindOf(t *testing.T) {
	cases := map[string]string{
		"a.png": "image", "a.JPG": "image", "a.jpeg": "image", "a.webp": "image", "a.gif": "image", "a.bmp": "image",
		"a.mp4": "video", "a.webm": "video", "a.mov": "video",
		"a.pdf": "pdf",
		"a.txt": "other", "a.zip": "other", "noext": "other",
	}
	for name, want := range cases {
		if got, _ := promptAssetKindOf(name); got != want {
			t.Errorf("promptAssetKindOf(%q) = %q, want %q", name, got, want)
		}
	}
	if ext := promptAssetExtOf("a.PNG"); ext != ".png" {
		t.Errorf("ext = %q", ext)
	}
	if ext := promptAssetExtOf("a.toolongext"); ext != ".bin" {
		t.Errorf("long ext = %q, want .bin", ext)
	}
}

// 磁盘上的版本文件被外部删掉后，同步索引时对应版本的效果附件也要清掉（文件 + 记录），
// 版本全没了的提示词连整条附件目录一起清。
func TestPromptAssetsRemovedWhenVersionFilesDeletedFromDisk(t *testing.T) {
	svc, paths := newInstallService(t)
	created := makeVersionedPrompt(t, svc)

	v2, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v2", FileName: "b.png", DataBase64: testPNG(t, 10, 10)})
	if err != nil {
		t.Fatal(err)
	}
	v3, err := svc.AddPromptAsset(ipc.AddPromptAssetRequest{PromptID: created.ID, Tag: "v3", FileName: "c.png", DataBase64: testPNG(t, 10, 10)})
	if err != nil {
		t.Fatal(err)
	}

	// 外部删掉 v3 的文件 → 同步后 v3 的附件跟着清掉，v2 的留着。
	var v3File string
	if err := svc.conn.QueryRow("SELECT file_path FROM prompt_versions WHERE prompt_id = ? AND tag = ?", created.ID, "v3").Scan(&v3File); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(v3File); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ListPrompts(); err != nil {
		t.Fatal(err)
	}
	list, _ := svc.ListPromptAssets(created.ID)
	if len(list) != 1 || list[0].ID != v2.ID {
		t.Fatalf("after external v3 delete, assets = %+v", list)
	}
	if _, err := svc.PromptAssetFile(v3.ID, false); err == nil {
		t.Fatal("v3 的附件应该随磁盘文件一起清掉")
	}

	// 剩下的版本文件全删掉 → 提示词行与全部附件一起清掉。
	rows, err := svc.conn.Query("SELECT file_path FROM prompt_versions WHERE prompt_id = ?", created.ID)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			rows.Close()
			t.Fatal(err)
		}
		left = append(left, p)
	}
	rows.Close()
	for _, p := range left {
		if err := os.Remove(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.ListPrompts(); err != nil {
		t.Fatal(err)
	}
	if list, _ := svc.ListPromptAssets(created.ID); len(list) != 0 {
		t.Fatalf("assets left after all version files removed: %+v", list)
	}
	if _, err := os.Stat(filepath.Join(paths.PromptAssets, created.ID)); !os.IsNotExist(err) {
		t.Fatalf("asset dir should be removed: %v", err)
	}
}
