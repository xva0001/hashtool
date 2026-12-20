package main

import (
	"fmt"

	"github.com/go-gui-org/go-gui/gui"

	"hashtool/internal/hashes"
)

func mainView(w *gui.Window) gui.View {
	app := gui.State[appState](w)
	theme := gui.CurrentTheme()

	left := gui.Column(gui.ContainerCfg{
		Sizing:     gui.FixedFill,
		Width:      leftPanelWidth,
		Spacing:    gui.SpacingSmall,
		Padding:    gui.NoPadding,
		SizeBorder: gui.NoBorder,
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      "HashTool",
				TextStyle: theme.TextStyleDisplay,
			}),
			gui.Text(gui.TextCfg{
				Text:      "Every supported hash is selected by default.",
				TextStyle: theme.TextStyleSecondary,
				Mode:      gui.TextModeWrap,
			}),
			gui.SegmentedControl(gui.SegmentedControlCfg{
				ID:    "source-mode",
				Value: app.Mode,
				Options: []gui.SegmentOption{
					gui.NewSegmentOption("Files & Folders", modeFiles),
					gui.NewSegmentOption("Text", modeText),
				},
				Sizing:   gui.FillFit,
				Disabled: app.Busy,
				OnSelect: func(value string, ctx gui.EventCtx) {
					ctx.Consume()
					state := gui.State[appState](ctx.Window)
					if state.Busy {
						return
					}
					state.Mode = value
				},
			}),
			optionsScroll(w, app, theme),
			footer(w, app, theme),
		},
	})

	return gui.Row(gui.ContainerCfg{
		Sizing:     gui.FillFill,
		Spacing:    gui.SpacingMedium,
		Padding:    gui.PaddingMedium,
		SizeBorder: gui.NoBorder,
		OnFileDrop: handleFileDrop,
		Content: []gui.View{
			left,
			resultsPanel(w, app, theme),
		},
	})
}

func optionsScroll(w *gui.Window, app *appState, theme gui.Theme) gui.View {
	return gui.Column(gui.ContainerCfg{
		ID:         "options-scroll",
		Sizing:     gui.FillFill,
		Scrollable: true,
		ScrollbarCfgY: &gui.ScrollbarCfg{
			Overflow: gui.ScrollbarAuto,
		},
		Spacing:    gui.SpacingMedium,
		Padding:    gui.PaddingSmall,
		SizeBorder: gui.NoBorder,
		Content: []gui.View{
			sourcePanel(w, app, theme),
			hashesPanel(w, app, theme),
		},
	})
}

func sourcePanel(w *gui.Window, app *appState, theme gui.Theme) gui.View {
	content := []gui.View{}
	if app.Mode == modeText {
		content = append(content,
			gui.Text(gui.TextCfg{
				Text:      "The exact UTF-8 bytes are hashed. No newline is appended.",
				TextStyle: theme.TextStyleSecondary,
				Mode:      gui.TextModeWrap,
			}),
			gui.Input(gui.InputCfg{
				ID:          "text-input",
				Mode:        gui.InputMultiline,
				Scrollable:  true,
				Text:        app.Text,
				Placeholder: "Type or paste text to hash",
				Height:      170,
				Sizing:      gui.FillFixed,
				Disabled:    app.Busy,
				OnTextChanged: func(value string, ctx gui.EventCtx) {
					gui.State[appState](ctx.Window).Text = value
				},
			}),
			gui.Text(gui.TextCfg{
				Text:      fmt.Sprintf("%d bytes (UTF-8)", len(app.Text)),
				TextStyle: theme.TextStyleCaption,
			}),
		)
	} else {
		content = append(content,
			gui.Text(gui.TextCfg{
				Text:      "Drop files or folders anywhere on this window, or add them here.",
				TextStyle: theme.TextStyleSecondary,
				Mode:      gui.TextModeWrap,
			}),
			gui.Row(gui.ContainerCfg{
				Sizing:     gui.FillFit,
				Padding:    gui.NoPadding,
				Spacing:    gui.SpacingSmall,
				SizeBorder: gui.NoBorder,
				Content: []gui.View{
					gui.Button(gui.ButtonCfg{
						ID:       "add-files",
						Label:    "Add Files...",
						Disabled: app.Busy,
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							openFilesDialog(ctx.Window)
						},
					}),
					gui.Button(gui.ButtonCfg{
						ID:       "add-folder",
						Label:    "Add Folder...",
						Disabled: app.Busy,
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							openFolderDialog(ctx.Window)
						},
					}),
					gui.Button(gui.ButtonCfg{
						ID:       "clear-inputs",
						Label:    "Clear",
						Disabled: app.Busy || len(app.Inputs) == 0,
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							clearInputs(ctx.Window)
						},
					}),
				},
			}),
			gui.Input(gui.InputCfg{
				ID:          "input-list",
				Mode:        gui.InputMultiline,
				ReadOnly:    true,
				Scrollable:  true,
				Text:        inputDisplayText(app.Inputs),
				Placeholder: "No files or folders selected",
				Height:      78,
				Sizing:      gui.FillFixed,
			}),
			gui.Checkbox(gui.ToggleCfg{
				ID:       "recursive-folders",
				Label:    "Recursive folders",
				Selected: app.Recursive,
				Disabled: app.Busy,
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					state := gui.State[appState](ctx.Window)
					if !state.Busy {
						state.Recursive = !state.Recursive
					}
				},
			}),
			gui.Input(gui.InputCfg{
				ID:          "regex-filter",
				Label:       "Regex filter (Go regexp)",
				Text:        app.Regex,
				Placeholder: `Optional, for example \.(iso|img)$`,
				Sizing:      gui.FillFit,
				Disabled:    app.Busy,
				OnTextChanged: func(value string, ctx gui.EventCtx) {
					gui.State[appState](ctx.Window).Regex = value
				},
			}),
			gui.Checkbox(gui.ToggleCfg{
				ID:       "write-sidecars",
				Label:    "Write sidecar files",
				Selected: app.WriteSidecars,
				Disabled: app.Busy,
				OnClick: func(ctx gui.EventCtx) {
					ctx.Consume()
					state := gui.State[appState](ctx.Window)
					if !state.Busy {
						state.WriteSidecars = !state.WriteSidecars
					}
				},
			}),
			gui.Text(gui.TextCfg{
				Text:      "One <filename>.<hash_name> file per selected hash. Existing sidecars are replaced; input files are never overwritten.",
				TextStyle: theme.TextStyleCaption,
				Mode:      gui.TextModeWrap,
			}),
		)
	}

	return gui.Column(gui.ContainerCfg{
		Title:   "Source",
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Padding: gui.PaddingMedium,
		Content: content,
	})
}

func hashesPanel(w *gui.Window, app *appState, theme gui.Theme) gui.View {
	selected := 0
	for _, spec := range hashes.All() {
		if app.SelectedHashes[spec.ID] {
			selected++
		}
	}

	hashList := make([]gui.View, 0, len(hashes.All())+7)
	lastCategory := hashes.Category("")
	for _, spec := range hashes.All() {
		if spec.Category != lastCategory {
			hashList = append(hashList, gui.Text(gui.TextCfg{
				Text:      spec.Category.Title(),
				TextStyle: theme.TextStyleLabel,
			}))
			lastCategory = spec.Category
		}
		id := spec.ID
		hashList = append(hashList, gui.Checkbox(gui.ToggleCfg{
			ID:       "hash-" + id,
			Label:    spec.DisplayName,
			Selected: app.SelectedHashes[id],
			Disabled: app.Busy,
			OnClick: func(ctx gui.EventCtx) {
				ctx.Consume()
				state := gui.State[appState](ctx.Window)
				if state.Busy {
					return
				}
				state.SelectedHashes[id] = !state.SelectedHashes[id]
			},
		}))
	}

	return gui.Column(gui.ContainerCfg{
		Title:   "Hashes",
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Padding: gui.PaddingMedium,
		Content: []gui.View{
			gui.Row(gui.ContainerCfg{
				Sizing:     gui.FillFit,
				Padding:    gui.NoPadding,
				Spacing:    gui.SpacingSmall,
				SizeBorder: gui.NoBorder,
				Content: []gui.View{
					gui.Button(gui.ButtonCfg{
						ID:       "hashes-all",
						Label:    "All",
						Disabled: app.Busy,
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							selectAllHashes(ctx.Window)
						},
					}),
					gui.Button(gui.ButtonCfg{
						ID:       "hashes-none",
						Label:    "None",
						Disabled: app.Busy,
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							selectNoHashes(ctx.Window)
						},
					}),
					gui.Text(gui.TextCfg{
						Text:      fmt.Sprintf("%d of %d selected", selected, len(hashes.All())),
						TextStyle: theme.TextStyleCaption,
					}),
				},
			}),
			gui.Column(gui.ContainerCfg{
				ID:         "hash-scroll",
				Scrollable: true,
				ScrollbarCfgY: &gui.ScrollbarCfg{
					Overflow: gui.ScrollbarAuto,
				},
				Sizing:     gui.FillFixed,
				Height:     220,
				Spacing:    gui.SpacingSmall,
				Padding:    gui.PaddingSmall,
				SizeBorder: gui.NoBorder,
				Content:    hashList,
			}),
			gui.Text(gui.TextCfg{
				Text:      "Legacy and non-cryptographic hashes are included by default. Deselect any you do not need.",
				TextStyle: theme.TextStyleCaption,
				Mode:      gui.TextModeWrap,
			}),
		},
	})
}

func footer(w *gui.Window, app *appState, theme gui.Theme) gui.View {
	return gui.Column(gui.ContainerCfg{
		Sizing:     gui.FillFit,
		Spacing:    gui.SpacingSmall,
		Padding:    gui.PaddingSmall,
		SizeBorder: gui.NoBorder,
		Content: []gui.View{
			gui.Text(gui.TextCfg{
				Text:      app.Status,
				TextStyle: theme.TextStyleBody,
				Mode:      gui.TextModeWrap,
			}),
			gui.ProgressBar(gui.ProgressBarCfg{
				ID:       "progress",
				Percent:  app.Progress,
				TextShow: true,
				Sizing:   gui.FillFit,
			}),
			gui.Row(gui.ContainerCfg{
				Sizing:     gui.FillFit,
				Spacing:    gui.SpacingSmall,
				Padding:    gui.NoPadding,
				SizeBorder: gui.NoBorder,
				Content: []gui.View{
					gui.Button(gui.ButtonCfg{
						ID:       "start",
						Label:    "Start Hashing",
						Variant:  gui.ButtonPrimary,
						Disabled: app.Busy,
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							startRun(ctx.Window)
						},
					}),
					gui.Button(gui.ButtonCfg{
						ID:       "cancel",
						Label:    "Cancel",
						Disabled: !app.Busy,
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							cancelRun(ctx.Window)
						},
					}),
				},
			}),
		},
	})
}

func resultsPanel(w *gui.Window, app *appState, theme gui.Theme) gui.View {
	return gui.Column(gui.ContainerCfg{
		Title:   "Results",
		Sizing:  gui.FillFill,
		Spacing: gui.SpacingSmall,
		Padding: gui.PaddingMedium,
		Content: []gui.View{
			gui.Row(gui.ContainerCfg{
				Sizing:     gui.FillFit,
				Spacing:    gui.SpacingSmall,
				Padding:    gui.NoPadding,
				SizeBorder: gui.NoBorder,
				VAlign:     gui.VAlignMiddle,
				Content: []gui.View{
					gui.Button(gui.ButtonCfg{
						ID:       "copy-results",
						Label:    "Copy Results",
						Disabled: app.Busy || app.Results == "",
						OnClick: func(ctx gui.EventCtx) {
							ctx.Consume()
							copyResults(ctx.Window)
						},
					}),
					gui.Text(gui.TextCfg{
						Text:      "Hashes use their canonical names.",
						TextStyle: theme.TextStyleCaption,
					}),
				},
			}),
			gui.Input(gui.InputCfg{
				ID:          "results",
				Mode:        gui.InputMultiline,
				ReadOnly:    true,
				Scrollable:  true,
				Sizing:      gui.FillFill,
				Text:        app.Results,
				Placeholder: "Results appear here after hashing.",
			}),
		},
	})
}
