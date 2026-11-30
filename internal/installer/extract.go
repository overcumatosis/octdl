package installer

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/overcumatosis/octdl/internal/resolver"
)

const (
	maxExtractedBytes = int64(4 << 30)
	maxExtractedFiles = 20000
)

func Extract(ctx context.Context, archivePath, destDir, assetName string, kind resolver.AssetKind) error {
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return fmt.Errorf("create install directory: %w", err)
	}
	switch kind {
	case resolver.AssetZip:
		return extractZip(ctx, archivePath, destDir)
	case resolver.AssetExe:
		return copyExe(archivePath, destDir, assetName)
	default:
		return fmt.Errorf("unsupported asset type %q", kind)
	}
}

func extractZip(ctx context.Context, archivePath, destDir string) error {
	reader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip: %w", err)
	}
	defer reader.Close()

	root, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}
	var total int64
	files := 0
	for _, file := range reader.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		clean, err := safeArchivePath(file.Name)
		if err != nil {
			return err
		}
		target := filepath.Join(root, clean)
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("create directory %s: %w", clean, err)
			}
			continue
		}
		if file.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("zip contains a symbolic link: %s", file.Name)
		}
		files++
		if files > maxExtractedFiles {
			return fmt.Errorf("zip contains more than %d files", maxExtractedFiles)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("create directory for %s: %w", clean, err)
		}
		src, err := file.Open()
		if err != nil {
			return fmt.Errorf("open %s: %w", clean, err)
		}
		dst, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			src.Close()
			return fmt.Errorf("create %s: %w", clean, err)
		}
		remaining := maxExtractedBytes - total
		if remaining <= 0 {
			dst.Close()
			src.Close()
			return fmt.Errorf("zip expands beyond %d bytes", maxExtractedBytes)
		}
		written, copyErr := io.Copy(dst, io.LimitReader(src, remaining+1))
		total += written
		closeErr := dst.Close()
		src.Close()
		if copyErr != nil {
			return fmt.Errorf("extract %s: %w", clean, copyErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close %s: %w", clean, closeErr)
		}
		if total > maxExtractedBytes {
			return fmt.Errorf("zip expands beyond %d bytes", maxExtractedBytes)
		}
	}
	return nil
}

func safeArchivePath(name string) (string, error) {
	name = strings.ReplaceAll(name, "\\", "/")
	clean := path.Clean(name)
	if clean == "." || clean == "" {
		return "", fmt.Errorf("empty archive entry")
	}
	if path.IsAbs(clean) || strings.HasPrefix(clean, "../") || clean == ".." {
		return "", fmt.Errorf("unsafe archive path %q", name)
	}
	if strings.Contains(clean, ":") {
		return "", fmt.Errorf("unsafe archive path %q", name)
	}
	return filepath.FromSlash(clean), nil
}

func copyExe(src, destDir, assetName string) error {
	name := resolver.SafeName(filepath.Base(assetName))
	if !strings.EqualFold(filepath.Ext(name), ".exe") {
		name = "app.exe"
	}
	dstPath := filepath.Join(destDir, name)
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// DiscoverBins finds executable files inside an extracted package. When the
// manifest names binaries explicitly, those are required and returned as-is.
func DiscoverBins(root string, manifestBins []string) ([]string, error) {
	if len(manifestBins) > 0 {
		var out []string
		for _, want := range manifestBins {
			found, err := findBin(root, want)
			if err != nil {
				return nil, err
			}
			out = append(out, found)
		}
		return dedupeBins(out), nil
	}

	var candidates []string
	err := filepath.WalkDir(root, func(current string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".exe") {
			return nil
		}
		if !isLikelyBinary(entry.Name()) {
			return nil
		}
		rel, err := filepath.Rel(root, current)
		if err != nil {
			return err
		}
		candidates = append(candidates, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(candidates) == 0 {
		return nil, fmt.Errorf("no .exe binaries found in package")
	}
	sort.Slice(candidates, func(i, j int) bool {
		di, dj := strings.Count(candidates[i], string(os.PathSeparator)), strings.Count(candidates[j], string(os.PathSeparator))
		if di != dj {
			return di < dj
		}
		if len(candidates[i]) != len(candidates[j]) {
			return len(candidates[i]) < len(candidates[j])
		}
		return strings.ToLower(candidates[i]) < strings.ToLower(candidates[j])
	})
	return dedupeBins(candidates), nil
}

func findBin(root, want string) (string, error) {
	normalized := filepath.FromSlash(strings.TrimSpace(want))
	if normalized == "" {
		return "", fmt.Errorf("empty binary name in manifest")
	}
	candidate := filepath.Join(root, normalized)
	if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
		return normalized, nil
	}
	base := strings.ToLower(filepath.Base(normalized))
	var matches []string
	err := filepath.WalkDir(root, func(current string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if strings.EqualFold(entry.Name(), base) {
			rel, err := filepath.Rel(root, current)
			if err != nil {
				return err
			}
			matches = append(matches, rel)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		return "", fmt.Errorf("binary %q named in manifest was not found", want)
	}
	sort.Slice(matches, func(i, j int) bool {
		return strings.Count(matches[i], string(os.PathSeparator)) < strings.Count(matches[j], string(os.PathSeparator))
	})
	return matches[0], nil
}

func isLikelyBinary(name string) bool {
	lower := strings.ToLower(name)
	for _, bad := range []string{"unins", "uninstall", "updater", "update", "crash", "setup", "install"} {
		if strings.Contains(lower, bad) {
			return false
		}
	}
	return true
}

func dedupeBins(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		key := strings.ToLower(filepath.Base(value))
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	return out
}
