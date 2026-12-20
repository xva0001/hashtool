package main

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend/soft"
)

func TestRenderMainView(t *testing.T) {
	state := newAppState(startupOpts{inputs: []string{
		`C:\Users\xva\Downloads\ubuntu-24.04.iso`,
		`D:\images\archive`,
	}})
	state.Results = "C:\\Users\\xva\\Downloads\\ubuntu-24.04.iso\n" +
		"  sha256         e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855\n" +
		"  blake3         af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262\n\n"
	state.Status = "Done. Hashed 2 file(s)."
	state.Progress = 1

	w := gui.NewWindow(gui.WindowCfg{
		State:  state,
		Title:  windowTitle,
		Width:  windowWidth,
		Height: windowHeight,
		OnInit: func(w *gui.Window) {
			w.SetView(mainView)
		},
	})

	img, err := soft.RenderToImage(w, 1)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if img.Bounds().Dx() != windowWidth || img.Bounds().Dy() != windowHeight {
		t.Fatalf("rendered size = %v", img.Bounds())
	}

	if path := os.Getenv("HASHTOOL_PREVIEW"); path != "" {
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img); err != nil {
			f.Close()
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRunFileJobIntegration(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "data.bin")
	if err := os.WriteFile(file, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}

	state := newAppState(startupOpts{inputs: []string{file}})
	state.WriteSidecars = true
	for id := range state.SelectedHashes {
		state.SelectedHashes[id] = id == "sha256" || id == "blake3"
	}
	state.Busy = true

	w := gui.NewTestWindow(t, gui.WindowCfg{
		State:  state,
		Width:  windowWidth,
		Height: windowHeight,
		OnInit: func(w *gui.Window) {
			w.SetView(mainView)
		},
	})
	w.TestStep(0)

	specs := state.selectedHashes()
	done := make(chan struct{})
	go func() {
		runJob(w, context.Background(), modeFiles, []string{file}, nil, false, true, specs, "")
		close(done)
	}()
	<-done
	w.TestStep(0)

	app := gui.State[appState](w)
	if app.Busy {
		t.Fatal("job did not clear Busy")
	}
	if !strings.Contains(app.Results, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad") {
		t.Fatalf("SHA-256 result missing:\n%s", app.Results)
	}
	if !strings.Contains(app.Results, "6437b3ac38465133ffb63b75273a8db548c558465d79db03fd359c6cd5bd9d85") {
		t.Fatalf("BLAKE3 result missing:\n%s", app.Results)
	}
	shaTarget := file + ".sha256"
	if got, err := os.ReadFile(shaTarget); err != nil {
		t.Fatalf("SHA-256 sidecar: %v", err)
	} else if string(got) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad  data.bin\n" {
		t.Fatalf("SHA-256 sidecar = %q", got)
	}
	if _, err := os.Stat(file + ".blake3"); err != nil {
		t.Fatalf("BLAKE3 sidecar: %v", err)
	}
	if _, err := os.Stat(file + ".sha512"); err == nil {
		t.Fatal("unselected hash produced a sidecar")
	}
}
