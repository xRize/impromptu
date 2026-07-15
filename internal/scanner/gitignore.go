package scanner

import (
	"bufio"
	"os"
	"path/filepath"
	"strings"
)

// gitignoreMatcher is a minimal .gitignore pattern matcher.
// relRoot is the directory containing the .gitignore file, expressed relative
// to the project root, using forward slashes.
type gitignoreMatcher struct {
	relRoot  string
	patterns []gitPattern
}

type gitPattern struct {
	pattern    string // cleaned pattern without trailing /
	dirOnly    bool
	negated    bool
	anchored   bool // true if pattern started with /
}

// loadGitignore reads a .gitignore from dir. relRoot is the directory's path
// relative to the project root, using forward slashes, and is used to make
// patterns match relative to the .gitignore file's location.
func loadGitignore(dir, relRoot string) (*gitignoreMatcher, error) {
	m := &gitignoreMatcher{relRoot: relRoot}
	path := filepath.Join(dir, ".gitignore")
	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return m, nil
		}
		return nil, err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		pat, ok := parseGitignoreLine(line)
		if ok {
			m.patterns = append(m.patterns, pat)
		}
	}
	return m, scanner.Err()
}

func parseGitignoreLine(line string) (gitPattern, bool) {
	// Trim trailing spaces unless escaped.
	line = trimTrailingSpaces(line)
	if line == "" {
		return gitPattern{}, false
	}
	if strings.HasPrefix(line, "#") {
		return gitPattern{}, false
	}
	negated := strings.HasPrefix(line, "!")
	if negated {
		line = line[1:]
		if line == "" {
			return gitPattern{}, false
		}
	}
	dirOnly := strings.HasSuffix(line, "/")
	if dirOnly {
		line = strings.TrimSuffix(line, "/")
	}
	anchored := strings.HasPrefix(line, "/")
	if anchored {
		line = line[1:]
	}
	return gitPattern{pattern: line, dirOnly: dirOnly, negated: negated, anchored: anchored}, true
}

func trimTrailingSpaces(s string) string {
	for strings.HasSuffix(s, " ") && !strings.HasSuffix(s, "\\ ") {
		s = strings.TrimSuffix(s, " ")
	}
	if strings.HasSuffix(s, "\\ ") {
		s = s[:len(s)-2] + " "
	}
	return strings.TrimSpace(s)
}

// ignored reports whether relPath (relative to the matcher root, with / separators)
// should be ignored. Directories are identified by isDir.
func (m *gitignoreMatcher) ignored(relPath string, isDir bool) bool {
	if m == nil {
		return false
	}
	relPath = filepath.ToSlash(relPath)
	ignored := false
	for _, p := range m.patterns {
		matched := false
		switch {
		case p.anchored:
			matched = matchGlob(p.pattern, relPath)
		case strings.Contains(p.pattern, "/"):
			// If pattern contains /, anchor it at root implicitly.
			matched = matchGlob(p.pattern, relPath)
		default:
			// Match against any path component.
			matched = matchName(p.pattern, relPath)
		}
		if p.dirOnly && !isDir {
			matched = false
		}
		if matched {
			ignored = !p.negated
		}
	}
	return ignored
}

func matchName(pattern, path string) bool {
	for _, part := range strings.Split(path, "/") {
		if matchGlob(pattern, part) {
			return true
		}
	}
	return false
}

// matchGlob matches pattern against target. It supports * (any chars except /),
// ? (one char except /), and literal characters.
func matchGlob(pattern, target string) bool {
	// Use a simple recursive matcher; gitignore patterns are usually short.
	var rec func(pi, ti int) bool
	rec = func(pi, ti int) bool {
		for pi < len(pattern) && ti < len(target) {
			c := pattern[pi]
			switch c {
			case '*':
				// Try to match the rest of target.
				for i := ti; i <= len(target); i++ {
					if rec(pi+1, i) {
						return true
					}
				}
				return false
			case '?':
				if target[ti] == '/' {
					return false
				}
				pi++
				ti++
			default:
				if c != target[ti] {
					return false
				}
				pi++
				ti++
			}
		}
		// Remaining pattern must be only *.
		for pi < len(pattern) {
			if pattern[pi] != '*' {
				return false
			}
			pi++
		}
		return ti == len(target)
	}
	return rec(0, 0)
}
