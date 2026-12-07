package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/sgtdi/fswatcher/v2"

	"mio9/vrc-photo-sync/internal/config"
	"mio9/vrc-photo-sync/internal/googlephotos"
	"mio9/vrc-photo-sync/internal/images"
	"mio9/vrc-photo-sync/internal/immich"
)

// Watch uploads new images as they appear until Ctrl+C.
func Watch(cfg config.Config) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	err := WatchEventLoop(ctx, func() config.Config { return cfg }, func(msg string) {
		if msg != "" {
			fmt.Println(msg)
		}
	})
	if err != nil {
		return err
	}
	fmt.Println("stopped")
	return nil
}

// WatchEventLoop drives the filesystem watch loop until ctx is cancelled.
// Status lines (""-empty lines skipped) are delivered to onStatus.
func WatchEventLoop(ctx context.Context, getConfig func() config.Config, onStatus func(string)) error {
	cfg := getConfig()
	w, err := fswatcher.New(
		fswatcher.WithPath(cfg.Source,
			fswatcher.WithEventMask(fswatcher.EventCreate),
		),
		fswatcher.WithCooldown(500*time.Millisecond),
	)
	if err != nil {
		return fmt.Errorf("watcher: %w", err)
	}
	defer w.Close()

	result := make(chan error, 1)
	go func() { result <- w.Watch(ctx) }()

	onStatus(fmt.Sprintf("watching %s for new images", cfg.ScanDir()))
	if info, err := os.Stat(cfg.ScanDir()); err != nil || !info.IsDir() {
		onStatus(fmt.Sprintf("note: %s does not exist yet — only new images under it are picked up", cfg.ScanDir()))
	}

	for event := range w.Events() {
		handleWatchEvent(getConfig(), event.Path, onStatus)
	}
	if err := <-result; err != nil {
		return err
	}
	return nil
}

func handleWatchEvent(cfg config.Config, path string, onStatus func(string)) {
	if !InScope(cfg, path) || !images.IsImage(path) {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return
	}
	sum, err := images.SHA1File(path)
	if err != nil {
		onStatus(fmt.Sprintf("warning: skipped %s: %v", path, err))
		return
	}
	file := images.ImageFile{Path: path, Size: info.Size(), Mtime: info.ModTime(), Checksum: sum}

	if cfg.DryRun {
		onStatus(fmt.Sprintf("  would upload: %s", path))
		return
	}

	if cfg.Backend == config.BackendImmich {
		client := immich.NewClient(cfg.InstanceURL, cfg.APIKey)
		duplicates, err := client.BulkUploadCheck([]images.ImageFile{file})
		if err != nil {
			onStatus(fmt.Sprintf("error: duplicate check: %v", err))
			return
		}
		if duplicates[file.Path] {
			return
		}
		if err := client.Upload(file); err != nil {
			onStatus(fmt.Sprintf("FAILED: %s: %v", path, err))
			return
		}
		onStatus(fmt.Sprintf("  uploaded: %s", path))
	}
	if cfg.Backend == config.BackendGPhoto && cfg.GooglePhotos != nil {
		gp := googlephotos.NewClient(cfg.GooglePhotos.ClientID, cfg.GooglePhotos.ClientSecret, cfg.GooglePhotos.RefreshToken)
		if err := gp.Upload(context.Background(), file); err != nil {
			onStatus(fmt.Sprintf("FAILED: %s: %v (Google Photos)", path, err))
			return
		}
		onStatus(fmt.Sprintf("  uploaded: %s (Google Photos)", path))
	}
}

// InScope reports whether path lies inside the directory the sync is scoped to
// (a sub-folder by default, the whole source with WholeSource).
func InScope(cfg config.Config, path string) bool {
	if cfg.WholeSource {
		return true
	}
	dir := cfg.ScanDir()
	return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
}
