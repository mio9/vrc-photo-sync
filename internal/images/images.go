package images

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type ImageFile struct {
	Path     string
	Size     int64
	Mtime    time.Time
	Checksum string // sha1, hex encoding
}

// Failure is one failed file's upload.
type Failure struct {
	Path string
	Err  error
}

var imageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true,
	".gif": true, ".heic": true, ".heif": true, ".bmp": true,
}

func IsImage(path string) bool {
	return imageExtensions[strings.ToLower(filepath.Ext(path))]
}

// CollectImages walks dir, returning every image file with its sha1 checksum.
// Unreadable files are reported to onStatus; skipped if onStatus is nil.
func CollectImages(dir string, onStatus func(string)) ([]ImageFile, error) {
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
		if !IsImage(path) || strings.HasPrefix(d.Name(), ".") {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", path, err))
			return nil
		}
		sum, err := SHA1File(path)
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

	if len(problems) > 0 && onStatus != nil {
		onStatus(fmt.Sprintf("warning: skipped %d file(s) that could not be read", len(problems)))
		for _, p := range problems {
			onStatus("  " + p.Error())
		}
	}
	return files, nil
}

func SHA1File(path string) (string, error) {
	fh, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer fh.Close()

	// pi-lens-ignore: go-weak-hash, go.lang.security.audit.crypto.use_of_weak_crypto.use-of-sha1 -- Immich's checksum protocol mandates SHA1
	h := sha1.New()
	if _, err := io.Copy(h, fh); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
