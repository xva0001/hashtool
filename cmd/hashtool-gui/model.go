package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/go-gui-org/go-gui/gui"

	"hashtool/internal/hashes"
)

type appState struct {
	Mode           string
	Inputs         []string
	Recursive      bool
	Regex          string
	WriteSidecars  bool
	SelectedHashes map[string]bool
	Text           string

	Busy     bool
	Cancel   context.CancelFunc
	Status   string
	Progress float32
	Results  string
}

func newAppState(opts startupOpts) *appState {
	state := &appState{
		Mode:           modeFiles,
		Inputs:         opts.inputs,
		Recursive:      opts.recursive,
		SelectedHashes: make(map[string]bool),
		Status:         "Add files or folders, then click Start Hashing.",
	}
	for _, spec := range hashes.All() {
		state.SelectedHashes[spec.ID] = true
	}
	if opts.errorMessage != "" {
		state.Status = opts.errorMessage
	} else if len(state.Inputs) > 0 {
		state.Status = fmt.Sprintf("%d path(s) selected. Click Start Hashing.", len(state.Inputs))
	}
	return state
}

func (a *appState) selectedHashes() []hashes.Spec {
	selected := make([]hashes.Spec, 0, len(a.SelectedHashes))
	for _, spec := range hashes.All() {
		if a.SelectedHashes[spec.ID] {
			selected = append(selected, spec)
		}
	}
	return selected
}

func inputDisplayText(inputs []string) string {
	const maxListed = 200
	if len(inputs) <= maxListed {
		return strings.Join(inputs, "\n")
	}
	return strings.Join(inputs[:maxListed], "\n") + fmt.Sprintf("\n... and %d more", len(inputs)-maxListed)
}

func appendInputs(w *gui.Window, paths []string) {
	app := gui.State[appState](w)
	if app.Busy || len(paths) == 0 {
		return
	}

	existing := make(map[string]bool, len(app.Inputs))
	for _, input := range app.Inputs {
		existing[input] = true
	}
	for _, path := range paths {
		if path == "" || existing[path] {
			continue
		}
		existing[path] = true
		app.Inputs = append(app.Inputs, path)
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			app.Recursive = true
		}
	}
	if len(app.Inputs) > 0 {
		app.Mode = modeFiles
		app.Status = fmt.Sprintf("%d path(s) selected. Click Start Hashing.", len(app.Inputs))
	}
}

func handleFileDrop(ctx gui.EventCtx) {
	ctx.Consume()
	if ctx.Event == nil || ctx.Event.FilePath == "" {
		return
	}
	app := gui.State[appState](ctx.Window)
	if app.Busy {
		return
	}
	appendInputs(ctx.Window, []string{ctx.Event.FilePath})
}

func openFilesDialog(w *gui.Window) {
	app := gui.State[appState](w)
	if app.Busy {
		return
	}
	w.NativeOpenDialog(gui.NativeOpenDialogCfg{
		Title:         "Add Files",
		AllowMultiple: true,
		OnDone: func(r gui.NativeDialogResult, w *gui.Window) {
			if r.Status != gui.DialogOK {
				return
			}
			appendInputs(w, r.PathStrings())
		},
	})
}

func openFolderDialog(w *gui.Window) {
	app := gui.State[appState](w)
	if app.Busy {
		return
	}
	w.NativeFolderDialog(gui.NativeFolderDialogCfg{
		Title: "Add Folder",
		OnDone: func(r gui.NativeDialogResult, w *gui.Window) {
			if r.Status != gui.DialogOK {
				return
			}
			appendInputs(w, r.PathStrings())
		},
	})
}

func clearInputs(w *gui.Window) {
	app := gui.State[appState](w)
	if app.Busy {
		return
	}
	app.Inputs = nil
	app.Status = "Inputs cleared."
}

func selectAllHashes(w *gui.Window) {
	app := gui.State[appState](w)
	if app.Busy {
		return
	}
	for _, spec := range hashes.All() {
		app.SelectedHashes[spec.ID] = true
	}
}

func selectNoHashes(w *gui.Window) {
	app := gui.State[appState](w)
	if app.Busy {
		return
	}
	for _, spec := range hashes.All() {
		app.SelectedHashes[spec.ID] = false
	}
}

func copyResults(w *gui.Window) {
	app := gui.State[appState](w)
	if app.Busy || app.Results == "" {
		return
	}
	w.SetClipboard(app.Results)
}
