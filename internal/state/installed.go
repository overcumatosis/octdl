package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

const InstalledSchema = 1

// Source records where an installed package came from.
type Source struct {
	Type    string `json:"type"` // "site" or "github"
	Owner   string `json:"owner,omitempty"`
	Repo    string `json:"repo,omitempty"`
	SiteKey string `json:"site_key,omitempty"`
}

func (s Source) String() string {
	switch s.Type {
	case "github":
		return "github:" + s.Owner + "/" + s.Repo
	case "site":
		key := s.SiteKey
		if key == "" {
			key = "package"
		}
		return "site:" + key
	default:
		return s.Type
	}
}

// Package is one entry in installed.json.
type Package struct {
	Name        string    `json:"name"`
	Source      Source    `json:"source"`
	Version     string    `json:"version"`
	Tag         string    `json:"tag,omitempty"`
	Asset       string    `json:"asset,omitempty"`
	URL         string    `json:"url,omitempty"`
	Bins        []string  `json:"bins,omitempty"`
	Shims       []string  `json:"shims,omitempty"`
	InstalledAt time.Time `json:"installed_at"`
}

// Installed is the local package database.
type Installed struct {
	Schema   int                `json:"schema"`
	Packages map[string]Package `json:"packages"`
}

func NewInstalled() Installed {
	return Installed{Schema: InstalledSchema, Packages: map[string]Package{}}
}

func LoadInstalled(path string) (Installed, error) {
	db := NewInstalled()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return db, nil
		}
		return Installed{}, fmt.Errorf("read installed state: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return db, nil
	}
	if err := json.Unmarshal(data, &db); err != nil {
		return Installed{}, fmt.Errorf("parse installed state: %w", err)
	}
	if db.Schema == 0 {
		db.Schema = InstalledSchema
	}
	if db.Schema != InstalledSchema {
		return Installed{}, fmt.Errorf("unsupported installed.json schema %d", db.Schema)
	}
	if db.Packages == nil {
		db.Packages = map[string]Package{}
	}
	// Normalize keys so all lookups are case-insensitive.
	normalized := make(map[string]Package, len(db.Packages))
	for key, pkg := range db.Packages {
		if pkg.Name == "" {
			pkg.Name = key
		}
		normalized[strings.ToLower(pkg.Name)] = pkg
	}
	db.Packages = normalized
	return db, nil
}

func SaveInstalled(path string, db Installed) error {
	db.Schema = InstalledSchema
	if db.Packages == nil {
		db.Packages = map[string]Package{}
	}
	return WriteJSON(path, db)
}

func (db Installed) Lookup(name string) (Package, bool) {
	pkg, ok := db.Packages[strings.ToLower(name)]
	if ok {
		return pkg, true
	}
	for key, candidate := range db.Packages {
		if strings.EqualFold(key, name) || strings.EqualFold(candidate.Name, name) {
			return candidate, true
		}
	}
	return Package{}, false
}

func (db *Installed) Put(pkg Package) {
	if db.Packages == nil {
		db.Packages = map[string]Package{}
	}
	db.Packages[strings.ToLower(pkg.Name)] = pkg
}

func (db *Installed) Remove(name string) {
	key := strings.ToLower(name)
	delete(db.Packages, key)
	for candidate, pkg := range db.Packages {
		if strings.EqualFold(pkg.Name, name) {
			delete(db.Packages, candidate)
		}
	}
}

func (db Installed) Sorted() []Package {
	out := make([]Package, 0, len(db.Packages))
	for _, pkg := range db.Packages {
		out = append(out, pkg)
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

// ShimOwners maps lowercase shim filenames to owning package keys.
func (db Installed) ShimOwners() map[string]string {
	owners := make(map[string]string)
	for key, pkg := range db.Packages {
		for _, shim := range pkg.Shims {
			owners[strings.ToLower(shim)] = key
		}
	}
	return owners
}
