package main

import (
	"flag"
	"fmt"
	"os"

	"mio9/vrc-screenshot-sync/internal/app"
	"mio9/vrc-screenshot-sync/internal/config"
	"mio9/vrc-screenshot-sync/internal/ui"
)

func main() {
	var (
		source      = flag.String("source", "", `directory to scan (default: Pictures\VRChat in the user profile)`)
		instanceURL = flag.String("instance-url", "", "Immich instance URL, e.g. http://192.168.1.10:2283 (default: $IMMICH_URL, then the user config file)")
		apiKey      = flag.String("api-key", "", "Immich API key (default: $IMMICH_API_KEY, then the user config file)")
		concurrency = flag.Int("concurrency", 0, "parallel uploads (default: 4)")
		dryRun      = flag.Bool("dry-run", false, "print what would be synced and exit without uploading")
		syncMode    = flag.Bool("sync", false, "one-shot mass upload: scan, check duplicates, upload missing files and exit (default: watch for new images)")
	)
	flag.Parse()

	given := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { given[f.Name] = true })

	// No flags at all: double-clicked as a GUI app.
	if len(given) == 0 {
		uiMode()
		return
	}
	allocConsole()
	t := config.Flags{
		Source:      *source,
		InstanceURL: *instanceURL,
		APIKey:      *apiKey,
		Concurrency: *concurrency,
		DryRun:      *dryRun,
		Sync:        *syncMode,
		Given:       given,
	}
	cfg, err := config.LoadConfig(t)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if err := app.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func uiMode() {
	hideConsole()
	cfg, resolveErr := config.Resolve(config.Flags{})
	var startupErr error
	if resolveErr != nil {
		startupErr = resolveErr
	} else {
		startupErr = config.Validate(cfg)
	}
	if err := ui.Run(cfg, startupErr); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
