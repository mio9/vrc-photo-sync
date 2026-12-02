package config

import (
	"encoding/json"
	"errors"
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

// Flags carries the raw command-line flag values. main populates Given from
// flag.Visit so an unset flag never overrides the user config file.
type Flags struct {
	Source      string
	InstanceURL string
	APIKey      string
	Concurrency int
	DryRun      bool
	Sync        bool
	Given       map[string]bool
}

// fileConfig is the on-disk shape. Pointer fields distinguish "absent" from
// an explicit "false".
type fileConfig struct {
	Source      string `json:"source"`
	InstanceURL string `json:"instanceUrl"`
	APIKey      string `json:"apiKey"`
	Concurrency int    `json:"concurrency"`
	DryRun      *bool  `json:"dryRun"`
	Sync        *bool  `json:"sync"`
}

// userConfigPath returns <user config dir>/vrcss/config.json. On Windows the
// user config dir is %APPDATA%, so this resolves to
// %APPDATA%\vrcss\config.json.

// firstNonEmpty returns the first non-empty value, giving the config file
// fallback only when the flag and environment are both unset.
func firstNonEmpty(flagSet bool, flagVal, envVal, fileVal string) string {
	if flagSet {
		return flagVal
	}
	if envVal != "" {
		return envVal
	}
	return fileVal
}

func userConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "vrcss", "config.json"), nil
}

func loadUserConfig(path string) (fileConfig, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return fileConfig{}, nil
	}
	if err != nil {
		return fileConfig{}, err
	}
	var fc fileConfig
	if err := json.Unmarshal(data, &fc); err != nil {
		return fileConfig{}, err
	}
	return fc, nil
}

// LoadConfig resolves every setting from the most specific source first:
// CLI flag > environment variable > user config file > built-in default.
// The user config file is optional; a missing file is silently skipped.
func LoadConfig(f Flags) (Config, error) {
	fc := fileConfig{}
	if path, err := userConfigPath(); err == nil {
		var err error
		fc, err = loadUserConfig(path)
		if err != nil {
			return Config{}, fmt.Errorf("cannot read config file %s: %w", path, err)
		}
	}

	source := firstNonEmpty(f.Given["source"], f.Source, "", fc.Source)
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

	instanceURL := firstNonEmpty(f.Given["instance-url"], f.InstanceURL, os.Getenv("IMMICH_URL"), fc.InstanceURL)
	if instanceURL == "" {
		return Config{}, fmt.Errorf("instance URL missing: pass --instance-url, set IMMICH_URL, or set instanceUrl in the user config file")
	}

	apiKey := firstNonEmpty(f.Given["api-key"], f.APIKey, os.Getenv("IMMICH_API_KEY"), fc.APIKey)
	if apiKey == "" {
		return Config{}, fmt.Errorf("API key missing: pass --api-key, set IMMICH_API_KEY, or set apiKey in the user config file")
	}

	concurrency := 0
	if f.Given["concurrency"] {
		concurrency = f.Concurrency
	}
	if concurrency == 0 {
		concurrency = fc.Concurrency
	}
	if concurrency == 0 {
		concurrency = 4
	}
	if concurrency < 1 {
		return Config{}, fmt.Errorf("concurrency must be >= 1 (set --concurrency or the config file)")
	}

	dryRun := false
	if f.Given["dry-run"] {
		dryRun = f.DryRun
	} else if fc.DryRun != nil {
		dryRun = *fc.DryRun
	}

	syncMode := false
	if f.Given["sync"] {
		syncMode = f.Sync
	} else if fc.Sync != nil {
		syncMode = *fc.Sync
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
