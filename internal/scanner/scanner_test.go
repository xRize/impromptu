package scanner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScoreFile(t *testing.T) {
	cases := []struct {
		path string
		want int
	}{
		{"README.md", 100},
		{"docs/readme.txt", 100},
		{"LICENSE", 100},
		{"go.mod", 95},
		{"package.json", 95},
		{"pyproject.toml", 95},
		{"Cargo.toml", 95},
		{"requirements.txt", 90},
		{"Makefile", 90},
		{"justfile", 90},
		{"Dockerfile", 85},
		{"main.go", 80},
		{"src/lib.rs", 80},
		{"app.py", 80},
		{"component.tsx", 80},
		{"guide.md", 60},
		{"config.yaml", 40},
		{"settings.json", 40},
		{"foo_test.go", 20},
		{"generated.proto", 20},
		{"data.csv", 10},
		{"unknown", 10},
	}
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			got := scoreFile(tc.path)
			if got != tc.want {
				t.Errorf("scoreFile(%q) = %d, want %d", tc.path, got, tc.want)
			}
		})
	}
}

func TestDefaultIgnored(t *testing.T) {
	cases := []struct {
		rel     string
		isDir   bool
		ignored bool
	}{
		{".git", true, true},
		{"node_modules/package/index.js", false, true},
		{"vendor/github.com/foo/bar.go", false, true},
		{"dist/bundle.js", false, true},
		{"build/out.o", false, true},
		{"src/main.go", false, false},
		{"docs/readme.md", false, false},
		{"package-lock.json", false, true},
		{"debug.log", false, true},
		{"temp.tmp", false, true},
		{"image.png", false, true},
		{"archive.zip", false, true},
		{"app.exe", false, true},
	}
	for _, tc := range cases {
		t.Run(tc.rel, func(t *testing.T) {
			got := defaultIgnored(tc.rel, tc.isDir)
			if got != tc.ignored {
				t.Errorf("defaultIgnored(%q, %v) = %v, want %v", tc.rel, tc.isDir, got, tc.ignored)
			}
		})
	}
}

func TestGitignoreParsing(t *testing.T) {
	lines := []string{
		"# comment",
		"",
		"*.log",
		"build/",
		"/secret.txt",
		"!important.log",
	}
	m := &gitignoreMatcher{}
	for _, line := range lines {
		p, ok := parseGitignoreLine(line)
		if !ok {
			continue
		}
		m.patterns = append(m.patterns, p)
	}
	if len(m.patterns) != 4 {
		t.Fatalf("expected 4 parsed patterns, got %d", len(m.patterns))
	}
	if !m.ignored("debug.log", false) {
		t.Errorf("expected debug.log to be ignored")
	}
	if m.ignored("important.log", false) {
		t.Errorf("expected important.log not to be ignored by negation")
	}
	if !m.ignored("build", true) {
		t.Errorf("expected build directory to be ignored")
	}
	if m.ignored("build/output.js", false) {
		t.Errorf("expected build/output.js not to be ignored")
	}
	if !m.ignored("secret.txt", false) {
		t.Errorf("expected secret.txt at root to be ignored")
	}
	if m.ignored("src/secret.txt", false) {
		t.Errorf("expected src/secret.txt not to be ignored by anchored /secret.txt")
	}
}

func TestScanIgnoresAndRanks(t *testing.T) {
	tmp := t.TempDir()
	mustWrite(t, filepath.Join(tmp, "README.md"), "# Project\n")
	mustWrite(t, filepath.Join(tmp, "go.mod"), "module example\n")
	mustWrite(t, filepath.Join(tmp, "main.go"), "package main\n")
	mustWrite(t, filepath.Join(tmp, "node_modules", "foo", "index.js"), "console.log()\n")
	mustWrite(t, filepath.Join(tmp, "dist", "bundle.js"), "alert()\n")
	mustWrite(t, filepath.Join(tmp, "secret.txt"), "secret\n")
	mustWrite(t, filepath.Join(tmp, "app.log"), "log\n")
	mustWrite(t, filepath.Join(tmp, "image.png"), "not-really-binary")
	mustWrite(t, filepath.Join(tmp, "large.go"), strings.Repeat("// line\n", 2000))

	// .gitignore excludes secret.txt and *.log.
	mustWrite(t, filepath.Join(tmp, ".gitignore"), "secret.txt\n*.log\n")

	ctx, err := Scan(tmp)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	paths := make(map[string]bool)
	importance := make(map[string]int)
	for _, s := range ctx.Snippets {
		paths[s.Path] = true
		importance[s.Path] = s.Importance
	}

	for _, p := range []string{"README.md", "go.mod", "main.go"} {
		if !paths[p] {
			t.Errorf("expected %s in snippets", p)
		}
	}
	for _, p := range []string{"secret.txt", "app.log", "node_modules/foo/index.js", "dist/bundle.js"} {
		if paths[p] {
			t.Errorf("expected %s to be excluded", p)
		}
	}
	if paths["image.png"] {
		t.Errorf("expected image.png binary to be excluded")
	}

	if importance["README.md"] <= importance["go.mod"] {
		t.Errorf("expected README.md importance (%d) > go.mod (%d)", importance["README.md"], importance["go.mod"])
	}
	if importance["go.mod"] <= importance["main.go"] {
		t.Errorf("expected go.mod importance (%d) > main.go (%d)", importance["go.mod"], importance["main.go"])
	}

	// 50KB cap.
	if len(ctx.Snippets[len(ctx.Snippets)-1].Content) > MaxFileBytes {
		t.Errorf("large.go content exceeded MaxFileBytes")
	}
}

func TestRenderContextBudget(t *testing.T) {
	ctx := &ProjectContext{
		Snippets: []FileSnippet{
			{Path: "README.md", Importance: 100, Content: strings.Repeat("a", 100)},
			{Path: "go.mod", Importance: 95, Content: strings.Repeat("b", 100)},
			{Path: "main.go", Importance: 80, Content: strings.Repeat("c", 100)},
		},
	}

	header := "--- file: README.md (importance: 100) ---\n"
	firstBlock := len(header) + 100

	out := ctx.RenderContext(firstBlock + 50)
	if !strings.Contains(out, "README.md") {
		t.Errorf("expected README.md in output")
	}
	if !strings.Contains(out, "go.mod") {
		t.Errorf("expected go.mod in output")
	}
	if len(out) > firstBlock+len("--- file: go.mod (importance: 95) ---\n")+50+utf8MaxOverhead {
		t.Errorf("RenderContext exceeded expected budget: got %d bytes", len(out))
	}

	out = ctx.RenderContext(len(header) + 10)
	if !strings.Contains(out, "README.md") {
		t.Errorf("expected at least README.md even when budget is tight")
	}
}

func TestLooksLikeText(t *testing.T) {
	if looksLikeText([]byte{0, 1, 2, 3}) {
		t.Errorf("expected binary bytes to be rejected")
	}
	if !looksLikeText([]byte("hello world\n")) {
		t.Errorf("expected plain text to be accepted")
	}
}

func TestSummary(t *testing.T) {
	ctx := &ProjectContext{Root: "/tmp/proj", Snippets: []FileSnippet{{Path: "a.go", Content: "abc"}}}
	want := "Indexed 1 files from /tmp/proj (3 bytes)"
	if got := ctx.Summary(); got != want {
		t.Errorf("Summary() = %q, want %q", got, want)
	}
	if got := (&ProjectContext{}).Summary(); got != "No files indexed." {
		t.Errorf("empty Summary() = %q, want %q", got, "No files indexed.")
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

const utf8MaxOverhead = 4 // safety margin for truncated runes
