package installer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/overcumatosis/octdl/internal/resolver"
	"github.com/overcumatosis/octdl/internal/state"
)

func TestInstallAndUninstallFromSite(t *testing.T) {
	zipData := makeZip(t, map[string]string{
		"GhostFrame.exe": "MZfake",
		"readme.txt":     "hello",
	})
	sum := sha256.Sum256(zipData)
	hash := hex.EncodeToString(sum[:])
	version := &atomic.Value{}
	version.Store("1.0.0")

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			_ = json.NewEncoder(w).Encode(resolver.Index{
				Schema: 1,
				Packages: map[string]resolver.Manifest{
					"ghostframe": {
						Name:        "GhostFrame",
						Version:     version.Load().(string),
						URL:         "http://" + r.Host + "/GhostFrame.zip",
						SHA256:      hash,
						Bin:         "GhostFrame.exe",
						Description: "test package",
					},
				},
			})
		case "/GhostFrame.zip":
			w.Header().Set("Content-Type", "application/zip")
			_, _ = w.Write(zipData)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	home := t.TempDir()
	t.Setenv("OCTDL_HOME", home)
	paths, err := state.DefaultPaths()
	if err != nil {
		t.Fatal(err)
	}
	if err := paths.Ensure(); err != nil {
		t.Fatal(err)
	}

	cfg := state.DefaultConfig()
	cfg.SiteURL = server.URL + "/index.json"
	r := resolver.NewWithClient(cfg, server.Client(), server.URL, "")
	inst := New(paths, r, io.Discard)
	inst.EnsurePath = func() error { return nil }

	pkg, err := inst.Install(context.Background(), "ghostframe", Options{NoPath: true, Progress: false})
	if err != nil {
		t.Fatal(err)
	}
	if pkg.Name != "GhostFrame" || pkg.Version != "1.0.0" || pkg.Source.Type != "site" {
		t.Fatalf("unexpected package: %+v", pkg)
	}
	exe := filepath.Join(paths.Apps, "ghostframe", "1.0.0", "GhostFrame.exe")
	if _, err := os.Stat(exe); err != nil {
		t.Fatal(err)
	}
	shim := filepath.Join(paths.Shims, "GhostFrame.cmd")
	if _, err := os.Stat(shim); err != nil {
		t.Fatal(err)
	}
	current := filepath.Join(paths.Apps, "ghostframe", "current")
	if _, err := os.Lstat(current); err != nil {
		t.Fatalf("current junction missing: %v", err)
	}

	db, err := state.LoadInstalled(paths.State)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := db.Lookup("ghostframe"); !ok {
		t.Fatal("installed state missing package")
	}

	version.Store("2.0.0")
	if err := inst.Update(context.Background(), "GhostFrame", false, false, true); err != nil {
		t.Fatal(err)
	}
	db, err = state.LoadInstalled(paths.State)
	if err != nil {
		t.Fatal(err)
	}
	updated, ok := db.Lookup("GhostFrame")
	if !ok || updated.Version != "2.0.0" {
		t.Fatalf("update did not change version: %+v ok=%v", updated, ok)
	}
	if _, err := os.Stat(filepath.Join(paths.Apps, "ghostframe", "2.0.0", "GhostFrame.exe")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(paths.Apps, "ghostframe", "1.0.0")); !os.IsNotExist(err) {
		t.Fatal("old version directory was not removed")
	}

	if err := inst.Uninstall("GhostFrame"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(shim); !os.IsNotExist(err) {
		t.Fatal("shim was not removed")
	}
	if _, err := os.Stat(filepath.Join(paths.Apps, "ghostframe")); !os.IsNotExist(err) {
		t.Fatal("package directory was not removed")
	}
	db, err = state.LoadInstalled(paths.State)
	if err != nil {
		t.Fatal(err)
	}
	if len(db.Packages) != 0 {
		t.Fatalf("state still contains %d package(s)", len(db.Packages))
	}
}
