package app

import (
	"fmt"
	"os"
	"sync"

	"mio9/vrc-screenshot-sync/internal/config"
	"mio9/vrc-screenshot-sync/internal/images"
	"mio9/vrc-screenshot-sync/internal/immich"
)

// Sync runs the one-shot mass sync: scan, check which files are already in
// Immich (by checksum), upload the missing ones and exit.
func Sync(cfg config.Config) error {
	fmt.Printf("scanning %s ...\n", cfg.Source)
	files, err := images.CollectImages(cfg.Source)
	if err != nil {
		return err
	}
	fmt.Printf("found %d image files\n", len(files))
	if len(files) == 0 {
		return nil
	}

	if cfg.DryRun {
		shown := len(files)
		if shown > 25 {
			shown = 25
		}
		for _, f := range files[:shown] {
			fmt.Printf("  %s\n", f.Path)
		}
		if len(files) > shown {
			fmt.Printf("  ... and %d more\n", len(files)-shown)
		}
		fmt.Println("dry-run: no uploads")
		return nil
	}

	client := immich.NewClient(cfg.InstanceURL, cfg.APIKey)

	fmt.Println("checking which images are already uploaded ...")
	duplicates, err := client.BulkUploadCheck(files)
	if err != nil {
		return fmt.Errorf("duplicate check: %w", err)
	}

	var toUpload []images.ImageFile
	for _, f := range files {
		if !duplicates[f.Path] {
			toUpload = append(toUpload, f)
		}
	}
	fmt.Printf("%d already in Immich, %d to upload\n", len(duplicates), len(toUpload))
	if len(toUpload) == 0 {
		return nil
	}

	failures := SyncFiles(client, toUpload, cfg.Concurrency)
	fmt.Printf("uploaded %d, %d failed\n", len(toUpload)-len(failures), len(failures))
	if len(failures) > 0 {
		for _, f := range failures {
			fmt.Fprintf(os.Stderr, "FAILED: %s: %v\n", f.Path, f.Err)
		}
		return fmt.Errorf("%d upload(s) failed", len(failures))
	}
	return nil
}

// FileError is a single failed upload.
type FileError struct {
	Path string
	Err  error
}

// SyncFiles uploads files to Immich with at most concurrency in flight.
// It returns one FileError per failed upload.
func SyncFiles(client *immich.Client, files []images.ImageFile, concurrency int) []FileError {
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []FileError
	done := 0

	for _, f := range files {
		wg.Add(1)
		go func(f images.ImageFile) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			err := client.Upload(f)
			mu.Lock()
			done++
			if err != nil {
				failures = append(failures, FileError{f.Path, err})
			}
			progress := done
			mu.Unlock()
			if progress%200 == 0 {
				fmt.Printf("  ... %d/%d\n", progress, len(files))
			}
		}(f)
	}
	wg.Wait()
	return failures
}
