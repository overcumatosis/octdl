package installer

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/overcumatosis/octdl/internal/env"
	"github.com/overcumatosis/octdl/internal/resolver"
	"github.com/overcumatosis/octdl/internal/state"
)

type Installer struct {
	Paths      state.Paths
	Resolver   *resolver.Resolver
	HTTP       *http.Client
	Out        io.Writer
	Token      string
	EnsurePath func() error
}

type Options struct {
	Force    bool
	NoPath   bool
	Progress bool
	Bins     []string
}

func New(paths state.Paths, r *resolver.Resolver, out io.Writer) *Installer {
	if out == nil {
		out = os.Stdout
	}
	inst := &Installer{
		Paths:    paths,
		Resolver: r,
		HTTP:     r.HTTP,
		Out:      out,
		Token:    r.GitHub.Token,
	}
	inst.EnsurePath = func() error { return env.EnsureUserPath(paths.Shims) }
	return inst
}

func (i *Installer) Install(ctx context.Context, target string, opts Options) (*state.Package, error) {
	lock, err := state.Acquire(i.Paths)
	if err != nil {
		return nil, err
	}
	defer lock.Release()

	db, err := state.LoadInstalled(i.Paths.State)
	if err != nil {
		return nil, err
	}
	resolved, err := i.Resolver.Resolve(ctx, target)
	if err != nil {
		return nil, err
	}
	pkg, err := i.installResolvedLocked(ctx, resolved, opts, &db)
	if err != nil {
		return nil, err
	}
	if err := state.SaveInstalled(i.Paths.State, db); err != nil {
		return nil, err
	}
	if !opts.NoPath {
		i.ensurePath()
	}
	return pkg, nil
}

func (i *Installer) Update(ctx context.Context, name string, all, force, noPath bool) error {
	lock, err := state.Acquire(i.Paths)
	if err != nil {
		return err
	}
	defer lock.Release()

	db, err := state.LoadInstalled(i.Paths.State)
	if err != nil {
		return err
	}
	var packages []state.Package
	if all {
		packages = db.Sorted()
	} else {
		pkg, ok := db.Lookup(name)
		if !ok {
			return fmt.Errorf("package %q is not installed", name)
		}
		packages = []state.Package{pkg}
	}
	if len(packages) == 0 {
		fmt.Fprintln(i.Out, "No packages installed.")
		return nil
	}

	var failures []string
	updated := 0
	for _, pkg := range packages {
		resolved, err := i.Resolver.ResolvePackage(ctx, pkg)
		if err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", pkg.Name, err))
			continue
		}
		if !force && !resolver.NeedsUpdate(resolved.Version, pkg.Version) {
			fmt.Fprintf(i.Out, "%s %s is up to date\n", pkg.Name, pkg.Version)
			continue
		}
		fmt.Fprintf(i.Out, "Updating %s: %s -> %s\n", pkg.Name, pkg.Version, resolved.Version)
		pkgOpts := Options{Force: true, NoPath: true, Progress: true}
		if _, err := i.installResolvedLocked(ctx, resolved, pkgOpts, &db); err != nil {
			failures = append(failures, fmt.Sprintf("%s: %v", pkg.Name, err))
			continue
		}
		if err := state.SaveInstalled(i.Paths.State, db); err != nil {
			failures = append(failures, fmt.Sprintf("%s: save state: %v", pkg.Name, err))
			continue
		}
		updated++
	}
	if !noPath && updated > 0 {
		i.ensurePath()
	}
	if len(failures) > 0 {
		return fmt.Errorf("%d package(s) failed: %s", len(failures), strings.Join(failures, "; "))
	}
	return nil
}

func (i *Installer) Uninstall(name string) error {
	lock, err := state.Acquire(i.Paths)
	if err != nil {
		return err
	}
	defer lock.Release()

	db, err := state.LoadInstalled(i.Paths.State)
	if err != nil {
		return err
	}
	pkg, ok := db.Lookup(name)
	if !ok {
		return fmt.Errorf("package %q is not installed", name)
	}
	pkgKey := strings.ToLower(resolver.SafeName(pkg.Name))
	pkgDir := i.Paths.AppDir(pkgKey)
	_ = RemoveJunction(filepath.Join(pkgDir, "current"))
	if err := os.RemoveAll(pkgDir); err != nil {
		return fmt.Errorf("remove %s (close any running programs first): %w", pkgDir, err)
	}
	for _, shim := range pkg.Shims {
		if err := os.Remove(filepath.Join(i.Paths.Shims, shim)); err != nil && !os.IsNotExist(err) {
			fmt.Fprintf(i.Out, "warning: could not remove shim %s: %v\n", shim, err)
		}
	}
	db.Remove(pkg.Name)
	if err := state.SaveInstalled(i.Paths.State, db); err != nil {
		return err
	}
	fmt.Fprintf(i.Out, "Uninstalled %s %s\n", pkg.Name, pkg.Version)
	return nil
}

func (i *Installer) installResolvedLocked(ctx context.Context, resolved *resolver.Resolved, opts Options, db *state.Installed) (*state.Package, error) {
	pkgName := resolver.SafeName(resolved.Name)
	if pkgName == "" {
		return nil, fmt.Errorf("package has an empty name")
	}
	existing, existed := db.Lookup(pkgName)
	if existed {
		pkgName = existing.Name
	}
	pkgKey := strings.ToLower(pkgName)
	version := resolver.SafeVersion(resolved.Version)
	if strings.TrimSpace(resolved.Version) == "" {
		return nil, fmt.Errorf("package %s has no usable version", pkgName)
	}
	if existed && existing.Version == resolved.Version && !opts.Force {
		fmt.Fprintf(i.Out, "%s %s is already installed\n", pkgName, resolved.Version)
		return &existing, nil
	}

	fmt.Fprintf(i.Out, "Installing %s %s from %s\n", pkgName, resolved.Version, resolved.Source.String())

	expectedSHA := resolved.SHA256
	if expectedSHA == "" && resolved.ChecksumURL != "" {
		hash, found, err := FetchChecksum(ctx, i.HTTP, resolved.ChecksumURL, resolved.AssetName)
		switch {
		case err != nil:
			fmt.Fprintf(i.Out, "warning: could not read checksum: %v\n", err)
		case found:
			expectedSHA = hash
		default:
			fmt.Fprintf(i.Out, "warning: no checksum found for %s\n", resolved.AssetName)
		}
	}
	download, err := Download(ctx, i.HTTP, DownloadOptions{
		URL:         resolved.URL,
		DestDir:     i.Paths.Cache,
		AssetName:   resolved.AssetName,
		ExpectedSHA: expectedSHA,
		Token:       i.Token,
		Progress:    opts.Progress,
		Out:         i.Out,
	})
	if err != nil {
		return nil, err
	}

	pkgDir := i.Paths.AppDir(pkgKey)
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		return nil, err
	}
	staging, err := os.MkdirTemp(pkgDir, ".staging-")
	if err != nil {
		return nil, fmt.Errorf("create staging directory: %w", err)
	}
	defer os.RemoveAll(staging)

	if err := Extract(ctx, download.Path, staging, resolved.AssetName, resolved.Kind); err != nil {
		return nil, err
	}
	verified, err := VerifyExtractedChecksums(staging)
	if err != nil {
		return nil, err
	}
	if verified > 0 {
		fmt.Fprintf(i.Out, "Verified %d embedded SHA256 checksum(s)\n", verified)
	} else if expectedSHA == "" {
		fmt.Fprintf(i.Out, "warning: installing %s without a SHA256 checksum\n", resolved.AssetName)
	}
	manifestBins := resolved.Bins
	if len(opts.Bins) > 0 {
		manifestBins = opts.Bins
	} else if resolved.Kind == resolver.AssetExe {
		// The standalone executable may have been sanitized while copying;
		// discover its actual name instead of trusting the remote asset name.
		manifestBins = nil
	}
	bins, err := DiscoverBins(staging, manifestBins)
	if err != nil {
		return nil, err
	}
	if len(bins) == 0 {
		return nil, fmt.Errorf("package contains no executable binaries")
	}

	finalDir := filepath.Join(pkgDir, version)
	if _, err := os.Stat(finalDir); err == nil {
		if err := os.RemoveAll(finalDir); err != nil {
			return nil, fmt.Errorf("remove existing version (close any running programs first): %w", err)
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	if err := os.Rename(staging, finalDir); err != nil {
		return nil, fmt.Errorf("activate version: %w", err)
	}

	current := filepath.Join(pkgDir, "current")
	if err := CreateJunction(current, finalDir); err != nil {
		fmt.Fprintf(i.Out, "warning: could not create current junction: %v\n", err)
	}

	shims, err := WriteShims(i.Paths.Shims, pkgKey, finalDir, bins, db.ShimOwners(), opts.Force)
	if err != nil {
		_ = RemoveJunction(current)
		_ = os.RemoveAll(finalDir)
		return nil, err
	}

	newShims := make(map[string]bool, len(shims))
	for _, shim := range shims {
		newShims[strings.ToLower(shim)] = true
	}
	for _, oldShim := range existing.Shims {
		if !newShims[strings.ToLower(oldShim)] {
			_ = os.Remove(filepath.Join(i.Paths.Shims, oldShim))
		}
	}

	pkg := state.Package{
		Name:        pkgName,
		Source:      resolved.Source,
		Version:     resolved.Version,
		Tag:         resolved.Tag,
		Asset:       resolved.AssetName,
		URL:         resolved.URL,
		Bins:        bins,
		Shims:       shims,
		InstalledAt: time.Now().UTC(),
	}
	db.Put(pkg)

	if existed && existing.Version != "" && existing.Version != resolved.Version {
		oldDir := filepath.Join(pkgDir, resolver.SafeVersion(existing.Version))
		if oldDir != finalDir {
			if err := os.RemoveAll(oldDir); err != nil {
				fmt.Fprintf(i.Out, "warning: could not remove old version %s: %v\n", existing.Version, err)
			}
		}
	}

	fmt.Fprintf(i.Out, "Installed %s %s\n", pkgName, resolved.Version)
	for _, shim := range shims {
		fmt.Fprintf(i.Out, "  shim: %s\n", filepath.Join(i.Paths.Shims, shim))
	}
	return &pkg, nil
}

func (i *Installer) ensurePath() {
	if i.EnsurePath == nil {
		return
	}
	if err := i.EnsurePath(); err != nil {
		fmt.Fprintf(i.Out, "warning: could not update user PATH: %v\n", err)
	}
}
