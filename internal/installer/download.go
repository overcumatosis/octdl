package installer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/overcumatosis/octdl/internal/resolver"
	"github.com/overcumatosis/octdl/internal/ui"
)

const maxDownloadBytes = int64(4 << 30)

var ErrChecksumMismatch = errors.New("checksum mismatch")

type DownloadHTTPError struct {
	URL    string
	Status int
}

func (e *DownloadHTTPError) Error() string {
	return fmt.Sprintf("download %s: HTTP %d", e.URL, e.Status)
}

type DownloadOptions struct {
	URL         string
	DestDir     string
	AssetName   string
	ExpectedSHA string
	Token       string
	Progress    bool
	Out         io.Writer
}

type DownloadResult struct {
	Path   string
	SHA256 string
}

func Download(ctx context.Context, client *http.Client, opts DownloadOptions) (*DownloadResult, error) {
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		result, err := downloadOnce(ctx, client, opts)
		if err == nil {
			return result, nil
		}
		lastErr = err
		if ctx.Err() != nil || !retryableDownloadError(err) {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt+1) * 300 * time.Millisecond):
		}
	}
	return nil, lastErr
}

func downloadOnce(ctx context.Context, client *http.Client, opts DownloadOptions) (*DownloadResult, error) {
	if strings.TrimSpace(opts.URL) == "" {
		return nil, fmt.Errorf("empty download URL")
	}
	if err := os.MkdirAll(opts.DestDir, 0o755); err != nil {
		return nil, fmt.Errorf("create cache directory: %w", err)
	}
	name := resolver.SafeName(filepath.Base(opts.AssetName))
	if name == "package" || name == "" {
		name = "download.bin"
	}
	finalPath := filepath.Join(opts.DestDir, name)
	partPath := finalPath + ".part"

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, opts.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", resolver.UserAgent)
	if opts.Token != "" && isGitHubURL(opts.URL) {
		req.Header.Set("Authorization", "Bearer "+opts.Token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", opts.URL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, &DownloadHTTPError{URL: opts.URL, Status: resp.StatusCode}
	}

	out, err := os.OpenFile(partPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("create download file: %w", err)
	}
	success := false
	defer func() {
		_ = out.Close()
		if !success {
			_ = os.Remove(partPath)
		}
	}()

	total := resp.ContentLength
	progress := ui.NewProgress(opts.Out, total)
	if !opts.Progress {
		progress = nil
	}
	hash := sha256.New()
	writer := io.MultiWriter(out, hash)
	if progress != nil {
		writer = io.MultiWriter(out, hash, progressWriter{progress: progress})
	}

	limited := io.LimitReader(resp.Body, maxDownloadBytes+1)
	written, err := io.Copy(writer, limited)
	if err != nil {
		return nil, fmt.Errorf("write download: %w", err)
	}
	if written > maxDownloadBytes {
		return nil, fmt.Errorf("download exceeds the %s limit", ui.FormatBytes(maxDownloadBytes))
	}
	if progress != nil {
		progress.Done()
	}
	if err := out.Close(); err != nil {
		return nil, fmt.Errorf("close download: %w", err)
	}

	actual := hex.EncodeToString(hash.Sum(nil))
	if expected := strings.ToLower(strings.TrimSpace(opts.ExpectedSHA)); expected != "" && actual != expected {
		return nil, fmt.Errorf("%w for %s: expected %s, got %s", ErrChecksumMismatch, name, expected, actual)
	}

	if err := os.Remove(finalPath); err != nil && !os.IsNotExist(err) {
		return nil, fmt.Errorf("replace cached download: %w", err)
	}
	if err := os.Rename(partPath, finalPath); err != nil {
		return nil, fmt.Errorf("finish download: %w", err)
	}
	success = true
	return &DownloadResult{Path: finalPath, SHA256: actual}, nil
}

func retryableDownloadError(err error) bool {
	if errors.Is(err, ErrChecksumMismatch) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var httpErr *DownloadHTTPError
	if errors.As(err, &httpErr) {
		return httpErr.Status >= 500 || httpErr.Status == 408 || httpErr.Status == 429 || httpErr.Status == 618
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return true
	}
	return errors.Is(err, io.ErrUnexpectedEOF)
}

type progressWriter struct {
	progress *ui.Progress
}

func (w progressWriter) Write(p []byte) (int, error) {
	w.progress.Add(int64(len(p)))
	return len(p), nil
}

func isGitHubURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "github.com" || strings.HasSuffix(host, ".github.com") || host == "api.github.com" || strings.HasSuffix(host, ".githubusercontent.com")
}
