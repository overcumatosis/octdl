package installer

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseChecksum(t *testing.T) {
	hash := strings.Repeat("a", 64)
	tests := []struct {
		name string
		data string
		file string
		ok   bool
	}{
		{"sidecar", hash + "  GhostFrame.exe\r\n", "GhostFrame.exe", true},
		{"star", hash + " *GhostFrame.exe\n", "GhostFrame.exe", true},
		{"openssl", "SHA256 (GhostFrame.exe) = " + hash + "\n", "GhostFrame.exe", true},
		{"single", hash + "\n", "GhostFrame.exe", true},
		{"checksums", strings.Repeat("b", 64) + "  other.exe\n" + hash + "  GhostFrame.exe\n", "GhostFrame.exe", true},
		{"missing", strings.Repeat("b", 64) + "  other.exe\n", "GhostFrame.exe", false},
		{"garbage", "not a checksum\n", "GhostFrame.exe", false},
	}
	for _, test := range tests {
		got, ok := ParseChecksum([]byte(test.data), test.file)
		if ok != test.ok {
			t.Errorf("%s: ok=%v want %v (hash=%q)", test.name, ok, test.ok, got)
		}
		if ok && got != hash {
			t.Errorf("%s: hash=%q", test.name, got)
		}
	}
}

func TestVerifyExtractedChecksums(t *testing.T) {
	root := t.TempDir()
	data := []byte("MZfake")
	if err := os.WriteFile(filepath.Join(root, "app.exe"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if err := os.WriteFile(filepath.Join(root, "app.exe.sha256"), []byte(hex.EncodeToString(sum[:])+"  app.exe\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	checked, err := VerifyExtractedChecksums(root)
	if err != nil {
		t.Fatal(err)
	}
	if checked != 1 {
		t.Fatalf("checked = %d", checked)
	}
	if err := os.WriteFile(filepath.Join(root, "app.exe"), []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := VerifyExtractedChecksums(root); err == nil {
		t.Fatal("expected mismatch")
	}
}
