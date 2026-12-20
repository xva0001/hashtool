package main

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/go-gui-org/go-gui/gui"

	"hashtool/internal/fileset"
	"hashtool/internal/hashes"
	"hashtool/internal/sidecar"
)

func startRun(w *gui.Window) {
	app := gui.State[appState](w)
	if app.Busy {
		return
	}

	specs := app.selectedHashes()
	if len(specs) == 0 {
		app.Status = "Select at least one hash."
		return
	}

	mode := app.Mode
	var re *regexp.Regexp
	if mode == modeFiles {
		if len(app.Inputs) == 0 {
			app.Status = "Add at least one file or folder."
			return
		}
		if app.Regex != "" {
			compiled, err := regexp.Compile(app.Regex)
			if err != nil {
				app.Status = "Invalid regex: " + err.Error()
				return
			}
			re = compiled
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	app.Busy = true
	app.Cancel = cancel
	app.Progress = 0
	app.Results = ""
	app.Status = "Hashing..."

	inputs := append([]string(nil), app.Inputs...)
	recursive := app.Recursive
	writeSidecars := app.WriteSidecars
	text := app.Text

	go func() {
		runJob(w, ctx, mode, inputs, re, recursive, writeSidecars, specs, text)
		cancel()
	}()
}

func cancelRun(w *gui.Window) {
	app := gui.State[appState](w)
	if !app.Busy || app.Cancel == nil {
		return
	}
	app.Cancel()
	app.Status = "Cancelling..."
}

func runJob(
	w *gui.Window,
	ctx context.Context,
	mode string,
	inputs []string,
	re *regexp.Regexp,
	recursive bool,
	writeSidecars bool,
	specs []hashes.Spec,
	text string,
) {
	if mode == modeText {
		runTextJob(w, ctx, specs, text)
		return
	}
	runFileJob(w, ctx, inputs, re, recursive, writeSidecars, specs)
}

func runTextJob(w *gui.Window, ctx context.Context, specs []hashes.Spec, text string) {
	var out strings.Builder
	var errs []string

	digests, _, err := hashes.HashBytes(ctx, []byte(text), specs, nil)
	status := "Done."
	progress := float32(1)
	if err != nil {
		if ctx.Err() != nil {
			status = "Cancelled."
			progress = 0
		} else {
			status = "Hashing failed."
			errs = append(errs, err.Error())
		}
	} else {
		appendDigestBlock(&out, fmt.Sprintf("string (%d bytes, UTF-8)", len(text)), digests)
	}
	finishRun(w, finalResults(out.String(), errs), status, progress)
}

func runFileJob(
	w *gui.Window,
	ctx context.Context,
	inputs []string,
	re *regexp.Regexp,
	recursive bool,
	writeSidecars bool,
	specs []hashes.Spec,
) {
	var out strings.Builder
	var errs []string

	files, scanErrors := fileset.Collect(inputs, fileset.Options{
		Recursive: recursive,
		Regex:     re,
	})
	for _, err := range scanErrors {
		if err != nil {
			errs = append(errs, err.Error())
		}
	}

	if ctx.Err() != nil {
		finishRun(w, finalResults(out.String(), errs), "Cancelled.", 0)
		return
	}
	if len(files) == 0 {
		status := "No matching files."
		if len(errs) > 0 {
			status = fmt.Sprintf("No matching files (%d error(s)).", len(errs))
		}
		finishRun(w, finalResults(out.String(), errs), status, 0)
		return
	}

	protected, err := sidecar.ProtectedKeys(files)
	if err != nil {
		errs = append(errs, err.Error())
		writeSidecars = false
	}

	var totalBytes int64
	for _, file := range files {
		if info, err := os.Stat(file); err == nil {
			totalBytes += info.Size()
		}
	}
	totalFiles := len(files)
	completedFiles := 0
	var completedBytes int64
	lastQueued := time.Now()
	cancelled := false

	progressValue := func() float32 {
		if totalBytes > 0 {
			pct := float32(completedBytes) / float32(totalBytes)
			if pct > 1 {
				pct = 1
			}
			return pct
		}
		if totalFiles > 0 {
			return float32(completedFiles) / float32(totalFiles)
		}
		return 0
	}

	queueProgress := func(force bool) {
		if !force && time.Since(lastQueued) < 100*time.Millisecond {
			return
		}
		lastQueued = time.Now()
		pct := progressValue()
		status := fmt.Sprintf("Hashing %d of %d files...", completedFiles+1, totalFiles)
		if completedFiles >= totalFiles {
			status = fmt.Sprintf("Finished %d of %d files.", completedFiles, totalFiles)
		}
		w.QueueCommand(func(w *gui.Window) {
			app := gui.State[appState](w)
			if !app.Busy {
				return
			}
			app.Progress = pct
			app.Status = status
		})
	}

	for _, file := range files {
		if ctx.Err() != nil {
			cancelled = true
			break
		}

		progress := func(n int64) {
			if totalBytes <= 0 {
				return
			}
			pct := float32(completedBytes+n) / float32(totalBytes)
			if pct > 1 {
				pct = 1
			}
			if time.Since(lastQueued) < 100*time.Millisecond && pct < 1 {
				return
			}
			lastQueued = time.Now()
			currentFile := completedFiles + 1
			w.QueueCommand(func(w *gui.Window) {
				app := gui.State[appState](w)
				if !app.Busy {
					return
				}
				app.Progress = pct
				app.Status = fmt.Sprintf("Hashing %d of %d files...", currentFile, totalFiles)
			})
		}

		queueProgress(false)
		digests, n, err := hashes.HashFile(ctx, file, specs, progress)
		completedBytes += n

		if err != nil {
			if ctx.Err() != nil {
				cancelled = true
				break
			}
			completedFiles++
			errs = append(errs, fmt.Sprintf("%s: %v", file, err))
			queueProgress(false)
			continue
		}

		completedFiles++
		appendDigestBlock(&out, file, digests)

		if writeSidecars {
			for _, digest := range digests {
				if err := sidecar.Write(file, digest.Spec.ID, digest.Sum, protected); err != nil {
					errs = append(errs, err.Error())
				}
			}
		}
		queueProgress(false)
	}

	if ctx.Err() != nil {
		cancelled = true
	}

	status := fmt.Sprintf("Done. Hashed %d file(s).", completedFiles)
	progress := float32(1)
	if cancelled {
		status = "Cancelled."
		progress = progressValue()
	} else if len(errs) > 0 {
		status = fmt.Sprintf("Completed with %d error(s).", len(errs))
	}
	finishRun(w, finalResults(out.String(), errs), status, progress)
}

func appendDigestBlock(out *strings.Builder, label string, digests []hashes.Digest) {
	out.WriteString(label)
	out.WriteByte('\n')
	for _, digest := range digests {
		fmt.Fprintf(out, "  %-14s %s\n", digest.Spec.ID, digest.Hex())
	}
	out.WriteByte('\n')
}

func finalResults(results string, errs []string) string {
	if len(errs) == 0 {
		return results
	}
	var out strings.Builder
	out.WriteString(results)
	if results != "" && !strings.HasSuffix(results, "\n\n") {
		out.WriteByte('\n')
	}
	out.WriteString("Errors:\n")
	for _, err := range errs {
		out.WriteString("  ")
		out.WriteString(err)
		out.WriteByte('\n')
	}
	return out.String()
}

func finishRun(w *gui.Window, results, status string, progress float32) {
	w.QueueCommand(func(w *gui.Window) {
		app := gui.State[appState](w)
		app.Busy = false
		app.Cancel = nil
		app.Results = results
		app.Status = status
		app.Progress = progress
	})
}
