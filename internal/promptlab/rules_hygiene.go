package promptlab

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	// 中文句子里混进英文标点：汉字后面紧跟 , . ; : ! ?
	cjkWithAsciiPunctRe = regexp.MustCompile(`[\p{Han}][,.;:!?]|[,.;:!?][\p{Han}]`)
	blankRunRe          = regexp.MustCompile(`\n(?:[ \t]*\n){3,}`)

	mixedLangCueZH = regexp.MustCompile(`(请|你要|你必须|必须|不要|务必)`)
	mixedLangCueEN = regexp.MustCompile(`(?i)\b(please|you must|you should|do not|don't|must not)\b`)
)

// ruleH01 零宽字符、全角空格、3 个以上连续空行——都用自动修清掉。
// 注意：代码块里的内容一律不碰，所以零宽字符只按原文扫、再排除代码块。
func checkH01(d doc) []Finding {
	out := []Finding{}

	// 零宽字符
	zeroWidth := []span{}
	for i := 0; i < len(d.raw); {
		r, size := utf8.DecodeRuneInString(d.raw[i:])
		if isZeroWidth(r) && !d.inCode(i) {
			zeroWidth = append(zeroWidth, span{i, i + size})
		}
		if size <= 0 {
			size = 1
		}
		i += size
	}
	if len(zeroWidth) > 0 {
		edits := make([]edit, 0, len(zeroWidth))
		for _, at := range zeroWidth {
			edits = append(edits, edit{start: at.start, end: at.end})
		}
		f := d.finding(ruleH01, sevInfo, zeroWidth[0], multiEditFix("delete", edits))
		// 零宽字符看不见，quote 留空，界面上也就不会出现一个空代码片。
		f.Quote = ""
		out = append(out, f)
	}

	// 全角空格换成普通空格
	fullWidth := []span{}
	for i := 0; i+3 <= len(d.raw); {
		if d.raw[i] == 0xE3 && d.raw[i+1] == 0x80 && d.raw[i+2] == 0x80 && !d.inCode(i) {
			fullWidth = append(fullWidth, span{i, i + 3})
			i += 3
			continue
		}
		i++
	}
	if len(fullWidth) > 0 {
		edits := make([]edit, 0, len(fullWidth))
		for _, at := range fullWidth {
			edits = append(edits, edit{start: at.start, end: at.end, with: " "})
		}
		out = append(out, d.finding(ruleH01, sevInfo, fullWidth[0], multiEditFix("replace", edits)))
	}

	// 3 个以上连续空行压成一个空行。flat 掩码把代码块整段抹平，避免误伤。
	if loc := blankRunRe.FindStringIndex(d.flat); loc != nil {
		at := span{loc[0], loc[1]}
		if !d.overlapsCode(at) {
			out = append(out, d.finding(ruleH01, sevInfo, at, replaceFix(at, "\n\n")))
		}
	}

	return out
}

// isZeroWidth 判断一个字符是否属于「一定可以删掉」的不可见字符。
//
// 刻意不含 U+200C ZWNJ / U+200D ZWJ：它们在 emoji 组合序列
// 和波斯/阿拉伯文里有语义，删掉会改变原文。其余方向控制符
// 和零宽空格只影响排版，删掉安全。
func isZeroWidth(r rune) bool {
	switch r {
	case '\u200b', '\u200e', '\u200f',
		'\u202a', '\u202b', '\u202c', '\u202d', '\u202e',
		'\u2060', '\ufeff', '\u00ad', '\u180e':
		return true
	}
	return false
}

// ruleH02 中文句子里用英文标点、引号不配对（只提示，不改）。
func checkH02(d doc) []Finding {
	out := []Finding{}
	if loc := cjkWithAsciiPunctRe.FindStringIndex(d.mask); loc != nil {
		out = append(out, d.finding(ruleH02, sevInfo, span{loc[0], loc[1]}, nil))
	}
	if spot, ok := unpairedQuote(d.mask); ok {
		out = append(out, d.finding(ruleH02, sevInfo, spot, nil))
	}
	return out
}

// unpairedQuote 找引号不配对的位置：中英文引号都查，奇偶对不上就算。
func unpairedQuote(mask string) (span, bool) {
	if strings.Count(mask, `"`)%2 == 1 {
		at := strings.LastIndex(mask, `"`)
		return span{at, at + 1}, true
	}
	if strings.Count(mask, "“") != strings.Count(mask, "”") {
		at := strings.LastIndex(mask, "“")
		if at < 0 {
			at = strings.LastIndex(mask, "”")
		}
		if at >= 0 {
			return span{at, at + 3}, true
		}
	}
	return invalidSpan, false
}

// ruleH03 中英文指令混写（「请」和 please 同时出现）。
func checkH03(d doc) []Finding {
	if !mixedLangCueZH.MatchString(d.mask) || !mixedLangCueEN.MatchString(d.mask) {
		return nil
	}
	loc := mixedLangCueEN.FindStringIndex(d.mask)
	return []Finding{d.finding(ruleH03, sevInfo, span{loc[0], loc[1]}, nil)}
}
