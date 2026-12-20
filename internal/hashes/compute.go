package hashes

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

const readBufferSize = 1 << 20

// Digest is one algorithm's result.
type Digest struct {
	Spec Spec
	Sum  []byte
}

// Hex returns the lowercase hexadecimal digest.
func (d Digest) Hex() string {
	return hex.EncodeToString(d.Sum)
}

// ComputeReader streams r into every selected hash in a single pass.
// progress, when non-nil, is called with the cumulative number of bytes read.
func ComputeReader(ctx context.Context, r io.Reader, selected []Spec, progress func(int64)) ([]Digest, int64, error) {
	hashers := make([]Hasher, len(selected))
	for i, spec := range selected {
		h, err := spec.new()
		if err != nil {
			return nil, 0, fmt.Errorf("create %s hasher: %w", spec.ID, err)
		}
		hashers[i] = h
	}

	buf := make([]byte, readBufferSize)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, total, err
		}

		n, readErr := r.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			for _, h := range hashers {
				if _, err := h.Write(chunk); err != nil {
					return nil, total, fmt.Errorf("write to hasher: %w", err)
				}
			}
			total += int64(n)
			if progress != nil {
				progress(total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, total, readErr
		}
	}

	out := make([]Digest, len(selected))
	for i, spec := range selected {
		sum := hashers[i].Sum()
		if len(sum) != spec.Size {
			return nil, total, fmt.Errorf("%s produced %d bytes, expected %d", spec.ID, len(sum), spec.Size)
		}
		out[i] = Digest{Spec: spec, Sum: sum}
	}
	return out, total, nil
}

// HashFile hashes one file in a single streaming pass.
func HashFile(ctx context.Context, path string, selected []Spec, progress func(int64)) ([]Digest, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	return ComputeReader(ctx, f, selected, progress)
}

// HashBytes hashes an in-memory byte slice.
func HashBytes(ctx context.Context, data []byte, selected []Spec, progress func(int64)) ([]Digest, int64, error) {
	return ComputeReader(ctx, bytes.NewReader(data), selected, progress)
}
