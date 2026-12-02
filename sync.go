package main

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type ImageFile struct {
	Path     string
	Size     int64
	Mtime    time.Time
	Checksum string // sha1, hex encoding
}

var imageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true,
	".gif": true, ".heic": true, ".heif": true, ".bmp": true,
}

func isImage(path string) bool {
	return imageExtensions[strings.ToLower(filepath.Ext(path))]
}

// collectImages walks dir recursively and returns every image file with a
// sha1 checksum. Unreadable files are skipped (and reported on stderr) so the
// rest of the sync can proceed.
func collectImages(dir string) ([]ImageFile, error) {
	var files []ImageFile
	var problems []error

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
			return nil
		}
		if d.IsDir() {
			if d.Name() != "." && d.Name() != ".." && strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !isImage(path) || strings.HasPrefix(d.Name(), ".") {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
			return nil
		}
		sum, err := sha1File(path)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
			return nil
		}
		files = append(files, ImageFile{Path: path, Size: info.Size(), Mtime: info.ModTime(), Checksum: sum})
		return nil
	})
	if err != nil {
		return nil, err
	}

	if len(problems) > 0 {
		fmt.Fprintf(os.Stderr, "warning: skipped %d file(s) that could not be read\n", len(problems))
		for _, p := range problems {
			fmt.Fprintf(os.Stderr, "  %v\n", p)
		}
	}
	return files, nil
}

func sha1File(path string) (string, error) {
	fh, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer fh.Close()

	// pi-lens-ignore: go-weak-hash (Immich's checksum protocol mandates SHA1)
	h := sha1.New()
	if _, err := io.Copy(h, fh); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// syncFiles uploads files to Immich with at most concurrency in flight.
// It returns one fileError per failed upload.
func syncFiles(client *client, files []ImageFile, concurrency int) []fileError {
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var failures []fileError
	done := 0

	for _, f := range files {
		wg.Add(1)
		go func(f ImageFile) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			err := client.upload(f)
			mu.Lock()
			done++
			if err != nil {
				failures = append(failures, fileError{f.Path, err})
			}
			progress := done
			mu.Unlock()
			if progress%200 == 0 {
				fmt.Printf("  ... %d/%d\n", progress, len(files))
			}
		}(f)
	}
	wg.Wait()
	return failures
}

type fileError struct {
	path string
	err  error
}
