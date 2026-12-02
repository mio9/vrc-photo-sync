package main

import (
	"flag"
	"fmt"
	"os"
)

func main() {
	var (
		source      = flag.String("source", "", `directory to scan (default: Pictures\VRChat in the user profile)`)
		instanceURL = flag.String("instance-url", "", "Immich instance URL, e.g. http://192.168.1.10:2283 (default: $IMMICH_URL)")
		apiKey      = flag.String("api-key", "", "Immich API key (default: $IMMICH_API_KEY)")
		concurrency = flag.Int("concurrency", 4, "parallel uploads")
		dryRun      = flag.Bool("dry-run", false, "print what would be synced and exit without uploading")
		syncMode    = flag.Bool("sync", false, "one-shot mass upload: scan, check duplicates, upload missing files and exit (default: watch for new images)")
	)
	flag.Parse()

	cfg, err := loadConfig(*source, *instanceURL, *apiKey, *concurrency, *dryRun, *syncMode)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if err := run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(cfg Config) error {
	if cfg.Sync {
		return runSync(cfg)
	}
	return runWatch(cfg)
}

func runSync(cfg Config) error {
	fmt.Printf("scanning %s ...\n", cfg.Source)
	files, err := collectImages(cfg.Source)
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

	client := newClient(cfg.InstanceURL, cfg.APIKey)

	fmt.Println("checking which images are already uploaded ...")
	duplicates, err := client.bulkUploadCheck(files)
	if err != nil {
		return fmt.Errorf("duplicate check: %w", err)
	}

	var toUpload []ImageFile
	for _, f := range files {
		if !duplicates[f.Path] {
			toUpload = append(toUpload, f)
		}
	}
	fmt.Printf("%d already in Immich, %d to upload\n", len(duplicates), len(toUpload))
	if len(toUpload) == 0 {
		return nil
	}

	failures := syncFiles(client, toUpload, cfg.Concurrency)
	fmt.Printf("uploaded %d, %d failed\n", len(toUpload)-len(failures), len(failures))
	if len(failures) > 0 {
		for _, f := range failures {
			fmt.Fprintf(os.Stderr, "FAILED: %s: %v\n", f.path, f.err)
		}
		return fmt.Errorf("%d upload(s) failed", len(failures))
	}
	return nil
}
