package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Config struct {
	Backend      string
	Source       string
	Subfolder    string // scan/watch only <Source>/<Subfolder>; "" = current month (see ScanDir)
	WholeSource  bool   // scan the whole Source, ignoring Subfolder
	InstanceURL  string
	APIKey       string
	Concurrency  int
	DryRun       bool
	Sync         bool
	GooglePhotos *GooglePhotosConfig
}

// Backend identifiers.
const (
	BackendImmich = "immich"
	BackendGPhoto = "gphoto"
)

// GooglePhotosConfig is the Google Photos destination; nil = disabled.
type GooglePhotosConfig struct {
	ClientID     string
	ClientSecret string
	RefreshToken string
}

// Flags carries the raw flag values; Given is populated from flag.Visit.
type Flags struct {
	Backend                  string
	Source                   string
	InstanceURL              string
	APIKey                   string
	Concurrency              int
	DryRun                   bool
	Sync                     bool
	GooglePhotosClientID     string
	GooglePhotosClientSecret string
	GooglePhotosRefreshToken string
	Subfolder                string
	WholeSource              bool
	Given                    map[string]bool
}

// fileConfig is the on-disk shape. Pointer fields = absent vs explicit "false".
type fileConfig struct {
	Backend     string `json:"backend"`
	Source      string `json:"source"`
	InstanceURL string `json:"instanceUrl"`
	APIKey      string `json:"apiKey"`
	Concurrency int    `json:"concurrency"`
	DryRun      *bool  `json:"dryRun"`
	Sync        *bool  `json:"sync"`
	Subfolder   string `json:"subfolder"`
	WholeSource *bool  `json:"wholeSource"`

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
func SetEdit(path, backend, source, instanceURL, apiKey string, googlePhotos *GooglePhotosConfig, concurrency int, dryRun bool) error {
	cfg := map[string]any{}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		// fresh file
	} else if err != nil {
		return err
	} else if err := json.Unmarshal(data, &cfg); err != nil {
		return fmt.Errorf("cannot parse config file %s: %w", path, err)
	}

	cfg["backend"] = backend
	cfg["source"] = source
	cfg["instanceUrl"] = instanceURL
	cfg["apiKey"] = apiKey
	cfg["concurrency"] = concurrency
	cfg["dryRun"] = dryRun
	if googlePhotos != nil {
		cfg["googlePhotos"] = map[string]string{
			"clientId":     googlePhotos.ClientID,
			"clientSecret": googlePhotos.ClientSecret,
			"refreshToken": googlePhotos.RefreshToken,
		}
	} else {
		delete(cfg, "googlePhotos")
	}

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
	subfolder := firstNonEmpty(f.Given["subfolder"], strings.TrimSpace(f.Subfolder), "", strings.TrimSpace(fc.Subfolder))
	wholeSource := false
	if f.Given["whole-source"] {
		wholeSource = f.WholeSource
	} else if fc.WholeSource != nil {
		wholeSource = *fc.WholeSource
	}
	if wholeSource {
		if f.Given["subfolder"] && f.Subfolder != "" {
			return Config{}, fmt.Errorf("--whole-source and --subfolder cannot be combined")
		}
		subfolder = ""
	}

	backend := ""
	if f.Given["backend"] {
		backend = strings.ToLower(strings.TrimSpace(f.Backend))
	}
	if backend == "" {
		backend = strings.ToLower(strings.TrimSpace(os.Getenv("BACKEND")))
	}
	if backend == "" {
		backend = strings.ToLower(strings.TrimSpace(fc.Backend))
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

	immichSet := firstNonEmpty(f.Given["instance-url"], f.InstanceURL, os.Getenv("IMMICH_URL"), fc.InstanceURL) != "" ||
		firstNonEmpty(f.Given["api-key"], f.APIKey, os.Getenv("IMMICH_API_KEY"), fc.APIKey) != ""
	if backend == "" {
		// Default: immich wins when set (previous primary backend);
		// otherwise Google Photos; otherwise immich and let validation report it.
		if immichSet {
			backend = BackendImmich
		} else if googlePhotos != nil {
			backend = BackendGPhoto
		} else {
			backend = BackendImmich
		}
	}

	return Config{
		Backend:      backend,
		Source:       source,
		InstanceURL:  NormalizeAPIURL(firstNonEmpty(f.Given["instance-url"], f.InstanceURL, os.Getenv("IMMICH_URL"), fc.InstanceURL)),
		APIKey:       firstNonEmpty(f.Given["api-key"], f.APIKey, os.Getenv("IMMICH_API_KEY"), fc.APIKey),
		Concurrency:  concurrency,
		DryRun:       dryRun,
		Sync:         syncMode,
		Subfolder:    subfolder,
		WholeSource:  wholeSource,
		GooglePhotos: googlePhotos,
	}, nil
}

// Validate checks that the config is usable.
func Validate(cfg Config) error {
	if cfg.Backend != BackendImmich && cfg.Backend != BackendGPhoto {
		return fmt.Errorf("unknown backend %q (want %q or %q)", cfg.Backend, BackendImmich, BackendGPhoto)
	}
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
	if cfg.Subfolder != "" && !IsSubfolderName(cfg.Subfolder) {
		return fmt.Errorf("sub-folder %q must be a single folder name such as 2026-12 (no path separators, no ..)", cfg.Subfolder)
	}
	immichSet := cfg.InstanceURL != "" || cfg.APIKey != ""
	switch cfg.Backend {
	case BackendImmich:
		if !immichSet && cfg.GooglePhotos == nil {
			return fmt.Errorf("no upload backend configured: pass --backend immich with --instance-url/--api-key (or set them in the config file), or --backend gphoto with --google-photos-*")
		}
		if cfg.InstanceURL == "" {
			return fmt.Errorf("instance URL missing: pass --instance-url, set IMMICH_URL, or set instanceUrl in the user config file")
		}
		if cfg.APIKey == "" {
			return fmt.Errorf("API key missing: pass --api-key, set IMMICH_API_KEY, or set apiKey in the user config file")
		}
	case BackendGPhoto:
		if cfg.GooglePhotos == nil {
			return fmt.Errorf("googlePhotos missing: set --google-photos-client-id/--google-photos-client-secret/--google-photos-refresh-token, GOOGLE_PHOTOS_*, or the googlePhotos block in the user config file")
		}
		missing := []string{}
		if cfg.GooglePhotos.ClientID == "" {
			missing = append(missing, "clientId")
		}
		if cfg.GooglePhotos.ClientSecret == "" {
			missing = append(missing, "clientSecret")
		}
		if cfg.GooglePhotos.RefreshToken == "" {
			missing = append(missing, "refreshToken")
		}
		if len(missing) > 0 {
			return fmt.Errorf("googlePhotos incomplete: missing %s (pass --google-photos-*, set GOOGLE_PHOTOS_*, or set the googlePhotos block in the user config file)", strings.Join(missing, ", "))
		}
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

// MonthDir is the VRChat monthly photo folder name for the current date.
func MonthDir() string { return time.Now().Format("2006-01") }

// IsSubfolderName reports whether s is usable as a single folder name under Source.
func IsSubfolderName(s string) bool {
	if s == "" || s == "." || s == ".." {
		return false
	}
	return !strings.ContainsAny(s, ` /\`) && s == filepath.Base(s)
}

// ScanDir is the directory a sync or watch is scoped to: the whole source when
// WholeSource is set, the named Subfolder, or the current month by default.
func (c Config) ScanDir() string {
	switch {
	case c.WholeSource:
		return c.Source
	case c.Subfolder != "":
		return filepath.Join(c.Source, c.Subfolder)
	default:
		return filepath.Join(c.Source, MonthDir())
	}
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
