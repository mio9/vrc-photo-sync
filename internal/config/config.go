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
	Source       string
	InstanceURL  string
	APIKey       string
	Concurrency  int
	DryRun       bool
	Sync         bool
	GooglePhotos *GooglePhotosConfig
}

// GooglePhotosConfig is the Google Photos destination; nil = disabled.
type GooglePhotosConfig struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
}

// Flags carries the raw flag values; Given is populated from flag.Visit.
type Flags struct {
	Source                   string
	InstanceURL              string
	APIKey                   string
	Concurrency              int
	DryRun                   bool
	Sync                     bool
	GooglePhotosClientID     string
	GooglePhotosClientSecret string
	GooglePhotosRefreshToken string
	Given                    map[string]bool
}

// fileConfig is the on-disk shape. Pointer fields = absent vs explicit "false".
type fileConfig struct {
	Source      string `json:"source"`
	InstanceURL string `json:"instanceUrl"`
	APIKey      string `json:"apiKey"`
	Concurrency int    `json:"concurrency"`
	DryRun      *bool  `json:"dryRun"`
	Sync        *bool  `json:"sync"`

	GooglePhotos fileGooglePhotos `json:"googlePhotos"`
}

// fileGooglePhotos is the on-disk shape; plain strings distinguish
// absent from present by being empty.
type fileGooglePhotos struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
	RefreshToken string `json:"refreshToken"`
}

// firstNonEmpty: flag > env > file.
func firstNonEmpty(flagSet bool, flagVal, envVal, fileVal string) string {
	if flagSet {
		return flagVal
	}
	if envVal != "" {
		return envVal
	}
	return fileVal
}

// ConfigPath returns the user config file (<user config dir>/vrc-photo-sync/config.json).
func ConfigPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "vrc-photo-sync", "config.json"), nil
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

// SetEdit writes the UI-editable fields to the user config file,
// preserving any other keys.
func SetEdit(path string, source, instanceURL, apiKey string, concurrency int, dryRun bool) error {
	cfg := map[string]any{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		// fresh file
	} else if err != nil {
		return err
	} else if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("cannot parse config file %s: %w", path, err)
	}

	cfg["source"] = source
	cfg["instanceUrl"] = instanceURL
	cfg["apiKey"] = apiKey
	cfg["concurrency"] = concurrency
	cfg["dryRun"] = dryRun

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, out, 0o600)
}

// Resolve resolves flags/env/file without validation.
func Resolve(f Flags) (Config, error) {
	fc := fileConfig{}
	if path, err := ConfigPath(); err == nil {
		var err error
		fc, err = loadUserConfig(path)
		if err != nil {
			return Config{}, fmt.Errorf("cannot read config file %s: %w", path, err)
		}
	}

	source := firstNonEmpty(f.Given["source"], f.Source, "", fc.Source)
	if source == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			source = filepath.Join(home, "Pictures", "VRChat")
		}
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

	gp := &GooglePhotosConfig{
		ClientID:     firstNonEmpty(f.Given["google-photos-client-id"], f.GooglePhotosClientID, os.Getenv("GOOGLE_PHOTOS_CLIENT_ID"), fc.GooglePhotos.ClientID),
		ClientSecret: firstNonEmpty(f.Given["google-photos-client-secret"], f.GooglePhotosClientSecret, os.Getenv("GOOGLE_PHOTOS_CLIENT_SECRET"), fc.GooglePhotos.ClientSecret),
		RefreshToken: firstNonEmpty(f.Given["google-photos-refresh-token"], f.GooglePhotosRefreshToken, os.Getenv("GOOGLE_PHOTOS_REFRESH_TOKEN"), fc.GooglePhotos.RefreshToken),
	}
	var googlePhotos *GooglePhotosConfig
	if gp.ClientID != "" || gp.ClientSecret != "" || gp.RefreshToken != "" {
		googlePhotos = gp
	}

	return Config{
		Source:       source,
		InstanceURL:  NormalizeAPIURL(firstNonEmpty(f.Given["instance-url"], f.InstanceURL, os.Getenv("IMMICH_URL"), fc.InstanceURL)),
		APIKey:       firstNonEmpty(f.Given["api-key"], f.APIKey, os.Getenv("IMMICH_API_KEY"), fc.APIKey),
		Concurrency:  concurrency,
		DryRun:       dryRun,
		Sync:         syncMode,
		GooglePhotos: googlePhotos,
	}, nil
}

// Validate checks that the config is usable.
func Validate(cfg Config) error {
	if cfg.Source == "" {
		return fmt.Errorf("cannot determine source directory: pass --source or set source in the user config file")
	}
	info, err := os.Stat(cfg.Source)
	if err != nil {
		return fmt.Errorf("source directory: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source %q is not a directory", cfg.Source)
	}
	immichSet := cfg.InstanceURL != "" || cfg.APIKey != ""
	if immichSet && (cfg.InstanceURL == "" || cfg.APIKey == "") {
		if cfg.InstanceURL == "" {
			return fmt.Errorf("instance URL missing: pass --instance-url, set IMMICH_URL, or set instanceUrl in the user config file")
		}
		return fmt.Errorf("API key missing: pass --api-key, set IMMICH_API_KEY, or set apiKey in the user config file")
	}
	if gp := cfg.GooglePhotos; gp != nil {
		missing := []string{}
		if gp.ClientID == "" {
			missing = append(missing, "clientId")
		}
		if gp.ClientSecret == "" {
			missing = append(missing, "clientSecret")
		}
		if gp.RefreshToken == "" {
			missing = append(missing, "refreshToken")
		}
		if len(missing) > 0 {
			return fmt.Errorf("googlePhotos incomplete: missing %s (pass --google-photos-*, set GOOGLE_PHOTOS_*, or set the googlePhotos block in the user config file)", strings.Join(missing, ", "))
		}
	}
	if !immichSet && cfg.GooglePhotos == nil {
		return fmt.Errorf("no upload backend configured: pass --instance-url/--api-key (Immich) or --google-photos-* (Google Photos), or set them in the user config file")
	}
	if cfg.Concurrency < 1 {
		return fmt.Errorf("concurrency must be >= 1 (set --concurrency or the config file)")
	}
	return nil
}

// LoadConfig resolves settings and validates them.
func LoadConfig(f Flags) (Config, error) {
	cfg, err := Resolve(f)
	if err != nil {
		return Config{}, err
	}
	if err := Validate(cfg); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// NormalizeAPIURL appends /api if missing.
func NormalizeAPIURL(raw string) string {
	if raw == "" {
		return ""
	}
	u := strings.TrimRight(raw, "/")
	if !strings.HasSuffix(u, "/api") {
		u += "/api"
	}
	return u
}
