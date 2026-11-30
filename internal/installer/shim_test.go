package installer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWriteShims(t *testing.T) {
	root := t.TempDir()
	shimsDir := filepath.Join(root, "shims")
	versionDir := filepath.Join(root, "apps", "ghostframe", "1.0.0")
	if err := os.MkdirAll(versionDir, 0o755); err != nil {
		t.Fatal(err)
	}
	created, err := WriteShims(shimsDir, "ghostframe", versionDir, []string{"bin\\GhostFrame.exe"}, map[string]string{}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(created) != 1 || created[0] != "GhostFrame.cmd" {
		t.Fatalf("created = %v", created)
	}
	data, err := os.ReadFile(filepath.Join(shimsDir, "GhostFrame.cmd"))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, `%~dp0..\apps\ghostframe\1.0.0\bin\GhostFrame.exe`) {
		t.Fatalf("unexpected shim content:\n%s", content)
	}
	if !strings.Contains(content, `%*`) || !strings.Contains(content, `exit /b %ERRORLEVEL%`) {
		t.Fatalf("shim does not forward arguments/exit code:\n%s", content)
	}
}

func TestWriteShimsCollision(t *testing.T) {
	root := t.TempDir()
	shimsDir := filepath.Join(root, "shims")
	versionDir := filepath.Join(root, "apps", "ghostframe", "1.0.0")
	owners := map[string]string{"ghostframe.cmd": "other"}
	if _, err := WriteShims(shimsDir, "ghostframe", versionDir, []string{"GhostFrame.exe"}, owners, false); err == nil {
		t.Fatal("expected shim collision error")
	}
	if _, err := WriteShims(shimsDir, "ghostframe", versionDir, []string{"GhostFrame.exe"}, owners, true); err != nil {
		t.Fatal(err)
	}
}

func TestWriteShimsRefusesUnmanagedFile(t *testing.T) {
	root := t.TempDir()
	shimsDir := filepath.Join(root, "shims")
	if err := os.MkdirAll(shimsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(shimsDir, "GhostFrame.cmd"), []byte("manual"), 0o644); err != nil {
		t.Fatal(err)
	}
	versionDir := filepath.Join(root, "apps", "ghostframe", "1.0.0")
	if _, err := WriteShims(shimsDir, "ghostframe", versionDir, []string{"GhostFrame.exe"}, map[string]string{}, false); err == nil {
		t.Fatal("expected unmanaged shim error")
	}
}
