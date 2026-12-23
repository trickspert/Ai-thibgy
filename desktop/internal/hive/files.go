package hive

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	maxFileSize = 512 * 1024
	maxFiles    = 3000
)

// Change is one file a bee altered.
type Change struct {
	Path    string `json:"path"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	New     bool   `json:"new"`
}

// backup is what undo needs for one changed file.
type backup struct {
	Path   string `json:"path"`
	Before []byte `json:"before"`
	New    bool   `json:"new"`
	After  string `json:"after"`
}

func hash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func skipDir(name string) bool {
	return strings.HasPrefix(name, ".") || name == "node_modules" || name == "Packages"
}

// snapshot reads the project's text-sized files, keyed by slash-separated path.
func snapshot(dir string) (map[string][]byte, []string) {
	files := map[string][]byte{}
	var names []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		if d.IsDir() {
			if skipDir(d.Name()) {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() || len(names) >= maxFiles {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		names = append(names, rel)
		if info.Size() <= maxFileSize {
			if data, err := os.ReadFile(p); err == nil {
				files[rel] = data
			}
		}
		return nil
	})
	sort.Strings(names)
	return files, names
}

// inside converts a tool path to a project-relative one, rejecting escapes.
func inside(dir, target string) (string, bool) {
	if !filepath.IsAbs(target) {
		target = filepath.Join(dir, target)
	}
	rel, err := filepath.Rel(dir, filepath.Clean(target))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func lines(b []byte) map[string]int {
	m := map[string]int{}
	if len(b) == 0 {
		return m
	}
	for _, l := range strings.Split(strings.TrimRight(string(b), "\n"), "\n") {
		m[strings.TrimRight(l, "\r")]++
	}
	return m
}

// changes compares the files a bee wrote against the snapshot taken before it ran.
func changes(dir string, before map[string][]byte, existed []string, touched []string) ([]Change, []backup) {
	had := map[string]bool{}
	for _, n := range existed {
		had[n] = true
	}
	var out []Change
	var undo []backup
	seen := map[string]bool{}
	for _, t := range touched {
		rel, ok := inside(dir, t)
		if !ok || seen[rel] {
			continue
		}
		seen[rel] = true
		after, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			continue
		}
		old, kept := before[rel]
		if had[rel] && !kept {
			continue // too large to back up
		}
		if had[rel] && hash(old) == hash(after) {
			continue
		}
		c := Change{Path: rel, New: !had[rel]}
		was, now := lines(old), lines(after)
		for l, n := range now {
			c.Added += max(0, n-was[l])
		}
		for l, n := range was {
			c.Removed += max(0, n-now[l])
		}
		out = append(out, c)
		undo = append(undo, backup{rel, old, c.New, hash(after)})
	}
	return out, undo
}

// restore puts files back, but only if nothing changed them since the run.
func restore(dir string, files []backup) error {
	for _, f := range files {
		now, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(f.Path)))
		if errors.Is(err, fs.ErrNotExist) && f.New {
			continue
		}
		if err != nil {
			return fmt.Errorf("cannot read %s: %w", f.Path, err)
		}
		if hash(now) != f.After {
			return fmt.Errorf("%s was edited after this run, so nothing was undone", f.Path)
		}
	}
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f.Path))
		if f.New {
			if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		} else if err := os.WriteFile(p, f.Before, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func writeAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
