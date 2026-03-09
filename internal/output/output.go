package output

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
)

func ResolvePath(pattern, host, urlPath string) (string, string, error) {
	slug, normalizedPath := deriveParts(urlPath)
	replacements := map[string]string{
		"{slug}": slug,
		"{path}": normalizedPath,
		"{host}": sanitize(host),
	}
	rel := pattern
	for k, v := range replacements {
		rel = strings.ReplaceAll(rel, k, v)
	}
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return "", "", fmt.Errorf("resolved path is empty")
	}
	rel = strings.TrimPrefix(rel, "/")
	rel = filepath.ToSlash(path.Clean("/" + rel))
	rel = strings.TrimPrefix(rel, "/")
	if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || strings.Contains(rel, "/../") {
		return "", "", fmt.Errorf("invalid resolved path")
	}
	return rel, slug, nil
}

func EnsureUniquePath(relPath, key string, used map[string]string) string {
	if prev, ok := used[relPath]; !ok || prev == key {
		used[relPath] = key
		return relPath
	}
	ext := path.Ext(relPath)
	stem := strings.TrimSuffix(relPath, ext)
	h := shortHash(key)
	candidate := fmt.Sprintf("%s-%s%s", stem, h, ext)
	counter := 1
	for {
		if prev, ok := used[candidate]; !ok || prev == key {
			used[candidate] = key
			return candidate
		}
		candidate = fmt.Sprintf("%s-%s-%d%s", stem, h, counter, ext)
		counter++
	}
}

func WriteIfChanged(baseDir, relPath, content string, dryRun bool) (written bool, unchanged bool, fullPath string, err error) {
	fullPath = filepath.Join(baseDir, filepath.FromSlash(relPath))
	// #nosec G304 -- fullPath is resolved from validated template/output directory.
	if existing, readErr := os.ReadFile(fullPath); readErr == nil {
		if string(existing) == content {
			return false, true, fullPath, nil
		}
	}
	if dryRun {
		return false, false, fullPath, nil
	}
	// #nosec G301 -- CLI output directories are expected to be user-readable/traversable.
	if err := os.MkdirAll(filepath.Dir(fullPath), 0o755); err != nil {
		return false, false, fullPath, err
	}
	// #nosec G306 -- generated markdown is intentionally shareable in repos.
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		return false, false, fullPath, err
	}
	return true, false, fullPath, nil
}

func SHA256Hex(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:])
}

func shortHash(input string) string {
	sum := sha256.Sum256([]byte(input))
	return hex.EncodeToString(sum[:4])
}

func deriveParts(rawPath string) (slug string, normalizedPath string) {
	p := strings.Trim(rawPath, "/")
	if p == "" {
		return "index", "index"
	}
	segments := strings.Split(p, "/")
	for i, seg := range segments {
		segments[i] = sanitize(seg)
	}
	normalizedPath = strings.Join(segments, "/")
	slug = segments[len(segments)-1]
	if slug == "" {
		slug = "index"
	}
	return slug, normalizedPath
}

func sanitize(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return "index"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsNumber(r):
			b.WriteRune(r)
		case r == '-', r == '_', r == '/':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	out := strings.Trim(b.String(), "-_")
	out = strings.ReplaceAll(out, "//", "/")
	if out == "" {
		return "index"
	}
	return out
}
