package app

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/sgtdi/fswatcher/v2"

	"mio9/vrc-screenshot-sync/internal/config"
	"mio9/vrc-screenshot-sync/internal/images"
	"mio9/vrc-screenshot-sync/internal/immich"
)

// Watch watches the source directory and uploads new images as they appear.
// It runs until Ctrl+C (or another interrupt).
func Watch(cfg config.Config) error {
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	result := make(chan error, 1)
	go func() { result <- w.Watch(ctx) }()

	fmt.Printf("watching %s for new images (Ctrl+C to stop)\n", cfg.Source)
	client := immich.NewClient(cfg.InstanceURL, cfg.APIKey)

	for event := range w.Events() {
		handleWatchEvent(client, cfg, event.Path)
	}
	if err := <-result; err != nil {
		return err
	}
	fmt.Println("stopped")
	return nil
}

func handleWatchEvent(client *immich.Client, cfg config.Config, path string) {
	if !images.IsImage(path) {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return
	}
	sum, err := images.SHA1File(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: skipped %s: %v\n", path, err)
		return
	}
	file := images.ImageFile{Path: path, Size: info.Size(), Mtime: info.ModTime(), Checksum: sum}

	if cfg.DryRun {
		fmt.Printf("  would upload: %s\n", path)
		return
	}

	duplicates, err := client.BulkUploadCheck([]images.ImageFile{file})
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: duplicate check: %v\n", err)
		return
	}
	if duplicates[file.Path] {
		return
	}
	if err := client.Upload(file); err != nil {
		fmt.Fprintf(os.Stderr, "FAILED: %s: %v\n", path, err)
		return
	}
	fmt.Printf("  uploaded: %s\n", path)
}
