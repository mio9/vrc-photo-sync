package immich

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mio9/vrc-screenshot-sync/internal/images"
)

type Client struct {
	baseURL string
	apiKey  string
	http    *http.Client
}

func NewClient(baseURL, apiKey string) *Client {
	return &Client{
		baseURL: baseURL,
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 5 * time.Minute},
	}
}

type checkItem struct {
	ID       string `json:"id"`
	Checksum string `json:"checksum"`
}

type checkRequest struct {
	Assets []checkItem `json:"assets"`
}

type checkResult struct {
	ID      string `json:"id"`
	Action  string `json:"action"`
	Reason  string `json:"reason,omitempty"`
	AssetID string `json:"assetId,omitempty"`
}

type checkResponse struct {
	Results []checkResult `json:"results"`
}

func (c *Client) do(req *http.Request) (*http.Response, error) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	return c.http.Do(req)
}

// BulkUploadCheck returns the set of file paths whose content already exists
// in Immich (identified by checksum).
func (c *Client) BulkUploadCheck(files []images.ImageFile) (map[string]bool, error) {
	duplicates := make(map[string]bool)
	const batchSize = 500

	for start := 0; start < len(files); start += batchSize {
		end := start + batchSize
		if end > len(files) {
			end = len(files)
		}

		req := checkRequest{Assets: make([]checkItem, 0, end-start)}
		for _, f := range files[start:end] {
			req.Assets = append(req.Assets, checkItem{ID: f.Path, Checksum: f.Checksum})
		}
		body, err := json.Marshal(req)
		if err != nil {
			return nil, err
		}

		httpReq, err := http.NewRequest(http.MethodPost, c.baseURL+"/assets/bulk-upload-check", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		httpReq.Header.Set("Content-Type", "application/json")

		resp, err := c.do(httpReq)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode != http.StatusOK {
			data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			return nil, fmt.Errorf("bulk upload check failed: %s: %s", resp.Status, strings.TrimSpace(string(data)))
		}
		var result checkResponse
		decodeErr := json.NewDecoder(resp.Body).Decode(&result)
		resp.Body.Close()
		if decodeErr != nil {
			return nil, fmt.Errorf("bulk upload check response: %w", decodeErr)
		}
		for _, r := range result.Results {
			if r.Action == "reject" {
				duplicates[r.ID] = true
			}
		}
	}
	return duplicates, nil
}

func (c *Client) Upload(f images.ImageFile) error {
	fh, err := os.Open(f.Path)
	if err != nil {
		return err
	}
	defer fh.Close()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	ts := f.Mtime.Format(time.RFC3339Nano)
	if err := mw.WriteField("fileCreatedAt", ts); err != nil {
		return err
	}
	if err := mw.WriteField("fileModifiedAt", ts); err != nil {
		return err
	}
	if err := mw.WriteField("isFavorite", "false"); err != nil {
		return err
	}
	part, err := mw.CreateFormFile("assetData", filepath.Base(f.Path))
	if err != nil {
		return err
	}
	if _, err := io.Copy(part, fh); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}

	req, err := http.NewRequest(http.MethodPost, c.baseURL+"/assets", &body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("x-immich-checksum", f.Checksum)

	resp, err := c.do(req)
	if err != nil {
		return err
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()

	if resp.StatusCode == http.StatusCreated || resp.StatusCode == http.StatusOK {
		return nil
	}
	return fmt.Errorf("%s: %s", resp.Status, strings.TrimSpace(string(data)))
}
