package resolver

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const maxIndexBytes = 4 << 20

type HTTPStatusError struct {
	StatusCode int
	URL        string
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("site index returned HTTP %d", e.StatusCode)
}

// Manifest is one package entry in the curated site index.
type Manifest struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Version     string   `json:"version"`
	URL         string   `json:"url"`
	SHA256      string   `json:"sha256,omitempty"`
	Bin         string   `json:"bin,omitempty"`
	Bins        []string `json:"bins,omitempty"`
	Homepage    string   `json:"homepage,omitempty"`
}

func (m Manifest) BinNames() []string {
	seen := make(map[string]bool)
	var out []string
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		key := strings.ToLower(value)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, value)
	}
	add(m.Bin)
	for _, bin := range m.Bins {
		add(bin)
	}
	return out
}

type Index struct {
	Schema   int                 `json:"schema"`
	Packages map[string]Manifest `json:"packages"`
}

// FetchIndex downloads and parses the curated site index.
func FetchIndex(ctx context.Context, client *http.Client, siteURL string) (*Index, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, siteURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build site index request: %w", err)
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch site index: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, &HTTPStatusError{StatusCode: resp.StatusCode, URL: siteURL}
	}

	limited := io.LimitReader(resp.Body, maxIndexBytes+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read site index: %w", err)
	}
	if len(data) > maxIndexBytes {
		return nil, fmt.Errorf("site index is larger than %d bytes", maxIndexBytes)
	}

	index := &Index{Packages: map[string]Manifest{}}
	if err := json.Unmarshal(data, index); err != nil {
		return nil, fmt.Errorf("parse site index: %w", err)
	}
	if index.Packages == nil {
		index.Packages = map[string]Manifest{}
	}
	return index, nil
}

func (i *Index) Lookup(name string) (string, Manifest, bool, error) {
	if i == nil || i.Packages == nil {
		return "", Manifest{}, false, nil
	}
	key := strings.ToLower(name)
	if manifest, ok := i.Packages[key]; ok {
		return key, manifest, true, nil
	}
	var foundKey string
	var found Manifest
	count := 0
	for candidate, manifest := range i.Packages {
		if strings.EqualFold(candidate, name) || strings.EqualFold(manifest.Name, name) {
			foundKey = candidate
			found = manifest
			count++
		}
	}
	if count > 1 {
		return "", Manifest{}, false, fmt.Errorf("site index contains multiple case-insensitive matches for %q", name)
	}
	if count == 1 {
		return foundKey, found, true, nil
	}
	return "", Manifest{}, false, nil
}

func validateManifest(key string, manifest Manifest) error {
	if strings.TrimSpace(manifest.URL) == "" {
		return fmt.Errorf("package %q has no download URL", key)
	}
	u, err := url.Parse(manifest.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("package %q has invalid download URL", key)
	}
	if manifest.SHA256 != "" && !isHexSHA256(manifest.SHA256) {
		return fmt.Errorf("package %q has invalid sha256", key)
	}
	return nil
}

func isHexSHA256(value string) bool {
	if len(value) != 64 {
		return false
	}
	for _, r := range value {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}
