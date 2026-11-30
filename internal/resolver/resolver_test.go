package resolver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/overcumatosis/octdl/internal/state"
)

func TestFetchIndexCaseInsensitive(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"schema":1,"packages":{"GhostFrame":{"name":"GhostFrame","version":"1.0.0","url":"https://example.test/gf.zip","bin":"GhostFrame.exe"}}}`))
	}))
	defer server.Close()

	client := &http.Client{Timeout: time.Second}
	index, err := FetchIndex(context.Background(), client, server.URL)
	if err != nil {
		t.Fatal(err)
	}
	key, manifest, found, err := index.Lookup("ghostframe")
	if err != nil || !found {
		t.Fatalf("lookup: key=%q found=%v err=%v", key, found, err)
	}
	if key != "GhostFrame" || manifest.Version != "1.0.0" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
}

func TestResolveSite(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/index.json" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(Index{
			Schema: 1,
			Packages: map[string]Manifest{
				"ghostframe": {
					Name:    "GhostFrame",
					Version: "3.0.0.0",
					URL:     serverURL(r) + "/GhostFrame-3.0.0.0.zip",
					Bin:     "GhostFrame.exe",
				},
			},
		})
	}))
	defer server.Close()

	cfg := state.DefaultConfig()
	cfg.SiteURL = server.URL + "/index.json"
	r := NewWithClient(cfg, server.Client(), server.URL, "")
	resolved, err := r.Resolve(context.Background(), "ghostframe")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Source.Type != "site" || resolved.Version != "3.0.0.0" || resolved.Kind != AssetZip {
		t.Fatalf("unexpected resolution: %+v", resolved)
	}
	if resolved.Bin != "GhostFrame.exe" {
		t.Fatalf("bin = %q", resolved.Bin)
	}
}

func TestResolveFallbackToGitHub(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			http.NotFound(w, r)
		case "/repos/overcumatosis/GhostFrame/releases/latest":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "3.0.0.0",
				Assets: []Asset{
					{Name: "GhostFrame.exe", Size: 100, BrowserDownloadURL: serverURL(r) + "/GhostFrame.exe"},
					{Name: "GhostFrame.exe.sha256", Size: 80, BrowserDownloadURL: serverURL(r) + "/GhostFrame.exe.sha256"},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := state.DefaultConfig()
	cfg.SiteURL = server.URL + "/index.json"
	r := NewWithClient(cfg, server.Client(), server.URL, "")
	resolved, err := r.Resolve(context.Background(), "GhostFrame")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Source.Type != "github" || resolved.Source.Owner != "overcumatosis" || resolved.AssetName != "GhostFrame.exe" {
		t.Fatalf("unexpected resolution: %+v", resolved)
	}
	if resolved.ChecksumURL == "" {
		t.Fatal("expected checksum URL from sidecar asset")
	}
}

func TestExplicitGitHubBypassesSite(t *testing.T) {
	siteHits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			siteHits++
			http.NotFound(w, r)
		case "/repos/overcumatosis/GhostFrame/releases/latest":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "1.0.0",
				Assets:  []Asset{{Name: "GhostFrame.exe", BrowserDownloadURL: serverURL(r) + "/GhostFrame.exe"}},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := state.DefaultConfig()
	cfg.SiteURL = server.URL + "/index.json"
	r := NewWithClient(cfg, server.Client(), server.URL, "")
	if _, err := r.Resolve(context.Background(), "overcumatosis/GhostFrame"); err != nil {
		t.Fatal(err)
	}
	if siteHits != 0 {
		t.Fatalf("site was queried %d time(s) for an explicit repo", siteHits)
	}
}

func serverURL(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}
