package promptlab

import (
	"sort"
	"strconv"
	"strings"
)

// maxFixRounds 是「全部采纳」的轮数上限：每轮只应用一条，
// 20 轮足够清掉正常提示词里的所有安全项，同时保证不会死循环。
const maxFixRounds = 20

// 下面的构造函数只产出「安全自动修」（Auto=true）——需要用户逐条确认的
// 改动一律不给 Fix，避免一键采纳时改掉作者的原话。
func deleteFix(s span) *Fix {
	return multiEditFix("delete", []edit{{start: s.start, end: s.end}})
}

func replaceFix(s span, with string) *Fix {
	return multiEditFix("replace", []edit{{start: s.start, end: s.end, with: with}})
}

func insertFix(at int, with string) *Fix {
	return multiEditFix("insert", []edit{{start: at, end: at, with: with}})
}

func multiEditFix(kind string, edits []edit) *Fix {
	sorted := make([]edit, len(edits))
	copy(sorted, edits)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].start < sorted[j].start })
	return &Fix{Kind: kind, Auto: true, edits: sorted}
}

// appendBlockFix 在文末追加一段（占位小节或兜底说明）。
func appendBlockFix(raw, block string) *Fix {
	sep := "\n\n"
	switch {
	case strings.TrimSpace(raw) == "":
		sep = ""
	case strings.HasSuffix(raw, "\n\n"):
		sep = ""
	case strings.HasSuffix(raw, "\n"):
		sep = "\n"
	}
	text := sep + block
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return insertFix(len(raw), text)
}

// ApplyFix 在当前文本上重新体检，找到该 rule 的第 occurrence 条并应用它的 Fix。
// 没有 Fix、越界或者应用后没变化时原样返回，Changed=false。
func ApplyFix(text, rule string, occurrence int) RewriteResult {
	result := RewriteResult{Text: text, Applied: []string{}, Review: Review(text)}
	for _, f := range result.Review.Findings {
		if f.Rule != rule || f.Occurrence != occurrence {
			continue
		}
		if f.Fix == nil || len(f.Fix.edits) == 0 {
			return result
		}
		next := applyEdits(text, f.Fix.edits)
		if next == text {
			return result
		}
		result.Text = next
		result.Applied = []string{rule}
		result.Changed = true
		result.Review = Review(next)
		return result
	}
	return result
}

// ApplyAllFixes 反复「重新体检 → 应用当前第一条安全自动修」，最多 20 轮。
func ApplyAllFixes(text string) RewriteResult {
	next, applied := applyAllChain(text)
	return RewriteResult{
		Text:    next,
		Applied: applied,
		Changed: next != text,
		Review:  Review(next),
	}
}

// applyAllChain 是 ApplyAllFixes 与 potentialScore 共用的循环。
func applyAllChain(text string) (string, []string) {
	current := text
	applied := []string{}
	skipped := map[string]bool{}
	vars := newDoc(text).vars
	for round := 0; round < maxFixRounds; round++ {
		reviewed := reviewCore(current)
		f := firstAutoFix(reviewed.Findings, skipped)
		if f == nil {
			break
		}
		next := applyEdits(current, f.Fix.edits)
		// 改不动（没有变化）或动了作者写下的 {{占位符}}：跳过这一条，别再试。
		if next == current || !keepsVars(vars, newDoc(next).vars) {
			skipped[fixKey(*f)] = true
			continue
		}
		applied = append(applied, f.Rule)
		current = next
	}
	return current, applied
}

// potentialScore 是「把全部可修项都采纳后能到几分」。只走 reviewCore，不递归。
func potentialScore(text string) int {
	next, _ := applyAllChain(text)
	return reviewCore(next).Score
}

// firstAutoFix 取当前第一条还没被跳过的安全自动修。
func firstAutoFix(findings []Finding, skipped map[string]bool) *Finding {
	for i := range findings {
		f := findings[i]
		if f.Fix == nil || !f.Fix.Auto || len(f.Fix.edits) == 0 {
			continue
		}
		if skipped[fixKey(f)] {
			continue
		}
		return &findings[i]
	}
	return nil
}

func fixKey(f Finding) string {
	return f.Rule + "#" + strconv.Itoa(f.Occurrence)
}

// keepsVars 检查原有占位符是否都还在（新增占位符是允许的，E01 的补全就会加一个）。
func keepsVars(before, after []string) bool {
	if len(before) == 0 {
		return true
	}
	set := map[string]bool{}
	for _, v := range after {
		set[v] = true
	}
	for _, v := range before {
		if !set[v] {
			return false
		}
	}
	return true
}

// applyEdits 按区间把编辑应用到原文上；越界或乱序的编辑会被跳过。
func applyEdits(raw string, edits []edit) string {
	var b strings.Builder
	prev := 0
	for _, e := range edits {
		start, end := e.start, e.end
		if start < prev || end < start || end > len(raw) {
			continue
		}
		b.WriteString(raw[prev:start])
		b.WriteString(e.with)
		prev = end
	}
	b.WriteString(raw[prev:])
	return b.String()
}
