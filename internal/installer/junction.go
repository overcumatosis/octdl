package installer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// CreateJunction creates an NTFS directory junction. Junctions do not require
// administrator rights or Developer Mode, unlike symbolic links.
func CreateJunction(link, target string) error {
	link, err := filepath.Abs(link)
	if err != nil {
		return err
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return err
	}
	if info, statErr := os.Lstat(link); statErr == nil {
		if info.Mode()&os.ModeSymlink == 0 {
			return fmt.Errorf("%s already exists and is not a junction", link)
		}
		if err := RemoveJunction(link); err != nil {
			return err
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	cmd := exec.Command("cmd.exe", "/c", "mklink", "/J", link, target)
	output, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("create junction %s -> %s: %s", link, target, message)
	}
	return nil
}

// RemoveJunction removes a directory junction without touching its target.
func RemoveJunction(link string) error {
	info, err := os.Lstat(link)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return os.Remove(link)
	}
	// Some Go versions report mount points as directories. rmdir without /s
	// only removes an empty directory or a junction, never its contents.
	cmd := exec.Command("cmd.exe", "/c", "rmdir", link)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("remove junction %s: %s", link, strings.TrimSpace(string(output)))
	}
	return nil
}
