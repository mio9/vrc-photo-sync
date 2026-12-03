package googlephotos

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mio9/vrc-photo-sync/internal/images"
)

func swapEndpoints(t *testing.T, srv *httptest.Server) {
	t.Helper()
	oldToken, oldUpload, oldBatch := TokenURL, UploadURL, BatchCreateURL
	TokenURL = srv.URL + "/token"
	UploadURL = srv.URL + "/v1/uploads"
	BatchCreateURL = srv.URL + "/v1/mediaItems:batchCreate"
	t.Cleanup(func() { TokenURL, UploadURL, BatchCreateURL = oldToken, oldUpload, oldBatch })
}

func newTempImage(t *testing.T, name string) (images.ImageFile, string) {
	t.Helper()
	tmp := t.TempDir()
	path := filepath.Join(tmp, name)
	if err := os.WriteFile(path, []byte("fake-image-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	return images.ImageFile{Path: path}, tmp
}

func handler(t *testing.T, batchStatus int, batchBody string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"access_token":"tok","expires_in":3600,"scope":"photoslibrary.appendonly","token_type":"Bearer"}`)
		case "/v1/uploads":
			w.Header().Set("Content-Type", "text/plain")
			fmt.Fprint(w, "upload-token-123")
		case "/v1/mediaItems:batchCreate":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(batchStatus)
			fmt.Fprint(w, batchBody)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
}

func TestUploadHappyPath(t *testing.T) {
	srv := handler(t, 200, `{"newMediaItemResults":[{"uploadToken":"upload-token-123","status":{"message":"Success"},"mediaItem":{"id":"media-xyz"}}]}`)
	defer srv.Close()
	swapEndpoints(t, srv)

	file, _ := newTempImage(t, "photo.jpg")
	client := NewClient("id", "secret", "token")

	if err := client.Upload(context.Background(), file); err != nil {
		t.Fatalf("Upload returned error: %v", err)
	}
}

func TestUploadFailsOnBatchCreateError(t *testing.T) {
	srv := handler(t, 500, `{"status":{"code":"INTERNAL","message":"boom"}}`)
	defer srv.Close()
	swapEndpoints(t, srv)

	file, _ := newTempImage(t, "photo.jpg")
	client := NewClient("id", "secret", "token")

	err := client.Upload(context.Background(), file)
	if err == nil {
		t.Fatal("expected an error from the failed batchCreate")
	}
	if !strings.Contains(err.Error(), "500") {
		t.Errorf("error %q should mention the status", err)
	}
}

func TestUploadBatchReportsPartialFailure(t *testing.T) {
	srv := handler(t, 207, `{"newMediaItemResults":[{"uploadToken":"upload-token-123","status":{"message":"Success"},"mediaItem":{"id":"media-1"}},{"uploadToken":"upload-token-123","status":{"code":14,"message":"Quota exceeded"}}]}`)
	defer srv.Close()
	swapEndpoints(t, srv)

	f1, _ := newTempImage(t, "a.jpg")
	_, tmp := newTempImage(t, "b.jpg")
	// second file shares the same server, so use one token for both
	f2 := images.ImageFile{Path: filepath.Join(tmp, "b.jpg")}

	client := NewClient("id", "secret", "token")
	failures := client.UploadBatch(context.Background(), []images.ImageFile{f1, f2}, 4)
	if len(failures) != 1 {
		t.Fatalf("expected 1 failure, got %d (%v)", len(failures), failures)
	}
	if failures[0].Path != f2.Path {
		t.Errorf("failure path = %q, want %q", failures[0].Path, f2.Path)
	}
	if !strings.Contains(failures[0].Err.Error(), "Quota exceeded") {
		t.Errorf("error %q should mention the reason", failures[0].Err)
	}
}
