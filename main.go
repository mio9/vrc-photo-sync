package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"mio9/vrc-photo-sync/internal/app"
	"mio9/vrc-photo-sync/internal/config"
	"mio9/vrc-photo-sync/internal/ui"
)

// version is set at build time via -ldflags "-X main.version=..."; "dev" when not injected.
var version = "dev"

// versionString appends the current datetime to dev builds, which carry no release tag.
func versionString() string {
	if version != "dev" {
		return version
	}
	return fmt.Sprintf("dev (%s)", time.Now().Format("2006-01-02 15:04:05"))
}

func main() {
	var (
		backend        = flag.String("backend", "", "upload backend: immich or gphoto (default: immich if configured, else google photos)")
		source         = flag.String("source", "", `directory to scan (default: Pictures\VRChat in the user profile)`)
		subfolder      = flag.String("subfolder", "", "only sync this sub-folder of the source, e.g. 2026-12 (default: the current month)")
		wholeSource    = flag.Bool("whole-source", false, "sync the entire source directory instead of a single sub-folder (overrides --subfolder)")
		instanceURL    = flag.String("instance-url", "", "Immich instance URL, e.g. http://192.168.1.10:2283 (default: $IMMICH_URL, then the user config file)")
		apiKey         = flag.String("api-key", "", "Immich API key (default: $IMMICH_API_KEY, then the user config file)")
		concurrency    = flag.Int("concurrency", 0, "parallel uploads (default: 4)")
		dryRun         = flag.Bool("dry-run", false, "print what would be synced and exit without uploading")
		syncMode       = flag.Bool("sync", false, "one-shot mass upload: scan, check duplicates, upload missing files and exit (default: watch for new images)")
		gpClientID     = flag.String("google-photos-client-id", "", "Google Photos OAuth client id (default: $GOOGLE_PHOTOS_CLIENT_ID, then the user config file)")
		gpClientSecret = flag.String("google-photos-client-secret", "", "Google Photos OAuth client secret (default: $GOOGLE_PHOTOS_CLIENT_SECRET, then the user config file)")
		gpRefreshToken = flag.String("google-photos-refresh-token", "", "Google Photos OAuth refresh token (default: $GOOGLE_PHOTOS_REFRESH_TOKEN, then the user config file)")
		showVersion    = flag.Bool("version", false, "print version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Println("vrc-photo-sync", versionString())
		return
	}

	given := map[string]bool{}
	flag.Visit(func(f *flag.Flag) { given[f.Name] = true })

	// No flags at all: double-clicked as a GUI app.
	if len(given) == 0 {
		uiMode()
		return
	}
	allocConsole()
	t := config.Flags{
		Backend:                  *backend,
		Source:                   *source,
		Subfolder:                *subfolder,
		WholeSource:              *wholeSource,
		InstanceURL:              *instanceURL,
		APIKey:                   *apiKey,
		Concurrency:              *concurrency,
		DryRun:                   *dryRun,
		Sync:                     *syncMode,
		GooglePhotosClientID:     *gpClientID,
		GooglePhotosClientSecret: *gpClientSecret,
		GooglePhotosRefreshToken: *gpRefreshToken,
		Given:                    given,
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
	if err := ui.Run(cfg, startupErr, versionString()); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
