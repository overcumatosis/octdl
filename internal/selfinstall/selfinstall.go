// Package selfinstall moves octdl.exe out of the download folder into a stable
// per-user location and keeps the user PATH pointing at it.
package selfinstall

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/overcumatosis/octdl/internal/env"
	"github.com/overcumatosis/octdl/internal/state"
	"golang.org/x/sys/windows"
)

const exeName = "octdl.exe"

// Options controls where octdl installs itself.
type Options struct {
	// Dir overrides the default %LOCALAPPDATA%\Programs\octdl location.
	Dir string
	// ShimsDir is added to PATH as well so installed packages work right away.
	ShimsDir string
	// NoPath leaves the user PATH untouched.
	NoPath bool
}

// Status describes the current self-installation.
type Status struct {
	Executable   string
	Dir          string
	InstalledExe string
	Installed    bool
	DirInPath    bool
	ShimsDir     string
	ShimsInPath  bool
	RunningThere bool
}

// DefaultDir is %LOCALAPPDATA%\Programs\octdl.
func DefaultDir() (string, error) {
	base := strings.TrimSpace(os.Getenv("LOCALAPPDATA"))
	if base == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			return "", fmt.Errorf("locate the local application data folder: %w", err)
		}
		base = cache
	}
	return filepath.Join(base, "Programs", "octdl"), nil
}

// CurrentExecutable returns the absolute path of the running octdl.exe.
func CurrentExecutable() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate the running octdl.exe: %w", err)
	}
	if resolved, resolveErr := filepath.EvalSymlinks(exe); resolveErr == nil {
		exe = resolved
	}
	abs, err := filepath.Abs(exe)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// Install copies the running executable to the target directory and adds that
// directory to the user PATH.
func Install(out io.Writer, opts Options) (*Status, error) {
	exe, err := CurrentExecutable()
	if err != nil {
		return nil, err
	}
	dir, err := resolveDir(opts.Dir)
	if err != nil {
		return nil, err
	}
	target := filepath.Join(dir, exeName)

	if samePath(exe, target) {
		fmt.Fprintf(out, "octdl is already running from %s\n", dir)
	} else {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create %s: %w", dir, err)
		}
		cleanupStaleBackups(dir)
		if err := replaceSelf(exe, target); err != nil {
			return nil, err
		}
		fmt.Fprintf(out, "Copied octdl.exe to %s\n", target)
	}

	status := &Status{
		Executable:   exe,
		Dir:          dir,
		InstalledExe: target,
		Installed:    true,
		ShimsDir:     opts.ShimsDir,
		RunningThere: samePath(exe, target),
	}

	if opts.NoPath {
		status.DirInPath, _ = env.UserPathContains(dir)
		if opts.ShimsDir != "" {
			status.ShimsInPath, _ = env.UserPathContains(opts.ShimsDir)
		}
		return status, nil
	}

	if err := env.EnsureUserPath(dir); err != nil {
		return status, fmt.Errorf("octdl.exe is in %s, but the user PATH could not be updated: %w", dir, err)
	}
	status.DirInPath = true
	fmt.Fprintf(out, "Added to user PATH: %s\n", dir)

	if opts.ShimsDir != "" {
		if err := env.EnsureUserPath(opts.ShimsDir); err != nil {
			return status, fmt.Errorf("the octdl folder is on PATH, but the shims folder could not be added: %w", err)
		}
		status.ShimsInPath = true
		fmt.Fprintf(out, "Added to user PATH: %s\n", opts.ShimsDir)
	}

	fmt.Fprintln(out, "Open a new terminal and run: octdl version")
	return status, nil
}

// Uninstall removes octdl from the user PATH and deletes its folder.
func Uninstall(out io.Writer, opts Options) error {
	dir, err := resolveDir(opts.Dir)
	if err != nil {
		return err
	}
	exe, _ := CurrentExecutable()

	removed, pathErr := env.RemoveUserPath(dir)
	if pathErr != nil {
		fmt.Fprintf(out, "warning: could not update the user PATH: %v\n", pathErr)
	} else if removed {
		fmt.Fprintf(out, "Removed from user PATH: %s\n", dir)
	}

	if !isDirEmpty(dir) {
		// A running executable cannot be deleted, but it can be moved aside.
		if exe != "" && isInside(exe, dir) {
			moved := filepath.Join(os.TempDir(), fmt.Sprintf("octdl-uninstall-%d.exe", time.Now().UnixNano()))
			if moveErr := os.Rename(exe, moved); moveErr != nil {
				return fmt.Errorf("could not move the running octdl.exe aside: %w", moveErr)
			}
			scheduleDelete(moved)
		}
		if err := os.RemoveAll(dir); err != nil {
			return fmt.Errorf("remove %s: %w", dir, err)
		}
		fmt.Fprintf(out, "Removed %s\n", dir)
	} else {
		fmt.Fprintf(out, "octdl is not installed in %s\n", dir)
		fmt.Fprintln(out, "If you installed it elsewhere, run: octdl self uninstall --dir <folder>")
	}
	return nil
}

// Inspect reports the state of the current installation without changing it.
// When dir is empty the default location is inspected.
func Inspect(dir string) (*Status, error) {
	exe, err := CurrentExecutable()
	if err != nil {
		return nil, err
	}
	resolved, err := resolveDir(dir)
	if err != nil {
		return nil, err
	}
	status := &Status{
		Executable:   exe,
		Dir:          resolved,
		InstalledExe: filepath.Join(resolved, exeName),
		RunningThere: samePath(exe, filepath.Join(resolved, exeName)),
	}
	if info, statErr := os.Stat(status.InstalledExe); statErr == nil && !info.IsDir() {
		status.Installed = true
	}
	status.DirInPath, _ = env.UserPathContains(status.Dir)
	if paths, pathsErr := state.DefaultPaths(); pathsErr == nil {
		status.ShimsDir = paths.Shims
		status.ShimsInPath, _ = env.UserPathContains(paths.Shims)
	}
	return status, nil
}

func resolveDir(raw string) (string, error) {
	dir := strings.TrimSpace(raw)
	if dir == "" {
		var err error
		dir, err = DefaultDir()
		if err != nil {
			return "", err
		}
	}
	if strings.HasPrefix(dir, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, strings.TrimPrefix(strings.TrimPrefix(dir, "~"), `\`))
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", dir, err)
	}
	abs = filepath.Clean(abs)
	if err := checkUserWritable(abs); err != nil {
		return "", err
	}
	return abs, nil
}

// checkUserWritable refuses folders that normally require elevation. octdl is a
// zero-admin tool, so failing early is friendlier than a permission error deep
// inside the copy.
func checkUserWritable(dir string) error {
	protected := []string{
		os.Getenv("ProgramFiles"),
		os.Getenv("ProgramW6432"),
		os.Getenv("ProgramFiles(x86)"),
		os.Getenv("SystemRoot"),
		os.Getenv("windir"),
	}
	canonicalDir := canonical(dir)
	for _, folder := range protected {
		folder = canonical(folder)
		if folder == "" {
			continue
		}
		if canonicalDir == folder || strings.HasPrefix(canonicalDir, folder+string(os.PathSeparator)) {
			return fmt.Errorf("%s needs administrator rights; pick a folder inside your user profile instead", dir)
		}
	}
	return nil
}

func canonical(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if expanded, err := filepath.Abs(value); err == nil {
		value = expanded
	}
	return strings.ToLower(filepath.Clean(value))
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

func isInside(file, dir string) bool {
	file = canonical(file)
	dir = canonical(dir)
	return file != dir && strings.HasPrefix(file, dir+string(os.PathSeparator))
}

func isDirEmpty(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err != nil || len(entries) == 0
}

func replaceSelf(src, dst string) error {
	tmp := dst + ".new"
	_ = os.Remove(tmp)
	if err := copyFile(src, tmp); err != nil {
		return fmt.Errorf("copy octdl.exe: %w", err)
	}

	if _, err := os.Stat(dst); err == nil {
		backup := fmt.Sprintf("%s.old-%d", dst, time.Now().UnixNano())
		if err := os.Rename(dst, backup); err != nil {
			_ = os.Remove(tmp)
			return fmt.Errorf("replace %s: %w (close other octdl windows and try again)", dst, err)
		}
		if err := os.Rename(tmp, dst); err != nil {
			_ = os.Rename(backup, dst)
			_ = os.Remove(tmp)
			return fmt.Errorf("activate %s: %w", dst, err)
		}
		_ = os.Remove(backup)
		return nil
	} else if !os.IsNotExist(err) {
		_ = os.Remove(tmp)
		return err
	}

	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("activate %s: %w", dst, err)
	}
	return nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// cleanupStaleBackups removes octdl.exe.old-* files left by earlier upgrades.
func cleanupStaleBackups(dir string) {
	matches, err := filepath.Glob(filepath.Join(dir, exeName+".old-*"))
	if err != nil {
		return
	}
	for _, match := range matches {
		_ = os.Remove(match)
	}
}

// scheduleDelete removes path after this process exits, since a running
// executable cannot delete itself.
func scheduleDelete(path string) {
	cmd := exec.Command("cmd.exe", "/c", `ping -n 3 127.0.0.1 >nul & del /f /q "`+path+`"`)
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags = windows.DETACHED_PROCESS
	_ = cmd.Start()
}
