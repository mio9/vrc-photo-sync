package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) (tmp string) {
	t.Helper()
	tmp = t.TempDir()
	t.Setenv("HOME", tmp)
	t.Setenv("USERPROFILE", tmp)
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("APPDATA", tmp)
	t.Setenv("IMMICH_URL", "")
	t.Setenv("IMMICH_API_KEY", "")
	t.Setenv("GOOGLE_PHOTOS_CLIENT_ID", "")
	t.Setenv("GOOGLE_PHOTOS_CLIENT_SECRET", "")
	t.Setenv("GOOGLE_PHOTOS_REFRESH_TOKEN", "")
	return tmp
}

func writeConfig(t *testing.T, tmp, json string) {
	t.Helper()
	dir := filepath.Join(tmp, "vrc-photo-sync")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(json), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestConfigFileOnly(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, tmp, `{"source":"`+src+`","instanceUrl":"http://file:2283","apiKey":"file-key","concurrency":7,"dryRun":true,"sync":true}`)

	cfg, err := LoadConfig(Flags{Given: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Source != src {
		t.Errorf("source = %q, want %q", cfg.Source, src)
	}
	if cfg.InstanceURL != "http://file:2283/api" {
		t.Errorf("instanceURL = %q, want http://file:2283/api", cfg.InstanceURL)
	}
	if cfg.APIKey != "file-key" {
		t.Errorf("apiKey = %q, want file-key", cfg.APIKey)
	}
	if cfg.Concurrency != 7 {
		t.Errorf("concurrency = %d, want 7", cfg.Concurrency)
	}
	if !cfg.DryRun {
		t.Error("dryRun = false, want true (from file)")
	}
	if !cfg.Sync {
		t.Error("sync = false, want true (from file)")
	}
}

func TestEnvOverridesFile(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, tmp, `{"source":"`+src+`","instanceUrl":"http://file:2283","apiKey":"file-key","concurrency":7,"dryRun":true}`)
	t.Setenv("IMMICH_URL", "http://env:2283")
	t.Setenv("IMMICH_API_KEY", "env-key")

	cfg, err := LoadConfig(Flags{Given: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.InstanceURL != "http://env:2283/api" {
		t.Errorf("instanceURL = %q, want env value", cfg.InstanceURL)
	}
	if cfg.APIKey != "env-key" {
		t.Errorf("apiKey = %q, want env value", cfg.APIKey)
	}
	if cfg.Concurrency != 7 {
		t.Errorf("concurrency = %d, want file value 7", cfg.Concurrency)
	}
	if !cfg.DryRun {
		t.Error("dryRun = false, want true (from file)")
	}
}

func TestFlagOverridesEnvAndFile(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, tmp, `{"source":"`+src+`","instanceUrl":"http://file:2283","apiKey":"file-key","concurrency":7,"dryRun":true,"sync":true}`)
	t.Setenv("IMMICH_URL", "http://env:2283")
	t.Setenv("IMMICH_API_KEY", "env-key")

	cfg, err := LoadConfig(Flags{
		InstanceURL: "http://flag:2283",
		Concurrency: 9,
		Sync:        false,
		Given:       map[string]bool{"instance-url": true, "concurrency": true, "sync": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.InstanceURL != "http://flag:2283/api" {
		t.Errorf("instanceURL = %q, want flag value", cfg.InstanceURL)
	}
	if cfg.APIKey != "env-key" {
		t.Errorf("apiKey = %q, want env value (flag/file absent)", cfg.APIKey)
	}
	if cfg.Concurrency != 9 {
		t.Errorf("concurrency = %d, want flag value 9", cfg.Concurrency)
	}
	if !cfg.DryRun {
		t.Error("dryRun = false, want true (from file)")
	}
	if cfg.Sync {
		t.Error("sync = true, want false (explicit flag beats file)")
	}
}

func TestNoConfigFileNoEnvDefaults(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(Flags{
		Source:      src,
		InstanceURL: "http://flag:2283",
		APIKey:      "flag-key",
		Given:       map[string]bool{"source": true, "instance-url": true, "api-key": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Concurrency != 4 {
		t.Errorf("concurrency = %d, want default 4", cfg.Concurrency)
	}
	if cfg.DryRun || cfg.Sync {
		t.Errorf("dryRun/sync = %v/%v, want false/false", cfg.DryRun, cfg.Sync)
	}
}

func TestDefaultSourceFromHome(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "Pictures", "VRChat")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(Flags{
		InstanceURL: "http://flag:2283",
		APIKey:      "flag-key",
		Given:       map[string]bool{"instance-url": true, "api-key": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Source != src {
		t.Errorf("source = %q, want default %q", cfg.Source, src)
	}
}

func TestInvalidConfigFile(t *testing.T) {
	tmp := setup(t)
	writeConfig(t, tmp, `{"instanceUrl":`)

	_, err := LoadConfig(Flags{Given: map[string]bool{}})
	if err == nil {
		t.Fatal("expected error for invalid config file")
	}
	if !strings.Contains(err.Error(), "config file") {
		t.Errorf("error %q does not mention the config file", err)
	}
}

func TestMissingInstanceURL(t *testing.T) {
	tmp := setup(t)
	if err := os.MkdirAll(filepath.Join(tmp, "Pictures", "VRChat"), 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(Flags{Given: map[string]bool{}})
	if err == nil {
		t.Fatal("expected error when no backend is configured")
	}
	if !strings.Contains(err.Error(), "no upload backend configured") {
		t.Errorf("error %q should say no upload backend configured", err)
	}
}

func TestGooglePhotosPrecedence(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, tmp, `{"source":"`+src+`","instanceUrl":"http://file:2283","apiKey":"file-key","googlePhotos":{"clientId":"file-id","clientSecret":"file-secret","refreshToken":"file-token"}}`)
	t.Setenv("GOOGLE_PHOTOS_CLIENT_ID", "env-id")

	cfg, err := LoadConfig(Flags{
		Given: map[string]bool{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GooglePhotos == nil {
		t.Fatal("googlePhotos = nil, want configured")
	}
	if cfg.GooglePhotos.ClientID != "env-id" {
		t.Errorf("clientId = %q, want env value", cfg.GooglePhotos.ClientID)
	}
	if cfg.GooglePhotos.ClientSecret != "file-secret" {
		t.Errorf("clientSecret = %q, want file value", cfg.GooglePhotos.ClientSecret)
	}
	if cfg.GooglePhotos.RefreshToken != "file-token" {
		t.Errorf("refreshToken = %q, want file value", cfg.GooglePhotos.RefreshToken)
	}
}

func TestGooglePhotosFlagBeatsEnvAndFile(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, tmp, `{"source":"`+src+`","instanceUrl":"http://file:2283","apiKey":"file-key","googlePhotos":{"clientId":"file-id","clientSecret":"file-secret","refreshToken":"file-token"}}`)
	t.Setenv("GOOGLE_PHOTOS_CLIENT_ID", "env-id")

	cfg, err := LoadConfig(Flags{
		GooglePhotosClientID:     "flag-id",
		GooglePhotosClientSecret: "file-secret-wins",
		Given:                    map[string]bool{"google-photos-client-id": true, "google-photos-client-secret": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GooglePhotos.ClientID != "flag-id" {
		t.Errorf("clientId = %q, want flag value", cfg.GooglePhotos.ClientID)
	}
	if cfg.GooglePhotos.ClientSecret != "file-secret-wins" {
		t.Errorf("clientSecret = %q, want flag value", cfg.GooglePhotos.ClientSecret)
	}
	if cfg.GooglePhotos.RefreshToken != "file-token" {
		t.Errorf("refreshToken = %q, want file value", cfg.GooglePhotos.RefreshToken)
	}
}

func TestGooglePhotosRequiredWhenSet(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(Flags{
		Source:               src,
		GooglePhotosClientID: "flag-id",
		Given:                map[string]bool{"source": true, "google-photos-client-id": true},
	})
	if err == nil {
		t.Fatal("expected error for incomplete googlePhotos")
	}
	if !strings.Contains(err.Error(), "googlePhotos incomplete") {
		t.Errorf("error %q should mention googlePhotos incomplete", err)
	}
}

func TestNoBackendConfigured(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := LoadConfig(Flags{
		Source: src,
		Given:  map[string]bool{"source": true},
	})
	if err == nil {
		t.Fatal("expected error when no backend is configured")
	}
	if !strings.Contains(err.Error(), "no upload backend configured") {
		t.Errorf("error %q should say no upload backend configured", err)
	}
}

func TestGooglePhotosOnlyValid(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}

	cfg, err := LoadConfig(Flags{
		Source:                   src,
		GooglePhotosClientID:     "id",
		GooglePhotosClientSecret: "secret",
		GooglePhotosRefreshToken: "token",
		Given: map[string]bool{
			"source":                      true,
			"google-photos-client-id":     true,
			"google-photos-client-secret": true,
			"google-photos-refresh-token": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GooglePhotos == nil {
		t.Error("googlePhotos = nil, want configured")
	}
	if cfg.InstanceURL != "" || cfg.APIKey != "" {
		t.Error("immich should be absent")
	}
}

func TestBackendFlagWins(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	// Both backends configured; explicit flag must pick one.
	writeConfig(t, tmp, `{"source":"`+src+`","instanceUrl":"http://file:2283","apiKey":"file-key","googlePhotos":{"clientId":"file-id","clientSecret":"file-secret","refreshToken":"file-token"}}`)

	cfg, err := LoadConfig(Flags{
		Backend: "gphoto",
		Given:   map[string]bool{"backend": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Backend != BackendGPhoto {
		t.Errorf("backend = %q, want gphoto", cfg.Backend)
	}
}

func TestBackendAutoDetect(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	// Only Google Photos configured -> gphoto.
	cfg, err := LoadConfig(Flags{
		Source:                   src,
		GooglePhotosClientID:     "id",
		GooglePhotosClientSecret: "secret",
		GooglePhotosRefreshToken: "token",
		Given: map[string]bool{
			"source":                      true,
			"google-photos-client-id":     true,
			"google-photos-client-secret": true,
			"google-photos-refresh-token": true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Backend != BackendGPhoto {
		t.Errorf("backend = %q, want gphoto", cfg.Backend)
	}

	// Only Immich configured -> immich.
	cfg, err = LoadConfig(Flags{
		Source:      src,
		InstanceURL: "http://flag:2283",
		APIKey:      "flag-key",
		Given:       map[string]bool{"source": true, "instance-url": true, "api-key": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Backend != BackendImmich {
		t.Errorf("backend = %q, want immich", cfg.Backend)
	}
}

func TestUnknownBackend(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := LoadConfig(Flags{
		Backend: "bogus",
		Source:  src,
		Given:   map[string]bool{"backend": true, "source": true},
	})
	if err == nil {
		t.Fatal("expected error for unknown backend")
	}
	if !strings.Contains(err.Error(), "unknown backend") {
		t.Errorf("error %q should mention unknown backend", err)
	}
}

func TestSubfolderDefaultsToCurrentMonth(t *testing.T) {
	setup(t)
	cfg, err := Resolve(Flags{Given: map[string]bool{}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cfg.ScanDir(), filepath.Join(cfg.Source, MonthDir()); got != want {
		t.Errorf("ScanDir() = %q, want %q", got, want)
	}
}

func TestSubfolderFlagAndWholeSource(t *testing.T) {
	setup(t)
	cfg, err := Resolve(Flags{Given: map[string]bool{"subfolder": true}, Subfolder: "2026-01"})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := cfg.ScanDir(), filepath.Join(cfg.Source, "2026-01"); got != want {
		t.Errorf("ScanDir() = %q, want %q", got, want)
	}

	cfg, err = Resolve(Flags{Given: map[string]bool{"whole-source": true}, WholeSource: true})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ScanDir() != cfg.Source {
		t.Errorf("ScanDir() = %q, want whole source %q", cfg.ScanDir(), cfg.Source)
	}

	if _, err := Resolve(Flags{Given: map[string]bool{"subfolder": true, "whole-source": true}, Subfolder: "2026-01", WholeSource: true}); err == nil {
		t.Error("want error when --whole-source is combined with --subfolder")
	}
}

func TestSubfolderMustBeASingleFolderName(t *testing.T) {
	tmp := setup(t)
	src := filepath.Join(tmp, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"a/b", `a\b`, "..", "."} {
		cfg, err := Resolve(Flags{Given: map[string]bool{"source": true, "subfolder": true}, Source: src, Subfolder: bad})
		if err != nil {
			t.Fatal(err)
		}
		if err := Validate(cfg); err == nil || !strings.Contains(err.Error(), "sub-folder") {
			t.Errorf("subfolder %q: want a sub-folder error, got %v", bad, err)
		}
	}
}
