package selfinstall

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallCopiesExecutableWithoutTouchingPath(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "octdl")
	var out bytes.Buffer
	status, err := Install(&out, Options{Dir: dir, NoPath: true})
	if err != nil {
		t.Fatal(err)
	}
	if !status.Installed || status.Dir != dir {
		t.Fatalf("unexpected status: %+v", status)
	}
	target := filepath.Join(dir, exeName)
	info, err := os.Stat(target)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Fatal("copied executable is empty")
	}
	if !strings.Contains(out.String(), "Copied octdl.exe to") {
		t.Fatalf("unexpected output:\n%s", out.String())
	}
}

func TestInstallRefreshesCopy(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "octdl")
	if _, err := Install(io.Discard, Options{Dir: dir, NoPath: true}); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, exeName)
	first, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := Install(io.Discard, Options{Dir: dir, NoPath: true}); err != nil {
		t.Fatal(err)
	}
	second, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("refreshed copy differs from the original")
	}
	backups, _ := filepath.Glob(filepath.Join(dir, exeName+".old-*"))
	if len(backups) != 0 {
		t.Fatalf("stale backups left behind: %v", backups)
	}
	if _, err := os.Stat(target + ".new"); !os.IsNotExist(err) {
		t.Fatal("temporary .new file was not cleaned up")
	}
}

func TestUninstallRemovesFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "octdl")
	if _, err := Install(io.Discard, Options{Dir: dir, NoPath: true}); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(io.Discard, Options{Dir: dir}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("install folder still exists")
	}
}

func TestResolveDirRejectsProgramFiles(t *testing.T) {
	programFiles := os.Getenv("ProgramFiles")
	if programFiles == "" {
		t.Skip("ProgramFiles is not set")
	}
	if _, err := resolveDir(filepath.Join(programFiles, "octdl")); err == nil {
		t.Fatal("expected Program Files to be rejected")
	}
}

func TestResolveDirDefault(t *testing.T) {
	dir, err := resolveDir("")
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(dir)
	if !strings.Contains(lower, "programs") || !strings.HasSuffix(lower, "octdl") {
		t.Fatalf("unexpected default dir: %s", dir)
	}
	if !filepath.IsAbs(dir) {
		t.Fatalf("default dir is not absolute: %s", dir)
	}
}

func TestInspectCustomDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "octdl")
	if _, err := Install(io.Discard, Options{Dir: dir, NoPath: true}); err != nil {
		t.Fatal(err)
	}
	status, err := Inspect(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !status.Installed {
		t.Fatal("expected the custom install to be detected")
	}
	if status.Dir != filepath.Clean(dir) {
		t.Fatalf("Dir = %q, want %q", status.Dir, filepath.Clean(dir))
	}
	if status.RunningThere {
		t.Fatal("the test process does not run from the custom install")
	}
}

func TestSamePath(t *testing.T) {
	if !samePath(`C:\A\octdl.exe`, `c:\a\OCTDL.EXE`) {
		t.Fatal("expected case-insensitive match")
	}
	if samePath(`C:\A\octdl.exe`, `C:\B\octdl.exe`) {
		t.Fatal("unexpected match")
	}
}

func TestIsInside(t *testing.T) {
	if !isInside(`C:\A\b\octdl.exe`, `C:\A\b`) {
		t.Fatal("expected file to be inside directory")
	}
	if isInside(`C:\A\b`, `C:\A\b`) {
		t.Fatal("directory is not inside itself")
	}
	if isInside(`C:\Ab\octdl.exe`, `C:\A\b`) {
		t.Fatal("prefix match must respect path separators")
	}
}
