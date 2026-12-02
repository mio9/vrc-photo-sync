package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Config struct {
	Source      string
	InstanceURL string
	APIKey      string
	Concurrency int
	DryRun      bool
	Sync        bool
}

func LoadConfig(source, instanceURL, apiKey string, concurrency int, dryRun, syncMode bool) (Config, error) {
	if source == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Config{}, fmt.Errorf("cannot determine user home directory: %w", err)
		}
		source = filepath.Join(home, "Pictures", "VRChat")
	}
	info, err := os.Stat(source)
	if err != nil {
		return Config{}, fmt.Errorf("source directory: %w", err)
	}
	if !info.IsDir() {
		return Config{}, fmt.Errorf("source %q is not a directory", source)
	}

	if instanceURL == "" {
		instanceURL = os.Getenv("IMMICH_URL")
	}
	if instanceURL == "" {
		return Config{}, fmt.Errorf("instance URL missing: pass --instance-url or set IMMICH_URL")
	}
	if apiKey == "" {
		apiKey = os.Getenv("IMMICH_API_KEY")
	}
	if apiKey == "" {
		return Config{}, fmt.Errorf("API key missing: pass --api-key or set IMMICH_API_KEY")
	}
	if concurrency < 1 {
		return Config{}, fmt.Errorf("--concurrency must be >= 1")
	}

	return Config{
		Source:      source,
		InstanceURL: normalizeAPIURL(instanceURL),
		APIKey:      apiKey,
		Concurrency: concurrency,
		DryRun:      dryRun,
		Sync:        syncMode,
	}, nil
}

// normalizeAPIURL accepts either the server root or the API root and always
// returns the /api root used by the Immich REST API.
func normalizeAPIURL(raw string) string {
	u := strings.TrimRight(raw, "/")
	if !strings.HasSuffix(u, "/api") {
		u += "/api"
	}
	return u
}
