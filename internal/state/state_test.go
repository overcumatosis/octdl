package state

import (
	"path/filepath"
	"testing"
)

func TestConfigDefaultsAndRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	cfg, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SiteURL != DefaultSiteURL || len(cfg.DefaultOwners) != 1 || cfg.DefaultOwners[0] != "overcumatosis" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	cfg.SiteURL = "https://example.test/index.json"
	cfg.DefaultOwners = []string{"alice", "bob", "alice"}
	if err := SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.SiteURL != cfg.SiteURL || len(loaded.DefaultOwners) != 2 {
		t.Fatalf("round trip failed: %+v", loaded)
	}
}

func TestConfigRejectsInvalidSiteURL(t *testing.T) {
	cfg := DefaultConfig()
	cfg.SiteURL = "not a url"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected validation error")
	}
}

func TestInstalledCaseInsensitive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "installed.json")
	db := NewInstalled()
	db.Put(Package{Name: "GhostFrame", Version: "1.0.0", Shims: []string{"GhostFrame.cmd"}})
	if _, ok := db.Lookup("ghostframe"); !ok {
		t.Fatal("case-insensitive lookup failed")
	}
	if err := SaveInstalled(path, db); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadInstalled(path)
	if err != nil {
		t.Fatal(err)
	}
	pkg, ok := loaded.Lookup("GHOSTFRAME")
	if !ok || pkg.Version != "1.0.0" {
		t.Fatalf("unexpected package: %+v ok=%v", pkg, ok)
	}
	owners := loaded.ShimOwners()
	if owners["ghostframe.cmd"] != "ghostframe" {
		t.Fatalf("owners = %+v", owners)
	}
}
