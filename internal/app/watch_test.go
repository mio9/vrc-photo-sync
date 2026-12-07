package app

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The watcher must not hash a photo VRChat is still writing: a truncated file
// would be uploaded and logged as a success. waitSettled's "never stopped
// growing" branch costs settleTries*settleWait (60 s), so it is not covered
// here.
func TestWaitSettledWaitsForTheWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	chunk := make([]byte, 4096)
	const chunks = 4
	go func() {
		for range chunks {
			f.Write(chunk)
			time.Sleep(120 * time.Millisecond)
		}
		f.Close()
	}()

	info, err := waitSettled(path)
	if err != nil {
		t.Fatalf("want the file to settle, got %v", err)
	}
	if got, want := info.Size(), int64(chunks*len(chunk)); got != want {
		t.Fatalf("want the fully written size %d, got %d — half-written photo", want, got)
	}
}

func TestWaitSettledRejectsEmptyAndMissing(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.png")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := waitSettled(path); err == nil || err.Error() != "file is empty" {
		t.Fatalf("want a 0-byte photo rejected, got %v", err)
	}

	if _, err := waitSettled(filepath.Join(t.TempDir(), "gone.png")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("want os.ErrNotExist for a file deleted mid-write, got %v", err)
	}
}
