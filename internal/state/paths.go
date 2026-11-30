package state

import (
	"fmt"
	"os"
	"path/filepath"
)

// Paths describes the on-disk layout of an octdl installation.
type Paths struct {
	Home   string
	Apps   string
	Shims  string
	Cache  string
	Config string
	State  string
}

// DefaultPaths resolves the octdl home directory. OCTDL_HOME overrides the
// default for tests and portable installations.
func DefaultPaths() (Paths, error) {
	if override := os.Getenv("OCTDL_HOME"); override != "" {
		abs, err := filepath.Abs(override)
		if err != nil {
			return Paths{}, err
		}
		return pathsFor(abs), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return Paths{}, fmt.Errorf("determine user home directory: %w", err)
	}
	return pathsFor(filepath.Join(home, ".octdl")), nil
}

func pathsFor(home string) Paths {
	return Paths{
		Home:   home,
		Apps:   filepath.Join(home, "apps"),
		Shims:  filepath.Join(home, "shims"),
		Cache:  filepath.Join(home, "cache"),
		Config: filepath.Join(home, "config.json"),
		State:  filepath.Join(home, "installed.json"),
	}
}

// Ensure creates the directory structure used by octdl.
func (p Paths) Ensure() error {
	for _, dir := range []string{p.Home, p.Apps, p.Shims, p.Cache} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}
	}
	return nil
}

// AppDir returns the per-package application directory.
func (p Paths) AppDir(pkg string) string {
	return filepath.Join(p.Apps, pkg)
}
