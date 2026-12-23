package hive

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Entry is one star of the knowledge galaxy.
type Entry struct {
	Category string `json:"c"`
	Title    string `json:"t"`
	Summary  string `json:"s"`
	Body     string `json:"b"`
	URL      string `json:"u"`
}

// Knowledge holds every entry plus lower-cased copies for searching.
type Knowledge struct {
	Entries []Entry
	titles  []string
	bodies  []string
}

// LoadKnowledge reads the gzipped JSON made by tools/build-knowledge.js.
func LoadKnowledge(packed []byte) (*Knowledge, error) {
	zr, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, fmt.Errorf("knowledge archive: %w", err)
	}
	var file struct {
		Entries []Entry `json:"entries"`
	}
	if err := json.NewDecoder(zr).Decode(&file); err != nil {
		return nil, fmt.Errorf("knowledge data: %w", err)
	}
	k := &Knowledge{Entries: file.Entries}
	for _, e := range k.Entries {
		k.titles = append(k.titles, strings.ToLower(e.Title))
		k.bodies = append(k.bodies, strings.ToLower(e.Body))
	}
	return k, nil
}

var stopWords = map[string]bool{"the": true, "and": true, "for": true, "with": true, "that": true, "this": true,
	"add": true, "make": true, "game": true, "games": true, "roblox": true, "please": true, "want": true,
	"from": true, "into": true, "can": true, "you": true, "system": true, "new": true, "all": true, "how": true}

func terms(query string) []string {
	seen := map[string]bool{}
	var out []string
	for _, f := range strings.FieldsFunc(strings.ToLower(query), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}) {
		if len(f) >= 3 && !stopWords[f] && !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	if len(out) > 24 {
		out = out[:24]
	}
	return out
}

// Search returns up to n entries, rarer query words weighing more.
func (k *Knowledge) Search(query string, n int) []Entry {
	words := terms(query)
	if len(words) == 0 {
		return nil
	}
	weight := make([]float64, len(words))
	for w, word := range words {
		hits := 0
		for i := range k.Entries {
			if strings.Contains(k.bodies[i], word) || strings.Contains(k.titles[i], word) {
				hits++
			}
		}
		weight[w] = 1 / (1 + float64(hits)/50)
	}
	type scored struct {
		i     int
		score float64
	}
	var found []scored
	for i := range k.Entries {
		score := 0.0
		for w, word := range words {
			if strings.Contains(k.titles[i], word) {
				score += 6 * weight[w]
			}
			if c := strings.Count(k.bodies[i], word); c > 0 {
				score += float64(min(c, 3)) * weight[w]
			}
		}
		if score > 0 {
			found = append(found, scored{i, score})
		}
	}
	sort.SliceStable(found, func(a, b int) bool { return found[a].score > found[b].score })
	var out []Entry
	for _, f := range found[:min(n, len(found))] {
		out = append(out, k.Entries[f.i])
	}
	return out
}

// refs formats the best matches as a short, token-cheap prompt block.
func (k *Knowledge) refs(query string, n int) string {
	var b strings.Builder
	for _, e := range k.Search(query, n) {
		fmt.Fprintf(&b, "\n## %s (%s)\n%s\n", e.Title, e.URL, clip(e.Body, 650))
	}
	return b.String()
}

func clip(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + " …"
}
