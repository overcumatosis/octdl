package resolver

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

type AssetKind string

const (
	AssetZip AssetKind = "zip"
	AssetExe AssetKind = "exe"
)

type SelectedAsset struct {
	Asset
	Kind AssetKind
}

func SelectAsset(release *Release, repoName string) (SelectedAsset, error) {
	if release == nil || len(release.Assets) == 0 {
		return SelectedAsset{}, fmt.Errorf("release %q has no downloadable assets", releaseTag(release))
	}

	type candidate struct {
		asset SelectedAsset
		score int
	}
	var candidates []candidate
	for _, asset := range release.Assets {
		score, ok := scoreAsset(asset.Name, repoName)
		if !ok {
			continue
		}
		kind := AssetKind(strings.TrimPrefix(strings.ToLower(filepath.Ext(asset.Name)), "."))
		if kind != AssetZip && kind != AssetExe {
			continue
		}
		candidates = append(candidates, candidate{
			asset: SelectedAsset{Asset: asset, Kind: kind},
			score: score,
		})
	}
	if len(candidates) == 0 {
		var names []string
		for _, asset := range release.Assets {
			names = append(names, asset.Name)
		}
		return SelectedAsset{}, fmt.Errorf("no Windows .zip or .exe asset found in %q (assets: %s)", release.TagName, strings.Join(names, ", "))
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		if len(candidates[i].asset.Name) != len(candidates[j].asset.Name) {
			return len(candidates[i].asset.Name) < len(candidates[j].asset.Name)
		}
		return strings.ToLower(candidates[i].asset.Name) < strings.ToLower(candidates[j].asset.Name)
	})
	return candidates[0].asset, nil
}

func releaseTag(release *Release) string {
	if release == nil {
		return ""
	}
	return release.TagName
}

func scoreAsset(name, repoName string) (int, bool) {
	lower := strings.ToLower(strings.TrimSpace(name))
	if lower == "" {
		return 0, false
	}
	ext := strings.ToLower(filepath.Ext(lower))
	if ext != ".zip" && ext != ".exe" {
		return 0, false
	}
	for _, bad := range []string{
		".sha256", ".sha512", ".sig", ".asc", ".pem", ".pdb",
		"checksums", "sha256sums", "sha256sum", "source", "sources",
		"linux", "darwin", "macos", "osx", "freebsd", "android",
		"arm64", "aarch64", "armv7", "armhf", "mips", "riscv",
		"386", "i386", "i686", "unins", "installer", "setup",
		"debug", "symbols",
	} {
		if strings.Contains(lower, bad) {
			return 0, false
		}
	}

	score := 0
	switch ext {
	case ".zip":
		score += 50
	case ".exe":
		score += 40
	}
	for _, token := range []string{"win64", "windows", "win"} {
		if strings.Contains(lower, token) {
			score += 20
			break
		}
	}
	for _, token := range []string{"x86_64", "x64", "amd64"} {
		if strings.Contains(lower, token) {
			score += 15
			break
		}
	}
	if strings.Contains(lower, "portable") {
		score += 5
	}
	if repoName != "" && strings.Contains(lower, strings.ToLower(repoName)) {
		score += 20
	}
	return score, true
}

// FindChecksumAsset locates a sidecar or a checksums file for the selected asset.
func FindChecksumAsset(assets []Asset, selectedName string) *Asset {
	exact := []string{
		selectedName + ".sha256",
		selectedName + ".sha256.txt",
	}
	for _, want := range exact {
		for i := range assets {
			if strings.EqualFold(assets[i].Name, want) {
				return &assets[i]
			}
		}
	}
	generic := map[string]bool{
		"checksums.txt": true, "checksums.sha256": true,
		"sha256sums.txt": true, "sha256sums": true,
		"sha256sum.txt": true, "sha256sum": true,
		"sha256.txt": true, "sha256sums.sha256": true,
	}
	for i := range assets {
		if generic[strings.ToLower(assets[i].Name)] {
			return &assets[i]
		}
	}
	return nil
}
