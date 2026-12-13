package sessions

import (
	"bufio"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// defaultSearchLimit caps total hits so the UI never receives a payload
	// it cannot render.
	defaultSearchLimit = 200
	// hitsPerFile keeps one chatty transcript from filling the whole list.
	hitsPerFile = 20
	// excerptRunes is how much context each hit carries on either side.
	excerptRunes = 60
)

// Hit is one matching line inside a transcript.
type Hit struct {
	SessionID string    `json:"sessionId"`
	SourceID  string    `json:"sourceId"`
	Source    string    `json:"source"`
	Project   string    `json:"project"`
	Path      string    `json:"path"`
	Line      int       `json:"line"`
	Excerpt   string    `json:"excerpt"`
	Updated   time.Time `json:"updated"`
}

// SearchResult summarises one pass.
type SearchResult struct {
	Hits      []Hit `json:"hits"`
	Files     int   `json:"files"`
	Scanned   int64 `json:"scanned"`
	Truncated bool  `json:"truncated"`
	TookMS    int64 `json:"tookMs"`
}

// Search greps transcripts for a literal substring.
//
// The transcripts are UTF-8 with Chinese stored verbatim (verified against
// real Claude, Codex and pi files), so matching bytes is enough — no JSON
// parsing, no per-tool reader, and a new tool works the day it ships.
func Search(list []Session, query string, limit int, timeout time.Duration) SearchResult {
	started := time.Now()
	if limit <= 0 {
		limit = defaultSearchLimit
	}
	res := SearchResult{Hits: []Hit{}}
	q := strings.TrimSpace(query)
	if q == "" {
		return res
	}
	lowerQ := strings.ToLower(q)

	for _, s := range list {
		if len(res.Hits) >= limit || time.Since(started) > timeout {
			res.Truncated = true
			break
		}
		// 索引型来源（Cherry、Cursor）没有单个文件，只列不搜。
		if s.Path == "" {
			continue
		}
		hits, scanned := searchFile(s, lowerQ, limit-len(res.Hits))
		res.Files++
		res.Scanned += scanned
		res.Hits = append(res.Hits, hits...)
	}
	res.TookMS = time.Since(started).Milliseconds()
	return res
}

// searchFile scans one transcript and returns at most max hits.
func searchFile(s Session, lowerQuery string, max int) ([]Hit, int64) {
	if max > hitsPerFile {
		max = hitsPerFile
	}
	f, err := os.Open(s.Path)
	if err != nil {
		return nil, 0
	}
	defer f.Close()

	var out []Hit
	var scanned int64
	r := bufio.NewReaderSize(f, 256*1024)
	line := 0
	for len(out) < max {
		buf, err := r.ReadBytes('\n')
		if len(buf) > 0 {
			line++
			scanned += int64(len(buf))
			text := string(buf)
			if idx := strings.Index(strings.ToLower(text), lowerQuery); idx >= 0 {
				out = append(out, Hit{
					SessionID: s.ID,
					SourceID:  s.SourceID,
					Source:    s.Source,
					Project:   s.Project,
					Path:      s.Path,
					Line:      line,
					Excerpt:   excerpt(text, idx, len(lowerQuery)),
					Updated:   s.Updated,
				})
			}
		}
		if err != nil {
			break
		}
	}
	return out, scanned
}

// excerpt cuts a readable window around the match and undoes the worst of
// the JSON escaping so the line looks like what the user typed.
func excerpt(line string, idx, qlen int) string {
	start := idx - excerptRunes
	if start < 0 {
		start = 0
	}
	end := idx + qlen + excerptRunes
	if end > len(line) {
		end = len(line)
	}
	for start > 0 && !utf8.RuneStart(line[start]) {
		start--
	}
	for end < len(line) && !utf8.RuneStart(line[end]) {
		end++
	}
	s := line[start:end]
	s = strings.ReplaceAll(s, `\"`, `"`)
	s = strings.ReplaceAll(s, `\\`, `\`)
	s = strings.ReplaceAll(s, `\n`, " ")
	s = strings.ReplaceAll(s, `\t`, " ")
	s = strings.TrimSpace(s)
	if start > 0 {
		s = "…" + s
	}
	if end < len(line) {
		s += "…"
	}
	return s
}
