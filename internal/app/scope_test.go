package app

import (
	"path/filepath"
	"testing"

	"mio9/vrc-photo-sync/internal/config"
)

func TestInScope(t *testing.T) {
	src := filepath.Join(t.TempDir(), "Pictures", "VRChat")
	scoped := config.Config{Source: src, Subfolder: "2026-12"}
	in := filepath.Join(src, "2026-12", "photo.png")
	if !InScope(scoped, in) {
		t.Errorf("want %s in scope", in)
	}
	for _, out := range []string{
		filepath.Join(src, "2026-11", "photo.png"), // other month
		filepath.Join(src, "photo.png"),            // loose file in the source root
		filepath.Join(src, "2026-12x", "photo.png"),
	} {
		if InScope(scoped, out) {
			t.Errorf("want %s out of scope", out)
		}
	}
	if !InScope(config.Config{Source: src, WholeSource: true}, filepath.Join(src, "2020-01", "a.png")) {
		t.Error("whole source should match everything under the source")
	}
	// Default scope is the current month.
	if got, want := InScope(config.Config{Source: src}, filepath.Join(src, config.MonthDir(), "a.png")), true; got != want {
		t.Errorf("current month in scope = %v, want %v", got, want)
	}
}
