package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"
)

const (
	windowTitle     = "HashTool"
	windowWidth     = 1180
	windowHeight    = 820
	windowMinWidth  = 940
	windowMinHeight = 680
	leftPanelWidth  = 470
)

const (
	modeFiles = "files"
	modeText  = "text"
)

type startupOpts struct {
	inputs       []string
	autoStart    bool
	recursive    bool
	errorMessage string
}

func main() {
	opts := parseStartup(os.Args[1:])
	state := newAppState(opts)

	gui.SetTheme(gui.ThemeDark)
	w := gui.NewWindow(gui.WindowCfg{
		State:     state,
		Title:     windowTitle,
		Width:     windowWidth,
		Height:    windowHeight,
		MinWidth:  windowMinWidth,
		MinHeight: windowMinHeight,
		OnInit: func(w *gui.Window) {
			w.SetView(mainView)
			if opts.autoStart && len(gui.State[appState](w).Inputs) > 0 {
				startRun(w)
			}
		},
	})
	backend.Run(w)
}

func parseStartup(args []string) startupOpts {
	opts := startupOpts{}
	var errs []string
	endOptions := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if endOptions {
			opts.inputs = append(opts.inputs, arg)
			continue
		}
		switch {
		case arg == "--":
			endOptions = true
		case arg == "--autostart":
			opts.autoStart = true
		case arg == "--recursive":
			opts.recursive = true
		case arg == "--paths-file":
			if i+1 >= len(args) {
				errs = append(errs, "--paths-file requires a value")
				continue
			}
			i++
			paths, err := readPathsFile(args[i])
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			opts.inputs = append(opts.inputs, paths...)
		case strings.HasPrefix(arg, "--paths-file="):
			paths, err := readPathsFile(strings.TrimPrefix(arg, "--paths-file="))
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			opts.inputs = append(opts.inputs, paths...)
		case strings.HasPrefix(arg, "-") && arg != "-":
			errs = append(errs, fmt.Sprintf("unknown option %s", arg))
		default:
			opts.inputs = append(opts.inputs, arg)
		}
	}

	opts.inputs = dedupeStrings(opts.inputs)
	for _, path := range opts.inputs {
		if info, err := os.Stat(path); err == nil && info.IsDir() {
			opts.recursive = true
			break
		}
	}
	if len(errs) > 0 {
		opts.errorMessage = strings.Join(errs, "; ")
	}
	return opts
}

func readPathsFile(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read paths file %s: %w", path, err)
	}
	_ = os.Remove(path)
	return splitPathList(data), nil
}

func splitPathList(data []byte) []string {
	var parts [][]byte
	if bytes.IndexByte(data, 0) >= 0 {
		parts = bytes.Split(data, []byte{0})
	} else {
		for _, line := range bytes.Split(data, []byte{'\n'}) {
			line = bytes.TrimSuffix(line, []byte{'\r'})
			parts = append(parts, line)
		}
	}
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if len(part) != 0 {
			out = append(out, string(part))
		}
	}
	return out
}

func dedupeStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
