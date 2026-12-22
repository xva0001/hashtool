package hashes

import (
	"context"
	"runtime"
	"sync"
)

// FileHashResult is the result for one file in a HashFiles batch.
type FileHashResult struct {
	Index     int
	Path      string
	Digests   []Digest
	BytesRead int64
	Err       error
}

// HashFiles hashes files concurrently. A non-positive workers value selects
// GOMAXPROCS workers, capped at len(files). Results are returned in the same
// order as files. progress, when non-nil, may be called concurrently from
// multiple file workers; bytesRead is the cumulative byte count for that file.
//
// Each file is still read only once, with its selected hash algorithms
// computed concurrently inside HashFile.
func HashFiles(
	ctx context.Context,
	files []string,
	selected []Spec,
	workers int,
	progress func(index int, bytesRead int64),
) []FileHashResult {
	results := make([]FileHashResult, len(files))
	for i, file := range files {
		results[i] = FileHashResult{Index: i, Path: file}
	}
	if len(files) == 0 {
		return results
	}

	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
	}
	if workers > len(files) {
		workers = len(files)
	}
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan int)
	var workerWG sync.WaitGroup
	for w := 0; w < workers; w++ {
		workerWG.Add(1)
		go func() {
			defer workerWG.Done()
			for index := range jobs {
				if err := ctx.Err(); err != nil {
					results[index].Err = err
					continue
				}

				fileIndex := index
				var onProgress func(int64)
				if progress != nil {
					onProgress = func(bytesRead int64) {
						progress(fileIndex, bytesRead)
					}
				}
				digests, bytesRead, err := HashFile(ctx, files[fileIndex], selected, onProgress)
				results[fileIndex].Digests = digests
				results[fileIndex].BytesRead = bytesRead
				results[fileIndex].Err = err
			}
		}()
	}

	var producerWG sync.WaitGroup
	producerWG.Add(1)
	go func() {
		defer producerWG.Done()
		defer close(jobs)
		for i := range files {
			select {
			case jobs <- i:
			case <-ctx.Done():
				err := ctx.Err()
				for j := i; j < len(files); j++ {
					results[j].Err = err
				}
				return
			}
		}
	}()

	producerWG.Wait()
	workerWG.Wait()
	return results
}
