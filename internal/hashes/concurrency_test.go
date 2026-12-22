package hashes

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type concurrencyGate struct {
	entered chan struct{}
	release chan struct{}
}

func newConcurrencyGate(expected int) *concurrencyGate {
	gate := &concurrencyGate{
		entered: make(chan struct{}, expected),
		release: make(chan struct{}),
	}
	go func() {
		for i := 0; i < expected; i++ {
			<-gate.entered
		}
		close(gate.release)
	}()
	return gate
}

type gateHasher struct {
	gate *concurrencyGate
	size int
}

func (h *gateHasher) Write(p []byte) (int, error) {
	select {
	case h.gate.entered <- struct{}{}:
	case <-h.gate.release:
		return len(p), nil
	}
	select {
	case <-h.gate.release:
		return len(p), nil
	case <-time.After(2 * time.Second):
		return 0, errors.New("hash workers did not run concurrently")
	}
}

func (h *gateHasher) Sum() []byte { return make([]byte, h.size) }
func (h *gateHasher) Size() int   { return h.size }

func gateSpec(id string, gate *concurrencyGate) Spec {
	return Spec{
		ID:          id,
		DisplayName: id,
		Category:    CategorySHA2,
		Security:    SecuritySecure,
		Size:        1,
		new: func() (Hasher, error) {
			return &gateHasher{gate: gate, size: 1}, nil
		},
	}
}

func TestComputeReaderRunsHashesConcurrently(t *testing.T) {
	gate := newConcurrencyGate(2)
	selected := []Spec{
		gateSpec("gate-one", gate),
		gateSpec("gate-two", gate),
	}
	if _, _, err := ComputeReader(
		context.Background(),
		strings.NewReader("abc"),
		selected,
		nil,
	); err != nil {
		t.Fatalf("ComputeReader did not run two hash workers concurrently: %v", err)
	}
}

func TestHashFilesRunsFilesConcurrently(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		writeTestFile(t, dir, "one.bin", "abc"),
		writeTestFile(t, dir, "two.bin", "def"),
	}

	gate := newConcurrencyGate(2)
	results := HashFiles(
		context.Background(),
		files,
		[]Spec{gateSpec("gate", gate)},
		2,
		nil,
	)
	for _, result := range results {
		if result.Err != nil {
			t.Fatalf("%s: %v", result.Path, result.Err)
		}
	}
}

func TestHashFilesPreservesOrderAndProgress(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		writeTestFile(t, dir, "one.bin", "abc"),
		writeTestFile(t, dir, "two.bin", "defgh"),
	}
	selected, err := Select([]string{"sha256", "blake3"})
	if err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	progress := make(map[int]int64)
	results := HashFiles(context.Background(), files, selected, 2, func(index int, bytesRead int64) {
		mu.Lock()
		if bytesRead > progress[index] {
			progress[index] = bytesRead
		}
		mu.Unlock()
	})
	if len(results) != 2 {
		t.Fatalf("results = %d, want 2", len(results))
	}
	for i, result := range results {
		if result.Index != i || result.Path != files[i] {
			t.Fatalf("result %d out of order: index=%d path=%s", i, result.Index, result.Path)
		}
		if result.Err != nil {
			t.Fatalf("%s: %v", result.Path, result.Err)
		}
		if len(result.Digests) != 2 {
			t.Fatalf("%s returned %d digests, want 2", result.Path, len(result.Digests))
		}
	}
	if result, _, err := HashFile(
		context.Background(), files[0], selected, nil,
	); err != nil {
		t.Fatal(err)
	} else if results[0].Digests[0].Hex() != result[0].Hex() {
		t.Fatalf("first file digest changed: %s != %s", results[0].Digests[0].Hex(), result[0].Hex())
	}

	mu.Lock()
	defer mu.Unlock()
	if progress[0] != 3 || progress[1] != 5 {
		t.Fatalf("progress = %v, want {0:3 1:5}", progress)
	}
}

func TestHashFilesAlreadyCancelled(t *testing.T) {
	dir := t.TempDir()
	files := []string{
		writeTestFile(t, dir, "one.bin", "abc"),
		writeTestFile(t, dir, "two.bin", "def"),
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	results := HashFiles(ctx, files, All(), 2, nil)
	for _, result := range results {
		if result.Err == nil {
			t.Fatalf("%s has no cancellation error", result.Path)
		}
	}
}

func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}
