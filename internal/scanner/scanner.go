package scanner

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	MaxFileBytes  = 50 * 1024
	ReadChunkSize = 512
)

// FileSnippet represents a single file's contribution to project context.
type FileSnippet struct {
	Path       string
	Importance int
	Content    string
}

// ProjectContext holds the collected snippets for a directory.
type ProjectContext struct {
	Root     string
	Snippets []FileSnippet
}

// Summary returns a short human-readable overview of the context.
func (pc *ProjectContext) Summary() string {
	if pc == nil || len(pc.Snippets) == 0 {
		return "No files indexed."
	}
	var total int
	for _, s := range pc.Snippets {
		total += len(s.Content)
	}
	return fmt.Sprintf("Indexed %d files from %s (%d bytes)", len(pc.Snippets), pc.Root, total)
}

// RenderContext concatenates snippets up to maxBytes with file headers.
// Snippets are ordered by importance descending, then path. At least one
// snippet is always included even if it exceeds the budget.
func (pc *ProjectContext) RenderContext(maxBytes int) string {
	if pc == nil || len(pc.Snippets) == 0 || maxBytes <= 0 {
		return ""
	}
	ordered := make([]FileSnippet, len(pc.Snippets))
	copy(ordered, pc.Snippets)
	sort.Slice(ordered, func(i, j int) bool {
		if ordered[i].Importance != ordered[j].Importance {
			return ordered[i].Importance > ordered[j].Importance
		}
		return ordered[i].Path < ordered[j].Path
	})

	var b strings.Builder
	remaining := maxBytes
	for i, s := range ordered {
		header := fmt.Sprintf("--- file: %s (importance: %d) ---\n", s.Path, s.Importance)
		block := header + s.Content
		if i > 0 && len(block) > remaining {
			if len(header) < remaining {
				b.WriteString(header)
				remaining -= len(header)
				b.WriteString(truncateBytes(s.Content, remaining))
			}
			break
		}
		b.WriteString(block)
		remaining -= len(block)
	}
	return b.String()
}

// truncateBytes returns s truncated to at most n bytes without breaking a UTF-8 rune.
func truncateBytes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && n < len(s) {
		if utf8.RuneStart(s[n]) {
			break
		}
		n--
	}
	return s[:n]
}

// Scan walks dir recursively, applying ignore rules and ranking files by importance.
// It respects both the built-in ignore list and any .gitignore files encountered
// in the directory tree (patterns apply relative to the directory containing the
// .gitignore file).
func Scan(dir string) (*ProjectContext, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve scan directory: %w", err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("stat scan directory: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("scan target is not a directory: %s", abs)
	}

	ctx := &ProjectContext{Root: abs}
	err = scanDir(abs, abs, ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("scan directory: %w", err)
	}
	sort.Slice(ctx.Snippets, func(i, j int) bool {
		if ctx.Snippets[i].Importance != ctx.Snippets[j].Importance {
			return ctx.Snippets[i].Importance > ctx.Snippets[j].Importance
		}
		return ctx.Snippets[i].Path < ctx.Snippets[j].Path
	})
	return ctx, nil
}

// scanDir recursively scans root-relative directories. stack is the set of
// gitignore matchers active for parent directories, with the last element being
// the closest matcher.
func scanDir(root, dir string, ctx *ProjectContext, stack []*gitignoreMatcher) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read directory %s: %w", dir, err)
	}

	// Load local .gitignore if present.
	relRoot, err := filepath.Rel(root, dir)
	if err != nil {
		return err
	}
	relRoot = filepath.ToSlash(relRoot)
	local, err := loadGitignore(dir, relRoot)
	if err != nil {
		return fmt.Errorf("load .gitignore in %s: %w", dir, err)
	}
	if len(local.patterns) > 0 {
		stack = append(stack, local)
	}

	for _, entry := range entries {
		full := filepath.Join(dir, entry.Name())
		rel, err := filepath.Rel(root, full)
		if err != nil {
			return err
		}
		isDir := entry.IsDir()

		if defaultIgnored(rel, isDir) {
			continue
		}
		if ignoredByStack(stack, rel, isDir) {
			continue
		}

		if isDir {
			if err := scanDir(root, full, ctx, stack); err != nil {
				return err
			}
			continue
		}

		ext := strings.ToLower(filepath.Ext(full))
		if binaryExtension(ext) {
			continue
		}
		content, ok, err := readTextFile(full)
		if err != nil {
			// Skip files we cannot read.
			continue
		}
		if !ok {
			continue
		}
		ctx.Snippets = append(ctx.Snippets, FileSnippet{
			Path:       rel,
			Importance: scoreFile(rel),
			Content:    content,
		})
	}
	return nil
}

func ignoredByStack(stack []*gitignoreMatcher, rel string, isDir bool) bool {
	for i := len(stack) - 1; i >= 0; i-- {
		m := stack[i]
		// rel is relative to the project root; make it relative to this matcher's root.
		localRel, err := filepath.Rel(m.relRoot, rel)
		if err != nil {
			continue
		}
		if m.ignored(localRel, isDir) {
			return true
		}
	}
	return false
}

func defaultIgnored(rel string, isDir bool) bool {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	base := strings.ToLower(parts[len(parts)-1])

	ignoredDirs := map[string]bool{
		".git": true, "node_modules": true, "vendor": true,
		"dist": true, "build": true, ".venv": true,
		"__pycache__": true, ".DS_Store": true,
	}
	for _, p := range parts {
		if ignoredDirs[p] {
			return true
		}
	}

	if isDir {
		return false
	}

	lockfiles := map[string]bool{
		"package-lock.json": true, "yarn.lock": true, "pnpm-lock.yaml": true,
		"composer.lock": true, "poetry.lock": true, "cargo.lock": true,
		"gemfile.lock": true,
	}
	if lockfiles[base] {
		return true
	}

	ignoredExts := map[string]bool{
		".lock": true, ".log": true, ".tmp": true, ".swp": true,
		".zip": true, ".tar": true, ".gz": true, ".rar": true,
		".exe": true, ".dll": true, ".so": true, ".dylib": true,
		".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
		".bmp": true, ".svg": true, ".ico": true,
		".mp3": true, ".mp4": true, ".avi": true, ".mov": true,
		".pdf": true, ".doc": true, ".docx": true, ".xls": true,
	}
	ext := strings.ToLower(filepath.Ext(base))
	return ignoredExts[ext]
}

func binaryExtension(ext string) bool {
	return map[string]bool{
		".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
		".bmp": true, ".ico": true, ".tif": true, ".tiff": true,
		".webp": true, ".svg": true,
		".mp3": true, ".mp4": true, ".avi": true, ".mov": true,
		".mkv": true, ".flv": true, ".wmv": true, ".m4a": true,
		".ogg": true, ".wav": true, ".flac": true,
		".zip": true, ".tar": true, ".gz": true, ".bz2": true,
		".xz": true, ".7z": true, ".rar": true,
		".exe": true, ".dll": true, ".so": true, ".dylib": true,
		".bin": true, ".dat": true, ".db": true, ".sqlite": true,
		".pdf": true, ".doc": true, ".docx": true, ".xls": true,
		".xlsx": true, ".ppt": true, ".pptx": true,
	}[ext]
}

func readTextFile(path string) (string, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", false, err
	}
	defer f.Close()

	buf := make([]byte, ReadChunkSize)
	n, err := io.ReadFull(f, buf)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return "", false, err
	}
	if !looksLikeText(buf[:n]) {
		return "", false, nil
	}

	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", false, err
	}
	limited := io.LimitReader(f, MaxFileBytes)
	out, err := io.ReadAll(limited)
	if err != nil {
		return "", false, err
	}
	if !utf8.Valid(out) {
		return "", false, nil
	}
	return string(out), true, nil
}

func looksLikeText(buf []byte) bool {
	if len(buf) == 0 {
		return false
	}
	nonPrint := 0
	for _, b := range buf {
		if b == 0 {
			return false
		}
		if b < 0x20 && b != '\t' && b != '\n' && b != '\r' {
			nonPrint++
		}
	}
	return float64(nonPrint)/float64(len(buf)) < 0.3
}

func scoreFile(rel string) int {
	base := strings.ToLower(filepath.Base(rel))
	ext := strings.ToLower(filepath.Ext(rel))

	if strings.HasPrefix(base, "readme") || base == "license" || base == "copying" {
		return 100
	}

	manifests := map[string]int{
		"go.mod": 95, "package.json": 95, "pyproject.toml": 95,
		"cargo.toml": 95, "requirements.txt": 90, "makefile": 90,
		"justfile": 90, "dockerfile": 85, "compose.yaml": 85,
		"compose.yml": 85,
	}
	if score, ok := manifests[base]; ok {
		return score
	}

	if strings.Contains(base, "_test") || strings.Contains(base, ".test") ||
		strings.Contains(base, "generated") || strings.HasSuffix(base, ".gen.go") {
		return 20
	}

	sourceExts := map[string]bool{
		".go": true, ".rs": true, ".py": true, ".js": true,
		".ts": true, ".tsx": true, ".jsx": true, ".c": true,
		".cpp": true, ".h": true, ".hpp": true, ".java": true,
		".kt": true, ".rb": true, ".sh": true, ".bash": true,
		".zsh": true, ".fish": true, ".ps1": true,
	}
	if sourceExts[ext] {
		return 80
	}

	if ext == ".md" || ext == ".txt" || ext == ".rst" {
		return 60
	}

	configExts := map[string]bool{
		".yml": true, ".yaml": true, ".toml": true,
		".json": true, ".ini": true, ".conf": true,
	}
	if configExts[ext] {
		return 40
	}

	return 10
}
