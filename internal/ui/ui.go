// Package ui renders the desktop window. Zero-arg launch is the UI
// mode; flags keep today's CLI behavior (see main.go).
package ui

import (
	"context"
	"fmt"
	"mio9/vrc-photo-sync/internal/app"
	"mio9/vrc-photo-sync/internal/config"
	"mio9/vrc-photo-sync/internal/googlephotos"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/go-gui-org/go-gui/gui"
	"github.com/go-gui-org/go-gui/gui/backend"
)

const maxLogLines = 60

// App is the typed window state. Fields are guarded by mu; the view
// reads a snapshot each frame.
type App struct {
	mu             sync.Mutex
	version        string
	window         *gui.Window
	bootSource     string
	backend        string
	source         string
	syncScope      string
	syncOptions    []gui.SelectOption
	instanceURL    string
	apiKey         string
	gpClientID     string
	gpClientSecret string
	gpRefreshToken string
	concurrency    string
	dryRun         bool
	loggingIn      bool
	loginCancel    context.CancelFunc
	status         string
	log            []string
	syncRunning    bool
}

type snapshot struct {
	backend         string
	source          string
	syncScope       string
	syncOptions     []gui.SelectOption
	instanceURL     string
	apiKey          string
	gpClientID      string
	gpClientSecret  string
	gpRefreshToken  string
	concurrencyText string
	dryRun          bool
	loggingIn       bool
	status          string
	log             []string
	syncRunning     bool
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
		backend: a.backend, source: a.source, instanceURL: a.instanceURL, apiKey: a.apiKey,
		gpClientID: a.gpClientID, gpClientSecret: a.gpClientSecret, gpRefreshToken: a.gpRefreshToken,
		syncScope: a.syncScope, syncOptions: a.syncOptions,
		concurrencyText: a.concurrency, dryRun: a.dryRun,
		loggingIn: a.loggingIn,
		status:    a.status, log: log, syncRunning: a.syncRunning,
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
	gp := &config.GooglePhotosConfig{
		ClientID:     s.gpClientID,
		ClientSecret: s.gpClientSecret,
		RefreshToken: s.gpRefreshToken,
	}
	var googlePhotos *config.GooglePhotosConfig
	if gp.ClientID != "" || gp.ClientSecret != "" || gp.RefreshToken != "" {
		googlePhotos = gp
	}
	return config.Config{
		Backend:      s.backend,
		Source:       s.source,
		InstanceURL:  config.NormalizeAPIURL(s.instanceURL),
		APIKey:       s.apiKey,
		Concurrency:  n,
		DryRun:       s.dryRun,
		WholeSource:  true, // the watcher covers the whole source; a mass sync picks its scope in the modal
		GooglePhotos: googlePhotos,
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

func (a *App) setBackend(v string)                 { a.mu.Lock(); a.backend = v; a.mu.Unlock() }
func (a *App) setSource(v string)                  { a.mu.Lock(); a.source = v; a.mu.Unlock() }
func (a *App) setSyncScope(v string)               { a.mu.Lock(); a.syncScope = v; a.mu.Unlock() }
func (a *App) setSyncOptions(v []gui.SelectOption) { a.mu.Lock(); a.syncOptions = v; a.mu.Unlock() }
func (a *App) setGPClientID(v string)              { a.mu.Lock(); a.gpClientID = v; a.mu.Unlock() }
func (a *App) setGPClientSecret(v string)          { a.mu.Lock(); a.gpClientSecret = v; a.mu.Unlock() }
func (a *App) setLoggingIn(v bool)                 { a.mu.Lock(); a.loggingIn = v; a.mu.Unlock() }
func (a *App) setInstanceURL(v string)             { a.mu.Lock(); a.instanceURL = v; a.mu.Unlock() }
func (a *App) setAPIKey(v string)                  { a.mu.Lock(); a.apiKey = v; a.mu.Unlock() }
func (a *App) setConcurrency(v string)             { a.mu.Lock(); a.concurrency = v; a.mu.Unlock() }
func (a *App) setDryRun(v bool)                    { a.mu.Lock(); a.dryRun = v; a.mu.Unlock() }
func (a *App) setWindow(w *gui.Window)             { a.mu.Lock(); a.window = w; a.mu.Unlock() }
func (a *App) toggleDryRun()                       { a.setDryRun(!a.snapshot().dryRun) }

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
	gp := &config.GooglePhotosConfig{
		ClientID:     s.gpClientID,
		ClientSecret: s.gpClientSecret,
		RefreshToken: s.gpRefreshToken,
	}
	if gp.ClientID == "" && gp.ClientSecret == "" && gp.RefreshToken == "" {
		gp = nil
	}
	if err := config.SetEdit(path, s.backend, s.source, s.instanceURL, s.apiKey, gp, n, s.dryRun); err != nil {
		a.push("Save failed: " + err.Error())
		return
	}
	note := "Saved to " + path
	if s.source != a.bootSource {
		note += " — source changes apply on restart"
	}
	a.push(note)
}

// startLogin runs Google's desktop-app OAuth flow in the background and stores
// the refresh token it returns (sign-in replaces the old manual token paste).
func (a *App) startLogin() {
	s := a.snapshot()
	if s.loggingIn {
		return
	}
	id, secret := strings.TrimSpace(s.gpClientID), strings.TrimSpace(s.gpClientSecret)
	if id == "" || secret == "" {
		a.push("Login needs a Google Cloud OAuth 'Desktop app' Client ID and Client secret first")
		return
	}
	a.setLoggingIn(true)
	a.push("Opening Google sign-in in your browser…")
	ctx, cancel := context.WithTimeout(context.Background(), googlephotos.LoginTimeout)
	a.mu.Lock()
	a.loginCancel = cancel
	a.mu.Unlock()
	go func() {
		defer func() {
			a.mu.Lock()
			a.loginCancel = nil
			a.mu.Unlock()
			cancel()
			a.setLoggingIn(false)
		}()
		token, err := googlephotos.Login(ctx, id, secret, openBrowser)
		if err != nil {
			a.push("Google sign-in failed: " + err.Error())
			return
		}
		a.mu.Lock()
		a.gpRefreshToken = token
		a.mu.Unlock()
		a.push("Signed in with Google.")
		a.saveSettings()
	}()
}

// cancelLogin aborts a running browser sign-in so the user can retry
// (e.g. after closing the browser tab without completing it).
func (a *App) cancelLogin() {
	a.mu.Lock()
	c := a.loginCancel
	a.mu.Unlock()
	if c != nil {
		c()
	}
}

// openBrowser hands the consent URL to the user's default browser.
func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	}
	return exec.Command("xdg-open", url).Start()
}

// scopeAll is the dropdown value for a whole-source-directory sync — the only
// scan that is not limited to one sub-folder.
const scopeAll = "__all__"

// openSyncModal shows the Full sync dialog: pick the sub-folder to scan, or
// the whole source folder. Options are listed when the dialog opens, so a new
// month appears without restarting.
func (a *App) openSyncModal(ctx gui.EventCtx) {
	src := strings.TrimSpace(a.snapshot().source)
	opts, def := syncScopeOptions(src)
	scope := a.snapshot().syncScope
	if slices.IndexFunc(opts, func(o gui.SelectOption) bool { return o.Value == scope }) < 0 {
		scope = def
	}
	a.setSyncOptions(opts)
	a.setSyncScope(scope)
	ctx.Window.Dialog(gui.DialogCfg{
		DialogType: gui.DialogCustom,
		Title:      "Full sync",
		MinWidth:   gui.SomeF(380),
		CustomView: func(*gui.Window) gui.View { return a.syncModalView(src) },
	})
}

// syncModalView builds the dialog body. It is rebuilt every frame, so it reads
// live state instead of holding a frozen view.
func (a *App) syncModalView(src string) gui.View {
	s := a.snapshot()
	body := []gui.View{
		gui.Text(gui.TextCfg{Text: "Source: " + src, Mode: gui.TextModeWrap}),
		gui.Select(gui.SelectCfg{
			ID:       "sync-scope",
			Label:    "Sub-folder",
			Sizing:   gui.FillFit,
			Options:  s.syncOptions,
			Selected: []string{s.syncScope},
			OnSelect: func(vals []string, _ gui.EventCtx) {
				if len(vals) > 0 {
					a.setSyncScope(vals[0])
				}
			},
		}),
	}
	if s.syncScope == scopeAll {
		body = append(body, gui.Text(gui.TextCfg{
			Mode: gui.TextModeWrap,
			Text: "This scans every sub-folder and uploads every image that is not in the backend yet. With many photos this can take a very long time.",
		}))
	}
	body = append(body, gui.Row(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		HAlign:  gui.HAlignEnd,
		Spacing: gui.SpacingMedium,
		Content: []gui.View{
			gui.Button(gui.ButtonCfg{
				ID:    "sync-cancel",
				Label: "Cancel",
				OnClick: func(ctx gui.EventCtx) {
					ctx.Window.DialogDismiss()
				},
			}),
			gui.Button(gui.ButtonCfg{
				ID:      "sync-go",
				Label:   "Sync",
				Variant: gui.ButtonPrimary,
				OnClick: func(ctx gui.EventCtx) {
					scope := a.snapshot().syncScope
					ctx.Window.DialogDismiss()
					if scope == scopeAll {
						a.askFullSync(ctx)
						return
					}
					a.startSync(scope)
				},
			}),
		},
	}))
	return gui.Column(gui.ContainerCfg{Sizing: gui.FillFit, Spacing: gui.SpacingMedium, Content: body})
}

// syncScopeOptions lists the source's sub-folders for the dropdown and the
// value to preselect: this month when it exists, else the newest folder,
// else the whole source (the only choice left).
func syncScopeOptions(source string) (opts []gui.SelectOption, def string) {
	months, err := subfolders(source)
	if err != nil {
		months = nil
	}
	opts = make([]gui.SelectOption, 0, len(months)+1)
	for _, m := range months {
		opts = append(opts, gui.NewSelectOption(m, m))
	}
	// Whole source sits last so it is never the preselected option.
	opts = append(opts, gui.NewSelectOption("Entire source folder (all sub-folders)", scopeAll))
	def = scopeAll
	switch month := config.MonthDir(); {
	case slices.Contains(months, month):
		def = month
	case len(months) > 0:
		def = months[0]
	}
	return opts, def
}

// subfolders returns the source's sub-folders, newest name first (month names
// sort chronologically). Hidden folders are skipped, as images.CollectImages
// skips them.
func subfolders(source string) ([]string, error) {
	entries, err := os.ReadDir(source)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(b, a) })
	return names, nil
}

// syncConfig is the config for one mass sync: scope is a sub-folder name or
// scopeAll.
func (a *App) syncConfig(scope string) config.Config {
	cfg := a.cfg()
	cfg.Subfolder, cfg.WholeSource = "", false
	if scope == scopeAll {
		cfg.WholeSource = true
		return cfg
	}
	cfg.Subfolder = scope
	return cfg
}

// askFullSync is the second gate on the one scan that is not sub-folder
// scoped. Cancelling returns to the scope dialog rather than the main window.
func (a *App) askFullSync(ctx gui.EventCtx) {
	ctx.Window.Dialog(gui.DialogCfg{
		DialogType: gui.DialogConfirm,
		Title:      "Sync the entire source folder?",
		Body:       "This scans every sub-folder of the source directory (all months) and uploads every image not already in the backend. If you have many photos this can take a very long time.",
		OnOkYes:    func(_ *gui.Window) { a.startSync(scopeAll) },
		OnCancelNo: func(_ *gui.Window) { a.openSyncModal(ctx) },
	})
}

func (a *App) startSync(scope string) {
	cfg := a.syncConfig(scope)
	a.mu.Lock()
	if a.syncRunning {
		a.mu.Unlock()
		return
	}
	a.syncRunning = true
	a.mu.Unlock()
	a.push("Sync started — scanning " + cfg.ScanDir() + "…")
	go func() {
		err := app.SyncRun(cfg, a.push)
		a.mu.Lock()
		a.syncRunning = false
		a.mu.Unlock()
		if err != nil {
			a.push("Sync failed: " + err.Error())
			return
		}
		a.push("Sync complete")
	}()
}

func (a *App) quit(ctx gui.EventCtx) {
	ctx.Window.Close()
}

// Run takes the already-resolved config. startupErr, when non-nil, is
// surfaced in the window instead of aborting the launch.
func Run(cfg config.Config, startupErr error, version string, iconPNG []byte) error {
	backendName := cfg.Backend
	if backendName == "" {
		backendName = config.BackendImmich
	}
	app := &App{
		version:        version,
		backend:        backendName,
		bootSource:     cfg.Source,
		source:         cfg.Source,
		instanceURL:    cfg.InstanceURL,
		apiKey:         cfg.APIKey,
		gpClientID:     "",
		gpClientSecret: "",
		gpRefreshToken: "",
		concurrency:    strconv.Itoa(cfg.Concurrency),
		dryRun:         cfg.DryRun,
		status:         "Watching for new images…",
	}
	if gp := cfg.GooglePhotos; gp != nil {
		app.gpClientID = gp.ClientID
		app.gpClientSecret = gp.ClientSecret
		app.gpRefreshToken = gp.RefreshToken
	}
	w := gui.NewWindow(gui.WindowCfg{
		Title:   "VRC Photo Sync",
		Width:   420,
		Height:  680,
		State:   app,
		IconPNG: iconPNG,
		OnInit: func(w *gui.Window) {
			app.setWindow(w)
			w.SetView(app.view)
		},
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
			gui.Label(a.version, gui.CurrentTheme().TextStyleSecondary),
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
	fields := []gui.View{
		gui.Select(gui.SelectCfg{
			ID:       "backend",
			Label:    "Backend",
			Selected: []string{s.backend},
			Options: []gui.SelectOption{
				gui.NewSelectOption("Immich", config.BackendImmich),
				gui.NewSelectOption("Google Photos", config.BackendGPhoto),
			},
			Sizing: gui.FillFit,
			OnSelect: func(values []string, _ gui.EventCtx) {
				if len(values) > 0 {
					a.setBackend(values[0])
				}
			},
		}),
	}
	if s.backend == config.BackendGPhoto {
		loginLabel := "Login with Google"
		if s.loggingIn {
			loginLabel = "Signing in…"
		}
		signedIn := "Not signed in"
		if s.gpRefreshToken != "" {
			signedIn = "Signed in"
		}
		loginRow := []gui.View{gui.Button(gui.ButtonCfg{
			ID:       "gp-login",
			Label:    loginLabel,
			Disabled: s.loggingIn,
			OnClick:  func(_ gui.EventCtx) { a.startLogin() },
		})}
		if s.loggingIn {
			loginRow = append(loginRow, gui.Button(gui.ButtonCfg{
				ID:      "gp-login-cancel",
				Label:   "Cancel",
				OnClick: func(_ gui.EventCtx) { a.cancelLogin() },
			}))
		}
		loginRow = append(loginRow, gui.Label(signedIn, gui.CurrentTheme().TextStyleSecondary))
		fields = append(fields,
			gui.Input(gui.InputCfg{
				ID:          "gp-client-id",
				Label:       "Client ID",
				Text:        s.gpClientID,
				Placeholder: "OAuth client id",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, _ gui.EventCtx) {
					a.setGPClientID(v)
				},
			}),
			gui.Input(gui.InputCfg{
				ID:          "gp-client-secret",
				Label:       "Client secret",
				Text:        s.gpClientSecret,
				IsPassword:  true,
				Placeholder: "OAuth client secret",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, _ gui.EventCtx) {
					a.setGPClientSecret(v)
				},
			}),
			gui.Row(gui.ContainerCfg{
				Sizing:  gui.FillFit,
				Spacing: gui.SpacingSmall,
				Content: loginRow,
			}),
		)
	} else {
		fields = append(fields,
			gui.Input(gui.InputCfg{
				ID:          "instance-url",
				Label:       "Instance URL",
				Text:        s.instanceURL,
				Placeholder: "http://192.168.1.10:2283",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, _ gui.EventCtx) {
					a.setInstanceURL(v)
				},
			}),
			gui.Input(gui.InputCfg{
				ID:          "api-key",
				Label:       "API key",
				Text:        s.apiKey,
				IsPassword:  true,
				Placeholder: "API key",
				Sizing:      gui.FillFit,
				OnTextChanged: func(v string, _ gui.EventCtx) {
					a.setAPIKey(v)
				},
			}),
		)
	}
	fields = append(fields,
		gui.Input(gui.InputCfg{
			ID:          "source",
			Label:       "Source",
			Text:        s.source,
			Placeholder: `C:\Users\You\Pictures\VRChat`,
			Sizing:      gui.FillFit,
			OnTextChanged: func(v string, _ gui.EventCtx) {
				a.setSource(v)
			},
		}),
		gui.Input(gui.InputCfg{
			ID:          "concurrency",
			Label:       "Concurrency",
			Text:        s.concurrencyText,
			Placeholder: "4",
			Sizing:      gui.FillFit,
			OnTextChanged: func(v string, _ gui.EventCtx) {
				a.setConcurrency(v)
			},
		}),
	)
	return gui.Column(gui.ContainerCfg{
		Sizing:  gui.FillFit,
		Spacing: gui.SpacingSmall,
		Content: append(fields,
			gui.LabeledToggle("dry-run", "Dry run — preview only, do not upload", s.dryRun, func(_ gui.EventCtx) {
				a.toggleDryRun()
			}),
		),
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
			OnClick: func(ctx gui.EventCtx) { a.openSyncModal(ctx) },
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
