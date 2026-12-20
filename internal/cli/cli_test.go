package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hashtool/internal/hashes"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStringModeKnownVector(t *testing.T) {
	code, out, errOut := runCLI(t, "-h", "SHA-256", "-s", "abc")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad") {
		t.Fatalf("output did not contain the expected digest:\n%s", out)
	}
	if !strings.Contains(out, "string #1 (3 bytes, UTF-8)") {
		t.Fatalf("output did not identify the string input:\n%s", out)
	}
}

func TestDefaultCalculatesAllHashes(t *testing.T) {
	code, out, errOut := runCLI(t, "-s", "abc")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if got, want := countDigestLines(out), len(hashes.All()); got != want {
		t.Fatalf("digest lines = %d, want %d (all algorithms)\n%s", got, want, out)
	}
	for _, id := range []string{"md5", "sha256", "sha3-256", "shake256-512", "blake2s-160", "blake3", "xxh3-128"} {
		if !strings.Contains(out, "  "+id) {
			t.Fatalf("output missing %s:\n%s", id, out)
		}
	}
}

func countDigestLines(out string) int {
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "  ") && strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

func TestHashSelectionCaseInsensitiveAndOrdered(t *testing.T) {
	code, out, errOut := runCLI(t, "-h", "SHA-256,blake3,sha2-256", "-s", "abc")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if got := countDigestLines(out); got != 2 {
		t.Fatalf("digest lines = %d, want 2\n%s", got, out)
	}
	if sha, blake := strings.Index(out, "  sha256"), strings.Index(out, "  blake3"); sha < 0 || blake < 0 || sha > blake {
		t.Fatalf("hash output order was not preserved:\n%s", out)
	}
}

func TestStringDoesNotAppendNewline(t *testing.T) {
	_, withoutNewline, _ := runCLI(t, "-h", "sha256", "-s", "abc")
	_, withNewline, _ := runCLI(t, "-h", "sha256", "-s", "abc\n")
	if withoutNewline == withNewline {
		t.Fatalf("newline was not part of the hashed bytes:\n%s", withoutNewline)
	}
}

func TestStrictFileAndOverwriteSidecar(t *testing.T) {
	dir := t.TempDir()
	file := writeFile(t, dir, "data.bin", "abc")
	target := file + ".sha256"
	if err := os.WriteFile(target, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	code, _, errOut := runCLI(t, "-h", "sha256", "-o", "-t", file)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	want := "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  data.bin\n"
	if string(got) != want {
		t.Fatalf("sidecar = %q, want %q", got, want)
	}
}

func TestAllHashesWriteAllSidecars(t *testing.T) {
	dir := t.TempDir()
	file := writeFile(t, dir, "data.bin", "abc")
	code, out, errOut := runCLI(t, "-o", "-t", file)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if got, want := countDigestLines(out), len(hashes.All()); got != want {
		t.Fatalf("digest lines = %d, want %d", got, want)
	}
	for _, spec := range hashes.All() {
		target := file + "." + spec.ID
		if _, err := os.Stat(target); err != nil {
			t.Fatalf("missing sidecar for %s: %v", spec.ID, err)
		}
	}
}

func TestRecursiveRegex(t *testing.T) {
	dir := t.TempDir()
	match := writeFile(t, dir, "match.txt", "one")
	deep := writeFile(t, dir, filepath.Join("sub", "deep.txt"), "two")
	skip := writeFile(t, dir, "skip.bin", "three")
	deepSkip := writeFile(t, dir, filepath.Join("sub", "deep.bin"), "four")

	code, out, errOut := runCLI(t, "-r", "-regx", `\.txt$`, "-h", "sha256", dir)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	for _, want := range []string{match, deep} {
		if !strings.Contains(out, want) {
			t.Fatalf("output missing %s:\n%s", want, out)
		}
	}
	for _, unwanted := range []string{skip, deepSkip} {
		if strings.Contains(out, unwanted) {
			t.Fatalf("output unexpectedly included %s:\n%s", unwanted, out)
		}
	}
}

func TestModeErrors(t *testing.T) {
	dir := t.TempDir()
	file := writeFile(t, dir, "data.txt", "abc")
	missing := filepath.Join(dir, "missing.txt")

	tests := []struct {
		name string
		args []string
		code int
	}{
		{name: "no input", args: []string{"-h", "sha256"}, code: 2},
		{name: "target with string", args: []string{"-h", "sha256", "-t", file, "-s", "abc"}, code: 2},
		{name: "target with regex", args: []string{"-h", "sha256", "-t", file, "-regx", "x"}, code: 2},
		{name: "target with path", args: []string{"-h", "sha256", "-t", file, file}, code: 2},
		{name: "string with output", args: []string{"-h", "sha256", "-s", "abc", "-o"}, code: 2},
		{name: "string with recursive", args: []string{"-h", "sha256", "-s", "abc", "-r"}, code: 2},
		{name: "string with path", args: []string{"-h", "sha256", "-s", "abc", file}, code: 2},
		{name: "unknown hash", args: []string{"-h", "nope", "-s", "abc"}, code: 2},
		{name: "invalid regex", args: []string{"-regx", "[", dir}, code: 2},
		{name: "target directory", args: []string{"-t", dir}, code: 2},
		{name: "missing target", args: []string{"-t", missing}, code: 1},
		{name: "no matches", args: []string{"-regx", "THIS_WILL_NOT_MATCH", dir}, code: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, _, _ := runCLI(t, tc.args...)
			if code != tc.code {
				t.Fatalf("exit = %d, want %d (args: %v)", code, tc.code, tc.args)
			}
		})
	}
}

func TestProtectedInputIsNotOverwritten(t *testing.T) {
	dir := t.TempDir()
	file := writeFile(t, dir, "a.txt", "abc")
	other := writeFile(t, dir, "a.txt.sha256", "keep me\n")

	code, _, errOut := runCLI(t, "-h", "sha256", "-o", file, other)
	if code != 1 {
		t.Fatalf("exit = %d, want 1; stderr = %s", code, errOut)
	}
	if !strings.Contains(errOut, "refusing to overwrite input file") {
		t.Fatalf("stderr did not explain the refusal: %s", errOut)
	}
	got, err := os.ReadFile(other)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "keep me\n" {
		t.Fatalf("input file was modified: %q", got)
	}
}

func TestHelpAndVersion(t *testing.T) {
	code, out, errOut := runCLI(t, "--help")
	if code != 0 || errOut != "" {
		t.Fatalf("--help exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, "help flag") || !strings.Contains(out, "use --help") {
		t.Fatalf("help does not explain the -h/--help distinction:\n%s", out)
	}
	if strings.Contains(strings.ToLower(out), "json") {
		t.Fatal("help unexpectedly advertises JSON")
	}

	code, out, _ = runCLI(t, "--version")
	if code != 0 || !strings.HasPrefix(out, "hashtool ") {
		t.Fatalf("--version output = %q, exit = %d", out, code)
	}

	code, _, _ = runCLI(t, "-h")
	if code != 2 {
		t.Fatalf("-h without a value exit = %d, want 2", code)
	}
}

func TestPositionalFiles(t *testing.T) {
	dir := t.TempDir()
	a := writeFile(t, dir, "a.txt", "a")
	b := writeFile(t, dir, "b.txt", "b")
	code, out, errOut := runCLI(t, "-h", "sha256", a, b)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, errOut)
	}
	if !strings.Contains(out, a) || !strings.Contains(out, b) {
		t.Fatalf("positional files missing from output:\n%s", out)
	}
}
