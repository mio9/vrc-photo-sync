package main

import (
	"flag"
	"fmt"
	"os"

	"mio9/vrc-screenshot-sync/internal/app"
	"mio9/vrc-screenshot-sync/internal/config"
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

	cfg, err := config.LoadConfig(*source, *instanceURL, *apiKey, *concurrency, *dryRun, *syncMode)
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if err := app.Run(cfg); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
