package sidecar

import (
	"os"
	"path/filepath"
	"testing"
)

func tempSource(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestWriteContentAndOverwrite(t *testing.T) {
	dir := t.TempDir()
	source := tempSource(t, dir, "a b.txt")
	target := Target(source, "sha256")
	if err := os.WriteFile(target, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	protected, err := ProtectedKeys([]string{source})
	if err != nil {
		t.Fatal(err)
	}
	digest := []byte{0x12, 0x34, 0xab, 0xcd}
	if err := Write(source, "sha256", digest, protected); err != nil {
		t.Fatalf("Write: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if want := "1234abcd  a b.txt\n"; string(got) != want {
		t.Fatalf("sidecar content = %q, want %q", got, want)
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".hashtool-*"))
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}
}

func TestWriteRefusesProtectedTarget(t *testing.T) {
	dir := t.TempDir()
	source := tempSource(t, dir, "a.txt")
	target := Target(source, "sha256")
	if err := os.WriteFile(target, []byte("keep me\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	protected, err := ProtectedKeys([]string{source, target})
	if err != nil {
		t.Fatal(err)
	}
	if err := Write(source, "sha256", []byte{1}, protected); err == nil {
		t.Fatal("Write overwrote a protected input")
	}
	got, _ := os.ReadFile(target)
	if string(got) != "keep me\n" {
		t.Fatalf("protected file changed: %q", got)
	}
}

func TestWriteReportsDirectoryTarget(t *testing.T) {
	dir := t.TempDir()
	source := tempSource(t, dir, "a.txt")
	target := Target(source, "sha256")
	if err := os.Mkdir(target, 0o755); err != nil {
		t.Fatal(err)
	}
	protected, _ := ProtectedKeys([]string{source})
	if err := Write(source, "sha256", []byte{1}, protected); err == nil {
		t.Fatal("Write succeeded when target was a directory")
	}
	matches, _ := filepath.Glob(filepath.Join(dir, ".hashtool-*"))
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %v", matches)
	}
}
