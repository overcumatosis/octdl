package installer

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/overcumatosis/octdl/internal/resolver"
)

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, content := range files {
		file, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestExtractAndDiscoverBins(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "pkg.zip")
	if err := os.WriteFile(archive, makeZip(t, map[string]string{
		"readme.txt":          "hello",
		"GhostFrame.exe":      "MZfake",
		"tools/helper.exe":    "MZhelper",
		"tools/uninstall.exe": "MZuninstall",
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "out")
	if err := Extract(context.Background(), archive, dest, "pkg.zip", resolver.AssetZip); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "GhostFrame.exe")); err != nil {
		t.Fatal(err)
	}
	bins, err := DiscoverBins(dest, []string{"GhostFrame.exe"})
	if err != nil {
		t.Fatal(err)
	}
	if len(bins) != 1 || bins[0] != "GhostFrame.exe" {
		t.Fatalf("bins = %v", bins)
	}
	all, err := DiscoverBins(dest, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("discovered %v, want 2 non-uninstaller exes", all)
	}
}

func TestExtractRejectsZipSlip(t *testing.T) {
	root := t.TempDir()
	archive := filepath.Join(root, "evil.zip")
	if err := os.WriteFile(archive, makeZip(t, map[string]string{
		"../evil.txt": "bad",
	}), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "out")
	if err := Extract(context.Background(), archive, dest, "evil.zip", resolver.AssetZip); err == nil {
		t.Fatal("expected zip slip to be rejected")
	}
	if _, err := os.Stat(filepath.Join(root, "evil.txt")); !os.IsNotExist(err) {
		t.Fatal("zip slip wrote outside destination")
	}
}

func TestDiscoverBinsRequiresManifestBinary(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "other.exe"), []byte("MZ"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := DiscoverBins(root, []string{"missing.exe"}); err == nil {
		t.Fatal("expected missing binary error")
	}
}
