// Package sidecar writes GNU-style checksum sidecar files.
package sidecar

import (
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"

	"hashtool/internal/pathutil"
)

// Target returns the sidecar path for a source file and hash identifier.
func Target(path, hashID string) string {
	return path + "." + hashID
}

// ProtectedKeys builds the case-normalized path set used to prevent a
// sidecar from overwriting an input file.
func ProtectedKeys(paths []string) (map[string]struct{}, error) {
	out := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		key, err := pathutil.Key(path)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out[key] = struct{}{}
	}
	return out, nil
}

// Write atomically writes a GNU checksum line for digest to
// <path>.<hashID>. Existing sidecars are replaced. If protected contains the
// target path, the write is refused.
func Write(path, hashID string, digest []byte, protected map[string]struct{}) error {
	target := Target(path, hashID)
	targetKey, err := pathutil.Key(target)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", target, err)
	}
	if _, ok := protected[targetKey]; ok {
		return fmt.Errorf("refusing to overwrite input file %s", target)
	}

	content := fmt.Sprintf("%s  %s\n", hex.EncodeToString(digest), filepath.Base(path))
	dir := filepath.Dir(target)
	tmp, err := os.CreateTemp(dir, ".hashtool-*")
	if err != nil {
		return fmt.Errorf("create temporary sidecar for %s: %w", target, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.WriteString(content); err != nil {
		tmp.Close()
		return fmt.Errorf("write sidecar %s: %w", target, err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod sidecar %s: %w", target, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close sidecar %s: %w", target, err)
	}
	if err := os.Rename(tmpName, target); err != nil {
		return fmt.Errorf("replace sidecar %s: %w", target, err)
	}
	return nil
}
