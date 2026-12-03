// Package ui renders the desktop window. Zero-arg launch is the UI
// mode; flags keep today's CLI behavior (see main.go).
package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"
	"mio9/vrc-photo-sync/internal/app"
	"mio9/vrc-photo-sync/internal/config"
)

const maxLogLines = 60

// App is the typed window state. Fields are guarded by mu; the view
// reads a snapshot each frame.
type App struct {
	mu           sync.Mutex
	window       *gui.Window
	bootSource   string
	source       string
	instanceURL  string
	apiKey       string
	concurrency  string
	dryRun       bool
	status       string
	log          []string
	syncRunning  bool
	googlePhotos *config.GooglePhotosConfig
}

type snapshot struct {
	source, instanceURL, apiKey string
	concurrencyText             string
	dryRun                      bool
	status                      string
	log                         []string
	syncRunning                 bool
}

// concurrency parses the field for use; empty means "unset" (load 4).
func (s snapshot) concurrency() (int, error) {
	t := strings.TrimSpace(s.concurrencyText)
	if t == "" {
		return 4, nil
	}
	n, err := strconv.Atoi(t)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("concurrency must be a number >= 1")
	}
	return n, nil
}

func (a *App) snapshot() snapshot {
	a.mu.Lock()
	defer a.mu.Unlock()
	log := make([]string, 0, len(a.log))
	log = append(log, a.log...)
	return snapshot{
		source: a.source, instanceURL: a.instanceURL, apiKey: a.apiKey,
		concurrencyText: a.concurrency, dryRun: a.dryRun,
		status: a.status, log: log, syncRunning: a.syncRunning,
	}
}

// cfg builds the current runtime config from field state. It never
// fails: an unparseable concurrency falls back to 4.
func (a *App) cfg() config.Config {
	s := a.snapshot()
	n, _ := s.concurrency()
	if n < 1 {
		n = 4
	}
	return config.Config{
		Source:       s.source,
		InstanceURL:  config.NormalizeAPIURL(s.instanceURL),
		APIKey:       s.apiKey,
		Concurrency:  n,
		DryRun:       s.dryRun,
		GooglePhotos: a.googlePhotos,
	}
}

// push records a status line from any goroutine and refreshes the view.
func (a *App) push(msg string) {
	if msg == "" {
		return
	}
	a.mu.Lock()
	a.status = msg
	a.log = append(a.log, msg)
	if len(a.log) > maxLogLines {
		a.log = a.log[len(a.log)-maxLogLines:]
	}
	window := a.window
	a.mu.Unlock()
	if window != nil {
		window.InvalidateLayout()
	}
}

func (a *App) setSource(v string)      { a.mu.Lock(); a.source = v; a.mu.Unlock() }
func (a *App) setInstanceURL(v string) { a.mu.Lock(); a.instanceURL = v; a.mu.Unlock() }
func (a *App) setAPIKey(v string)      { a.mu.Lock(); a.apiKey = v; a.mu.Unlock() }
func (a *App) setConcurrency(v string) { a.mu.Lock(); a.concurrency = v; a.mu.Unlock() }
func (a *App) setDryRun(v bool)        { a.mu.Lock(); a.dryRun = v; a.mu.Unlock() }
func (a *App) toggleDryRun()           { a.setDryRun(!a.snapshot().dryRun) }

func (a *App) runWatch(ctx context.Context) error {
	return app.WatchEventLoop(ctx, func() config.Config { return a.cfg() }, a.push)
}

func (a *App) saveSettings() {
	s := a.snapshot()
	n, err := s.concurrency()
	if err != nil {
		a.push("Save failed: " + err.Error())
		return
	}
	path, err := config.ConfigPath()
	if err != nil {
		a.push("Save failed: " + err.Error())
		return
	}
	if err := config.SetEdit(path, s.source, s.instanceURL, s.apiKey, n, s.dryRun); err != nil {
		a.push("Save failed: " + err.Error())
		return
	}
	note := "Saved to " + path
	if s.source != a.bootSource {
		note += " — source changes apply on restart"
	}
	a.push(note)
}

func (a *App) askFullSync(ctx gui.EventCtx) {
	ctx.Window.Dialog(gui.DialogCfg{
		DialogType: gui.DialogConfirm,
		Title:      "Full sync?",
		Body:       "Upload every image not already in Immich? This scans the whole source folder and uploads missing images.",
		OnOkYes:    func(_ *gui.Window) { a.startFullSync() },
		OnCancelNo: func(_ *gui.Window) {},
	})
}

func (a *App) startFullSync() {
	a.mu.Lock()
	if a.syncRunning {
		a.mu.Unlock()
		return
	}
	a.syncRunning = true
	a.mu.Unlock()
	a.push("Full sync started — scanning the source folder…")
	go func() {
		err := app.SyncRun(a.cfg(), a.push)
		a.mu.Lock()
		a.syncRunning = false
		a.mu.Unlock()
		if err != nil {
			a.push("Full sync failed: " + err.Error())
			return
		}
		a.push("Full sync complete")
	}()
}

func (a *App) quit(ctx gui.EventCtx) {
	ctx.Window.Close()
}

// Run takes the already-resolved config. startupErr, when non-nil, is
// surfaced in the window instead of aborting the launch.
func Run(cfg config.Config, startupErr error) error {
	app := &App{
		googlePhotos: cfg.GooglePhotos,
		bootSource:   cfg.Source,
		source:       cfg.Source,
		instanceURL:  cfg.InstanceURL,
		apiKey:       cfg.APIKey,
		concurrency:  strconv.Itoa(cfg.Concurrency),
		dryRun:       cfg.DryRun,
		status:       "Watching for new images…",
	}
	w := gui.SimpleWindow("VRC Photo Sync", 800, 680, app, func(w *gui.Window) {
		app.window = w
		w.SetView(app.view)
	})
	if startupErr != nil {
		app.push("Configuration incomplete: " + startupErr.Error() + " — edit the fields below and save")
	}
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		err := app.runWatch(ctx)
		if err != nil && ctx.Err() == nil {
			app.push("Watcher stopped: " + err.Error())
		}
	}()
	backend.Run(w)
	cancel()
	return nil
}

// view is rebuilt every frame from the snapshot.
func (a *App) view(w *gui.Window) gui.View {
	s := a.snapshot()
	return gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFill,
		Padding: gui.NewPadding(16, 20, 16, 20),
		Spacing: gui.SpacingSmall,
		Content: []gui.View{
			gui.Label("VRC Photo Sync", gui.CurrentTheme().TextStyleDisplay),
			gui.Text(gui.TextCfg{Text: s.status, Sizing: gui.FillFit, Mode: gui.TextModeWrap}),
			logView(s),
			configSection(s, a),
			buttonRow(s, a),
		},
	})
}

func logView(s snapshot) gui.View {
	return gui.ListBox(gui.ListBoxCfg{
		ID:     "log",
		Items:  s.log,
		Height: 150,
		Sizing: gui.FillFixed,
	})
}

func configSection(s snapshot, a *App) gui.View {
	return gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Content: []gui.View{
			fieldRow("Source:", gui.Input(gui.InputCfg{
				ID:          "source",
				Text:        s.source,
				Placeholder: `C:\Users\You\Pictures\VRChat`,
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, _ gui.EventCtx) {
					a.setSource(v)
				},
			})),
			fieldRow("Instance URL:", gui.Input(gui.InputCfg{
				ID:          "instance-url",
				Text:        s.instanceURL,
				Placeholder: "http://192.168.1.10:2283",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, _ gui.EventCtx) {
					a.setInstanceURL(v)
				},
			})),
			fieldRow("API key:", gui.Input(gui.InputCfg{
				ID:          "api-key",
				Text:        s.apiKey,
				IsPassword:  true,
				Placeholder: "API key",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, _ gui.EventCtx) {
					a.setAPIKey(v)
				},
			})),
			fieldRow("Concurrency:", gui.Input(gui.InputCfg{
				ID:          "concurrency",
				Text:        s.concurrencyText,
				Placeholder: "4",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, _ gui.EventCtx) {
					a.setConcurrency(v)
				},
			})),
			gui.LabeledToggle("dry-run", "Dry run — preview only, do not upload", s.dryRun, func(_ gui.EventCtx) {
				a.toggleDryRun()
			}),
		},
	})
}

// fieldRow is one labeled row: fixed-width label, fill-width field.
func fieldRow(label string, field gui.View) gui.View {
	return gui.Row(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Content: []gui.View{
			gui.Text(gui.TextCfg{Text: label, MinWidth: 110, Sizing: gui.FixedFixed}),
			field,
		},
	})
}

func buttonRow(s snapshot, a *App) gui.View {
	save := gui.Button(gui.ButtonCfg{
		ID:      "save",
		Label:   "Save settings",
		Variant: gui.ButtonPrimary,
		OnClick: func(_ gui.EventCtx) { a.saveSettings() },
	})
	var syncBtn gui.View
	if s.syncRunning {
		syncBtn = gui.Button(gui.ButtonCfg{ID: "sync", Label: "Syncing…", Disabled: true})
	} else {
		syncBtn = gui.Button(gui.ButtonCfg{
			ID:      "sync",
			Label:   "Full sync",
			OnClick: func(ctx gui.EventCtx) { a.askFullSync(ctx) },
		})
	}
	quit := gui.Button(gui.ButtonCfg{
		ID:      "quit",
		Label:   "Quit",
		OnClick: func(ctx gui.EventCtx) { a.quit(ctx) },
	})
	return gui.Row(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		HAlign:  gui.HAlignRight,
		Spacing: gui.SpacingSmall,
		Content: []gui.View{save, syncBtn, quit},
	})
}
