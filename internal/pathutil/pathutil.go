// Package pathutil contains helpers for stable path comparisons.
package pathutil

import (
	"path/filepath"
	"runtime"
	"strings"
)

// Key returns a canonical comparison key for a filesystem path.
// Windows comparisons are case-insensitive; other platforms preserve case.
func Key(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	if runtime.GOOS == "windows" {
		abs = strings.ToLower(abs)
	}
	return abs, nil
}
