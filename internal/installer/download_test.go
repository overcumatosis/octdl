package installer

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestDownloadRetriesTransientHTTPError(t *testing.T) {
	var attempts int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			http.Error(w, "temporary", http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()

	result, err := Download(context.Background(), server.Client(), DownloadOptions{
		URL:       server.URL + "/file.bin",
		DestDir:   t.TempDir(),
		AssetName: "file.bin",
		Progress:  false,
		Out:       io.Discard,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.SHA256 == "" {
		t.Fatal("expected checksum")
	}
	if atomic.LoadInt32(&attempts) != 2 {
		t.Fatalf("attempts = %d, want 2", attempts)
	}
}

func TestDownloadDoesNotRetryChecksumMismatch(t *testing.T) {
	var attempts int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&attempts, 1)
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()

	_, err := Download(context.Background(), server.Client(), DownloadOptions{
		URL:         server.URL + "/file.bin",
		DestDir:     t.TempDir(),
		AssetName:   "file.bin",
		ExpectedSHA: "0000000000000000000000000000000000000000000000000000000000000000",
		Progress:    false,
		Out:         io.Discard,
	})
	if err == nil {
		t.Fatal("expected checksum error")
	}
	if atomic.LoadInt32(&attempts) != 1 {
		t.Fatalf("attempts = %d, want 1", attempts)
	}
}
