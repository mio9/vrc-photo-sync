// Package googlephotos uploads local photo files to a Google Photos library.
//
// Two-step flow (see https://developers.google.com/photos/library/guides/upload-media):
//  1. POST /v1/uploads with the raw bytes → returns an upload token.
//  2. POST /v1/mediaItems:batchCreate with the token(s) → creates the media items.
package googlephotos

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"mio9/vrc-photo-sync/internal/images"
)

// Endpoints are package vars so tests can swap in a local server.
var (
	TokenURL       = "https://oauth2.googleapis.com/token"
	UploadURL      = "https://photoslibrary.googleapis.com/v1/uploads"
	BatchCreateURL = "https://photoslibrary.googleapis.com/v1/mediaItems:batchCreate"
)

// Client carries the Google Photos API credentials and the access token cache.
type Client struct {
	clientID     string
	clientSecret string
	refreshToken string
	http         *http.Client

	mu          sync.Mutex
	cachedToken string
	expiry      time.Time
}

func NewClient(clientID, clientSecret, refreshToken string) *Client {
	return &Client{
		clientID:     clientID,
		clientSecret: clientSecret,
		refreshToken: refreshToken,
		http:         &http.Client{Timeout: 60 * time.Second},
	}
}

// Failure is one failed file's upload.
type Failure struct {
	Path string
	Err  error
}

// itemRef pairs an uploaded token with the file it came from.
type itemRef struct {
	path     string
	fileName string
	token    string
}

// Upload uploads a single file: bytes → batchCreate.
func (c *Client) Upload(ctx context.Context, f images.ImageFile) error {
	tok, err := c.uploadBytes(ctx, f)
	if err != nil {
		return err
	}
	refs := []itemRef{{f.Path, filepath.Base(f.Path), tok}}
	if fails := c.batchCreate(ctx, refs); len(fails) > 0 {
		return fails[0].Err
	}
	return nil
}

// UploadBatch uploads files, bytes in parallel (bounded by concurrency),
// then batchCreates in serial batches of up to 50 (the API allows only
// serial batchCreate calls per user).
func (c *Client) UploadBatch(ctx context.Context, files []images.ImageFile, concurrency int) []Failure {
	type outcome struct {
		i        int
		token    string
		fileName string
		err      error
	}
	results := make(chan outcome, len(files))

	sem := make(chan struct{}, max(concurrency, 1))
	var wg sync.WaitGroup
	for i, f := range files {
		wg.Add(1)
		go func(i int, f images.ImageFile) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			tok, err := c.uploadBytes(ctx, f)
			results <- outcome{i, tok, filepath.Base(f.Path), err}
		}(i, f)
	}
	wg.Wait()
	close(results)

	ordered := make([]outcome, len(files))
	for r := range results {
		ordered[r.i] = r
	}

	var refs []itemRef
	var failures []Failure
	for i, r := range ordered {
		if r.err != nil {
			failures = append(failures, Failure{files[i].Path, r.err})
			continue
		}
		refs = append(refs, itemRef{files[i].Path, r.fileName, r.token})
	}
	for start := 0; start < len(refs); start += 50 {
		end := min(start+50, len(refs))
		failures = append(failures, c.batchCreate(ctx, refs[start:end])...)
	}
	return failures
}

type mediaItem struct {
	ID string `json:"id"`
}

type newMediaItem struct {
	SimpleMediaItem struct {
		FileName    string `json:"fileName"`
		UploadToken string `json:"uploadToken"`
	} `json:"simpleMediaItem"`
}

type batchCreateResponse struct {
	Results []struct {
		UploadToken string `json:"uploadToken"`
		Status      struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"status"`
		MediaItem *mediaItem `json:"mediaItem"`
	} `json:"newMediaItemResults"`
}

func (c *Client) batchCreate(ctx context.Context, refs []itemRef) []Failure {
	items := make([]newMediaItem, 0, len(refs))
	for _, r := range refs {
		var m newMediaItem
		m.SimpleMediaItem.FileName = r.fileName
		m.SimpleMediaItem.UploadToken = r.token
		items = append(items, m)
	}
	body, err := json.Marshal(map[string]any{"newMediaItems": items})
	if err != nil {
		return []Failure{{Path: refs[0].path, Err: err}}
	}

	resp, err := c.postJSON(ctx, BatchCreateURL, body)
	if err != nil {
		return []Failure{{Path: refs[0].path, Err: err}}
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return []Failure{{Path: refs[0].path, Err: err}}
	}
	// 200 = all created; 207 = partial success. Anything else is a hard failure.
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusMultiStatus {
		return []Failure{{Path: refs[0].path, Err: fmt.Errorf("batchCreate: %s (%s)", resp.Status, strings.TrimSpace(string(respBody)))}}
	}
	var parsed batchCreateResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return []Failure{{Path: refs[0].path, Err: fmt.Errorf("batchCreate: cannot parse response: %w", err)}}
	}
	failures := []Failure{}
	for i, r := range parsed.Results {
		if i >= len(refs) {
			break
		}
		if r.MediaItem == nil || r.MediaItem.ID == "" {
			msg := r.Status.Message
			if msg == "" {
				msg = "no media item returned"
			}
			failures = append(failures, Failure{Path: refs[i].path, Err: fmt.Errorf("batchCreate: %s", msg)})
		}
	}
	return failures
}

func (c *Client) uploadBytes(ctx context.Context, f images.ImageFile) (string, error) {
	// Read once; the body is needed for both the initial attempt and the 401 retry.
	raw, err := os.ReadFile(f.Path)
	if err != nil {
		return "", err
	}
	resp, err := c.postUpload(ctx, UploadURL, raw, mimeType(f.Path))
	if err != nil {
		return "", err
	}

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	resp.Body.Close()
	if err != nil {
		return "", err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		c.invalidateToken()
		resp, err = c.postUpload(ctx, UploadURL, raw, mimeType(f.Path))
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		respBody, err = io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return "", err
		}
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("upload: %s (%s)", resp.Status, strings.TrimSpace(string(respBody)))
	}
	return strings.TrimSpace(string(respBody)), nil
}

func (c *Client) postUpload(ctx context.Context, url string, raw []byte, mime string) (*http.Response, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("oauth: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("X-Goog-Upload-Protocol", "raw")
	req.Header.Set("X-Goog-Upload-Content-Type", mime)
	return c.http.Do(req)
}

func (c *Client) postJSON(ctx context.Context, url string, body []byte) (*http.Response, error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return nil, fmt.Errorf("oauth: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Upload-Protocol", "raw")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized {
		c.invalidateToken()
		resp.Body.Close()
		token, err = c.accessToken(ctx)
		if err != nil {
			return nil, fmt.Errorf("oauth: %w", err)
		}
		req2, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req2.Header.Set("Authorization", "Bearer "+token)
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("X-Goog-Upload-Protocol", "raw")
		return c.http.Do(req2)
	}
	return resp, nil
}

// accessToken returns a valid, non-expired access token, refreshing when needed.
func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cachedToken != "" && time.Now().Before(c.expiry) {
		return c.cachedToken, nil
	}
	return c.refreshAccessToken(ctx)
}

func (c *Client) refreshAccessToken(ctx context.Context) (string, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {c.refreshToken},
		"client_id":     {c.clientID},
		"client_secret": {c.clientSecret},
	}
	req, err := http.NewRequestWithContext(ctx, "POST", TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("oauth: %s (%s)", resp.Status, strings.TrimSpace(string(body)))
	}
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", fmt.Errorf("oauth: no access token in response")
	}
	// Refresh a minute early; a 60s safety net around expiry.
	c.cachedToken = out.AccessToken
	c.expiry = time.Now().Add(time.Duration(out.ExpiresIn-60) * time.Second)
	return c.cachedToken, nil
}

func (c *Client) invalidateToken() {
	c.mu.Lock()
	c.cachedToken = ""
	c.expiry = time.Time{}
	c.mu.Unlock()
}

func mimeType(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".heic", ".heif":
		return "image/heic"
	case ".bmp":
		return "image/bmp"
	case ".tiff", ".tif":
		return "image/tiff"
	case ".avif":
		return "image/avif"
	case ".ico":
		return "image/x-icon"
	}
	return "application/octet-stream"
}
