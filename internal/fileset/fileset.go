// Package fileset expands CLI and GUI inputs into a deterministic list of files.
package fileset

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"hashtool/internal/pathutil"
)

// Options controls directory traversal and regex filtering.
type Options struct {
	Recursive bool
	Regex     *regexp.Regexp
}

// Collect expands roots into regular files. Regexes are matched against the
// slash-normalized path relative to each root. Symlinks below a root are
// skipped so directory links cannot create loops.
func Collect(roots []string, opts Options) ([]string, []error) {
	var (
		files  []string
		errors []error
		seen   = make(map[string]bool)
	)

	addFile := func(path string) {
		key, err := pathutil.Key(path)
		if err != nil {
			errors = append(errors, fmt.Errorf("%s: %w", path, err))
			return
		}
		if seen[key] {
			return
		}
		seen[key] = true
		files = append(files, path)
	}

	var scanDir func(dir, rel string)
	scanDir = func(dir, rel string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			errors = append(errors, fmt.Errorf("%s: %w", dir, err))
			return
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			if entry.Type()&os.ModeSymlink != 0 {
				// Do not follow file or directory links inside a root.
				continue
			}
			if entry.IsDir() {
				if opts.Recursive {
					scanDir(path, filepath.Join(rel, entry.Name()))
				}
				continue
			}
			info, err := entry.Info()
			if err != nil {
				errors = append(errors, fmt.Errorf("%s: %w", path, err))
				continue
			}
			if !info.Mode().IsRegular() {
				continue
			}
			relPath := filepath.ToSlash(filepath.Join(rel, entry.Name()))
			if opts.Regex != nil && !opts.Regex.MatchString(relPath) {
				continue
			}
			addFile(path)
		}
	}

	for _, root := range roots {
		info, err := os.Stat(root)
		if err != nil {
			errors = append(errors, fmt.Errorf("%s: %w", root, err))
			continue
		}
		if info.IsDir() {
			// os.Stat deliberately follows a symlinked root; symlinks within
			// the tree are skipped by scanDir.
			scanDir(root, "")
			continue
		}
		if !info.Mode().IsRegular() {
			errors = append(errors, fmt.Errorf("%s: not a regular file", root))
			continue
		}
		relPath := filepath.ToSlash(filepath.Base(root))
		if opts.Regex != nil && !opts.Regex.MatchString(relPath) {
			continue
		}
		addFile(root)
	}

	return files, errors
}

// RegexMatches reports whether a relative path matches the filter. It is
// exported for callers that need to explain why an input was filtered out.
func RegexMatches(re *regexp.Regexp, relPath string) bool {
	if re == nil {
		return true
	}
	return re.MatchString(strings.ReplaceAll(relPath, `\`, "/"))
}
