package fileset

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

func writeFile(t *testing.T, dir, rel string) string {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func baseNames(paths []string) []string {
	out := make([]string, len(paths))
	for i, path := range paths {
		out[i] = filepath.Base(path)
	}
	return out
}

func TestCollectNonRecursive(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.txt")
	writeFile(t, dir, "z.bin")
	writeFile(t, dir, filepath.Join("sub", "b.txt"))

	files, errs := Collect([]string{dir}, Options{})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	want := []string{"a.txt", "z.bin"}
	got := baseNames(files)
	if len(got) != len(want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("files = %v, want %v", got, want)
		}
	}
}

func TestCollectRecursiveAndRegex(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.txt")
	writeFile(t, dir, filepath.Join("sub", "b.txt"))
	writeFile(t, dir, filepath.Join("sub", "c.bin"))
	writeFile(t, dir, filepath.Join("sub", "deep", "d.txt"))

	files, errs := Collect([]string{dir}, Options{Recursive: true, Regex: regexp.MustCompile(`^sub/.*\.txt$`)})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(files) != 2 {
		t.Fatalf("files = %v, want two matches", baseNames(files))
	}
	want := map[string]bool{"b.txt": true, "d.txt": true}
	for _, path := range files {
		if !want[filepath.Base(path)] {
			t.Fatalf("unexpected file %s", path)
		}
	}
}

func TestCollectDirectFileAndDedupe(t *testing.T) {
	dir := t.TempDir()
	a := writeFile(t, dir, "a.txt")
	writeFile(t, dir, "b.bin")

	files, errs := Collect([]string{dir, a}, Options{Recursive: true})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if len(files) != 2 {
		t.Fatalf("files = %v, want deduplicated two files", files)
	}

	files, _ = Collect([]string{a}, Options{Regex: regexp.MustCompile(`\.bin$`)})
	if len(files) != 0 {
		t.Fatalf("filtered direct file was not excluded: %v", files)
	}
}

func TestCollectReportsMissingRoot(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	files, errs := Collect([]string{missing}, Options{})
	if len(files) != 0 {
		t.Fatalf("files = %v, want none", files)
	}
	if len(errs) != 1 {
		t.Fatalf("errors = %v, want one", errs)
	}
}

func TestCollectSkipsSymlinks(t *testing.T) {
	dir := t.TempDir()
	target := writeFile(t, dir, "target.txt")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks are unavailable: %v", err)
	}
	dirLink := filepath.Join(dir, "linked-dir")
	realDir := filepath.Join(dir, "real-dir")
	if err := os.Mkdir(realDir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, realDir, "nested.txt")
	if err := os.Symlink(realDir, dirLink); err != nil {
		t.Skipf("directory symlinks are unavailable: %v", err)
	}

	files, errs := Collect([]string{dir}, Options{Recursive: true})
	if len(errs) != 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	for _, path := range files {
		name := filepath.Base(path)
		if name == "link.txt" || name == "nested.txt" {
			t.Fatalf("symlink target was included via %s", path)
		}
	}
}
