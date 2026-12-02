//go:build windows

package ui

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/jchv/go-webview2"
	"mio9/vrc-screenshot-sync/internal/app"
	"mio9/vrc-screenshot-sync/internal/config"
)

//go:embed ui.html
var pageTemplate string

type session struct {
	wv   webview2.WebView
	mu   sync.Mutex
	cfg  config.Config
	push func(string)

	syncRunning bool
}

// Run shows the window and runs until it is closed. The watch loop runs
// in the background until close, as in CLI watch mode.
func Run(cfg config.Config, startupErr error) error {
	wv := webview2.NewWithOptions(webview2.WebViewOptions{
		WindowOptions: webview2.WindowOptions{
			Title:  "VRC Screenshot Sync",
			Width:  760,
			Height: 620,
			Center: true,
		},
	})
	if wv == nil {
		return fmt.Errorf("failed to create webview window")
	}

	ctx, cancel := context.WithCancel(context.Background())
	s := &session{wv: wv, cfg: cfg}
	s.push = func(msg string) {
		if msg == "" {
			return
		}
		wv.Dispatch(func() {
			wv.Eval("window._pushStatus(" + jsString(msg) + ")")
		})
	}

	if err := wv.Bind("saveSettings", s.saveSettings); err != nil {
		return err
	}
	if err := wv.Bind("fullSync", s.beginFullSync); err != nil {
		return err
	}
	if err := wv.Bind("quit", s.quit); err != nil {
		return err
	}

	go s.runWatch(ctx)

	wv.SetHtml(renderPage(cfg))

	if startupErr != nil {
		s.push("Configuration incomplete: " + startupErr.Error() + " — set the values below and save")
	}
	wv.Run()
	cancel()
	return nil
}

func (s *session) currentCfg() config.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

func (s *session) setCfg(cfg config.Config) {
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
}

func (s *session) runWatch(ctx context.Context) {
	err := app.WatchEventLoop(ctx, func() config.Config { return s.currentCfg() }, s.push)
	if err != nil {
		s.push("watcher error: " + err.Error())
	}
}

func (s *session) saveSettings(source, instanceURL, apiKey string, concurrency int, dryRun bool) (string, error) {
	oldSource := s.currentCfg().Source

	path, err := config.ConfigPath()
	if err != nil {
		return "", err
	}
	if err := config.SetEdit(path, source, instanceURL, apiKey, concurrency, dryRun); err != nil {
		return "", err
	}

	if concurrency < 1 {
		concurrency = 4
	}
	s.setCfg(config.Config{
		Source:      source,
		InstanceURL: config.NormalizeAPIURL(instanceURL),
		APIKey:      apiKey,
		Concurrency: concurrency,
		DryRun:      dryRun,
		Sync:        s.currentCfg().Sync,
	})

	msg := "Saved to " + path
	if source != oldSource {
		msg += " — source changes apply on restart"
	}
	return msg, nil
}

func (s *session) beginFullSync() string {
	s.mu.Lock()
	if s.syncRunning {
		s.mu.Unlock()
		return "Full sync already running"
	}
	s.syncRunning = true
	s.mu.Unlock()

	s.push("Full sync started — scanning the source folder…")
	go func() {
		defer func() {
			s.mu.Lock()
			s.syncRunning = false
			s.mu.Unlock()
		}()
		if err := app.SyncRun(s.currentCfg(), s.push); err != nil {
			s.push("Full sync failed: " + err.Error())
		} else {
			s.push("Full sync complete")
		}
	}()
	return "Full sync started"
}

func (s *session) quit() {
	s.wv.Terminate()
}

func renderPage(cfg config.Config) string {
	data := map[string]any{
		"source":      cfg.Source,
		"instanceUrl": cfg.InstanceURL,
		"apiKey":      cfg.APIKey,
		"concurrency": cfg.Concurrency,
		"dryRun":      cfg.DryRun,
	}
	j, err := json.Marshal(data)
	if err != nil {
		return pageTemplate
	}
	return strings.Replace(pageTemplate, "/*__CONFIG__*/", string(j), 1)
}

func jsString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "null"
	}
	return string(b)
}
