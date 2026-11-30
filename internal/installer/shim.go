package installer

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/overcumatosis/octdl/internal/resolver"
)

type shimSpec struct {
	name    string
	path    string
	content string
}

// WriteShims creates .cmd launchers for the package binaries. Existing shims
// owned by another package are refused unless force is true.
func WriteShims(shimsDir, pkgKey, versionDir string, bins []string, owners map[string]string, force bool) ([]string, error) {
	if err := os.MkdirAll(shimsDir, 0o755); err != nil {
		return nil, fmt.Errorf("create shims directory: %w", err)
	}
	specs := make([]shimSpec, 0, len(bins))
	for _, bin := range bins {
		base := filepath.Base(bin)
		name := strings.TrimSuffix(base, filepath.Ext(base))
		name = resolver.SafeName(name)
		shimName := name + ".cmd"
		shimKey := strings.ToLower(shimName)
		if owner, ok := owners[shimKey]; ok && owner != strings.ToLower(pkgKey) && !force {
			return nil, fmt.Errorf("shim %s is already owned by package %s", shimName, owner)
		}
		shimPath := filepath.Join(shimsDir, shimName)
		if _, err := os.Stat(shimPath); err == nil {
			if _, known := owners[shimKey]; !known && !force {
				return nil, fmt.Errorf("shim %s already exists but is not managed by octdl (use --force to replace)", shimName)
			}
		} else if !os.IsNotExist(err) {
			return nil, err
		}

		target := filepath.Join(versionDir, bin)
		rel, err := filepath.Rel(shimsDir, target)
		if err != nil {
			return nil, err
		}
		rel = strings.ReplaceAll(rel, "%", "%%")
		content := "@echo off\r\n" +
			"\"%~dp0" + rel + "\" %*\r\n" +
			"exit /b %ERRORLEVEL%\r\n"
		specs = append(specs, shimSpec{name: shimName, path: shimPath, content: content})
	}

	var created []string
	for _, spec := range specs {
		if err := os.WriteFile(spec.path, []byte(spec.content), 0o644); err != nil {
			for _, name := range created {
				_ = os.Remove(filepath.Join(shimsDir, name))
			}
			return nil, fmt.Errorf("write shim %s: %w", spec.name, err)
		}
		created = append(created, spec.name)
	}
	return created, nil
}
