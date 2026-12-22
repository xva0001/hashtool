package hashes

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"sync"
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
// Independent hash algorithms are computed concurrently. progress, when
// non-nil, is called with the cumulative number of bytes read.
func ComputeReader(ctx context.Context, r io.Reader, selected []Spec, progress func(int64)) ([]Digest, int64, error) {
	if len(selected) == 0 {
		return []Digest{}, 0, nil
	}
	if len(selected) == 1 {
		return computeReaderSequential(ctx, r, selected[0], progress)
	}
	return computeReaderConcurrent(ctx, r, selected, progress)
}

func computeReaderSequential(ctx context.Context, r io.Reader, spec Spec, progress func(int64)) ([]Digest, int64, error) {
	h, err := spec.new()
	if err != nil {
		return nil, 0, fmt.Errorf("create %s hasher: %w", spec.ID, err)
	}

	buf := make([]byte, readBufferSize)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, total, err
		}

		n, readErr := r.Read(buf)
		if n > 0 {
			if _, err := h.Write(buf[:n]); err != nil {
				return nil, total, fmt.Errorf("write to %s hasher: %w", spec.ID, err)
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

	sum := h.Sum()
	if len(sum) != spec.Size {
		return nil, total, fmt.Errorf("%s produced %d bytes, expected %d", spec.ID, len(sum), spec.Size)
	}
	return []Digest{{Spec: spec, Sum: sum}}, total, nil
}

type chunkJob struct {
	data []byte
	done *sync.WaitGroup
}

func computeReaderConcurrent(ctx context.Context, r io.Reader, selected []Spec, progress func(int64)) ([]Digest, int64, error) {
	hashers := make([]Hasher, len(selected))
	for i, spec := range selected {
		h, err := spec.new()
		if err != nil {
			return nil, 0, fmt.Errorf("create %s hasher: %w", spec.ID, err)
		}
		hashers[i] = h
	}

	jobs := make([]chan chunkJob, len(selected))
	workerErrs := make([]error, len(selected))
	sums := make([][]byte, len(selected))
	var workers sync.WaitGroup

	for i := range selected {
		jobs[i] = make(chan chunkJob)
		workers.Add(1)
		go func(i int) {
			defer workers.Done()
			h := hashers[i]
			spec := selected[i]
			for job := range jobs[i] {
				if _, err := h.Write(job.data); err != nil && workerErrs[i] == nil {
					workerErrs[i] = fmt.Errorf("write to %s hasher: %w", spec.ID, err)
				}
				job.done.Done()
			}
			sum := h.Sum()
			if len(sum) != spec.Size && workerErrs[i] == nil {
				workerErrs[i] = fmt.Errorf("%s produced %d bytes, expected %d", spec.ID, len(sum), spec.Size)
			}
			sums[i] = sum
		}(i)
	}

	stopped := false
	stopWorkers := func() {
		if stopped {
			return
		}
		stopped = true
		for _, ch := range jobs {
			close(ch)
		}
		workers.Wait()
	}
	defer stopWorkers()

	buf := make([]byte, readBufferSize)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			stopWorkers()
			return nil, total, err
		}

		n, readErr := r.Read(buf)
		if n > 0 {
			var chunk sync.WaitGroup
			chunk.Add(len(jobs))
			job := chunkJob{data: buf[:n], done: &chunk}
			for _, ch := range jobs {
				ch <- job
			}
			chunk.Wait()

			total += int64(n)
			if err := firstError(workerErrs); err != nil {
				stopWorkers()
				return nil, total, err
			}
			if progress != nil {
				progress(total)
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			stopWorkers()
			return nil, total, readErr
		}
	}

	stopWorkers()
	if err := ctx.Err(); err != nil {
		return nil, total, err
	}
	if err := firstError(workerErrs); err != nil {
		return nil, total, err
	}

	out := make([]Digest, len(selected))
	for i, spec := range selected {
		if len(sums[i]) != spec.Size {
			return nil, total, fmt.Errorf("%s produced %d bytes, expected %d", spec.ID, len(sums[i]), spec.Size)
		}
		out[i] = Digest{Spec: spec, Sum: sums[i]}
	}
	return out, total, nil
}

func firstError(errs []error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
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
