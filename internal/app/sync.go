package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"mio9/vrc-photo-sync/internal/config"
	"mio9/vrc-photo-sync/internal/googlephotos"
	"mio9/vrc-photo-sync/internal/images"
	"mio9/vrc-photo-sync/internal/immich"
)

// Sync runs the one-shot mass sync: scan, check, upload missing, exit.
func Sync(cfg config.Config) error {
	return SyncRun(cfg, func(msg string) { fmt.Println(msg) })
}

// SyncRun drives the mass sync; status lines go to onStatus.
func SyncRun(cfg config.Config, onStatus func(string)) error {
	dir := cfg.ScanDir()
	onStatus(fmt.Sprintf("scanning %s ...", dir))
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		if cfg.Subfolder != "" {
			return fmt.Errorf("sub-folder %q does not exist under %s", cfg.Subfolder, cfg.Source)
		}
		onStatus(fmt.Sprintf("no %s folder under %s — nothing to sync", filepath.Base(dir), cfg.Source))
		return nil
	}
	if err != nil {
		return fmt.Errorf("scanning %s: %w", dir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("scanning %s: not a directory", dir)
	}
	files, err := images.CollectImages(dir, onStatus)
	if err != nil {
		return err
	}
	onStatus(fmt.Sprintf("found %d image files", len(files)))
	if len(files) == 0 {
		return nil
	}

	if cfg.DryRun {
		shown := min(len(files), 25)
		for _, f := range files[:shown] {
			onStatus("  " + f.Path)
		}
		if len(files) > shown {
			onStatus(fmt.Sprintf("  ... and %d more", len(files)-shown))
		}
		onStatus("dry-run: no uploads")
		return nil
	}

	var toUpload []images.ImageFile
	var failures []images.Failure

	if cfg.Backend == config.BackendImmich {
		client := immich.NewClient(cfg.InstanceURL, cfg.APIKey)

		onStatus("checking which images are already uploaded ...")
		duplicates, err := client.BulkUploadCheck(files)
		if err != nil {
			return fmt.Errorf("duplicate check: %w", err)
		}

		for _, f := range files {
			if !duplicates[f.Path] {
				toUpload = append(toUpload, f)
			}
		}
		onStatus(fmt.Sprintf("%d already in Immich, %d to upload", len(duplicates), len(toUpload)))
		if len(toUpload) == 0 {
			return nil
		}

		failures = SyncFiles(client, toUpload, cfg.Concurrency, onStatus)
		onStatus(fmt.Sprintf("Immich: uploaded %d, %d failed", len(toUpload)-len(failures), len(failures)))
	} else {
		toUpload = files
	}

	if len(toUpload) == 0 {
		return nil
	}

	if cfg.Backend == config.BackendGPhoto && cfg.GooglePhotos != nil {
		gp := googlephotos.NewClient(cfg.GooglePhotos.ClientID, cfg.GooglePhotos.ClientSecret, cfg.GooglePhotos.RefreshToken)
		gpFailures := gp.UploadBatch(context.Background(), toUpload, cfg.Concurrency)
		for _, f := range gpFailures {
			failures = append(failures, images.Failure{Path: f.Path, Err: f.Err})
		}
		onStatus(fmt.Sprintf("Google Photos: uploaded %d, %d failed", len(toUpload)-len(gpFailures), len(gpFailures)))
	}

	if len(failures) > 0 {
		for _, f := range failures {
			onStatus(fmt.Sprintf("FAILED: %s: %v", f.Path, f.Err))
		}
		return fmt.Errorf("%d upload(s) failed", len(failures))
	}
	return nil
}

// SyncFiles uploads with at most concurrency in flight; returns one images.Failure per failure.
func SyncFiles(client *immich.Client, files []images.ImageFile, concurrency int, onStatus func(string)) []images.Failure {
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []images.Failure
	done := 0

	for _, f := range files {
		wg.Add(1)
		go func(f images.ImageFile) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			err := client.Upload(f)
			mu.Lock()
			defer mu.Unlock()
			done++
			if err != nil {
				failures = append(failures, images.Failure{Path: f.Path, Err: err})
			}
			progress := done
			if progress%200 == 0 {
				onStatus(fmt.Sprintf("  ... %d/%d", progress, len(files)))
			}
		}(f)
	}
	wg.Wait()
	return failures
}
