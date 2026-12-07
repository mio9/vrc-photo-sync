package ui

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"mio9/vrc-photo-sync/internal/config"

	"github.com/go-gui-org/go-gui/gui"
)

func TestSyncScopeOptions(t *testing.T) {
	src := t.TempDir()
	mkdir(t, src, "2000-01", "2000-02", ".hidden", "misc stuff") // never this year
	if err := os.WriteFile(filepath.Join(src, "loose.png"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	opts, def := syncScopeOptions(src)
	if last := opts[len(opts)-1]; last.Value != scopeAll {
		t.Fatalf("whole source must be the last option, never the default: %q", last.Value)
	}
	if got := values(opts[:len(opts)-1]); !slices.Equal(got, []string{"misc stuff", "2000-02", "2000-01"}) {
		t.Fatalf("want newest-first folders without hidden ones, got %v", got)
	}
	if def != "misc stuff" {
		t.Fatalf("no folder for this month, so want the newest one, got %q", def)
	}

	mkdir(t, src, config.MonthDir())
	if _, def := syncScopeOptions(src); def != config.MonthDir() {
		t.Fatalf("want this month preselected, got %q", def)
	}

	if opts, def := syncScopeOptions(filepath.Join(src, "missing")); def != scopeAll || len(opts) != 1 {
		t.Fatalf("unreadable source leaves only the whole-source choice, got %v / %q", values(opts), def)
	}
}

func mkdir(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.Mkdir(filepath.Join(dir, n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func values(opts []gui.SelectOption) []string {
	out := make([]string, 0, len(opts))
	for _, o := range opts {
		out = append(out, o.Value)
	}
	return out
}
