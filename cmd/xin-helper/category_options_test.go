//go:build windows

package main

import "testing"

// categoryOptions：已有分类原样列出；当前值不在列表里时补到末尾；已在列表里就不重复加。
func TestCategoryOptions(t *testing.T) {
	h := &hud{cats: []string{"开发", "学习"}, cCategory: "学习"}
	got := h.categoryOptions()
	if len(got) != 2 || got[0] != "开发" || got[1] != "学习" {
		t.Fatalf("已有分类列表 = %v，期望 [开发 学习]", got)
	}

	h.cCategory = "新分类"
	got = h.categoryOptions()
	if len(got) != 3 || got[2] != "新分类" {
		t.Fatalf("不在列表里的当前值应补在末尾，得到 %v", got)
	}
}
