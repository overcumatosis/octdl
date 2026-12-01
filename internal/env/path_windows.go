package env

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const maxPathValue = 32000

var percentVariable = regexp.MustCompile(`%([^%]+)%`)

// UserPathContains reports whether dir is present in the HKCU Environment Path
// value. Comparison is case-insensitive and expands environment variables.
func UserPathContains(dir string) (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE)
	if err != nil {
		return false, fmt.Errorf("open HKCU\\Environment: %w", err)
	}
	defer key.Close()

	value, _, err := readUserPath(key)
	if err != nil {
		return false, err
	}
	_, ok := findPathEntry(value, dir)
	return ok, nil
}

// EnsureUserPath adds dir to the user PATH exactly once and broadcasts
// WM_SETTINGCHANGE so newly opened terminals see the change.
func EnsureUserPath(dir string) error {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	abs = filepath.Clean(abs)

	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("open HKCU\\Environment: %w", err)
	}
	defer key.Close()

	value, valueType, err := readUserPath(key)
	if err != nil {
		return err
	}
	entries, found := findPathEntry(value, abs)
	if found {
		return setProcessPath(value, valueType)
	}
	entries = append(entries, abs)
	newValue := strings.Join(entries, ";")
	if len(newValue) > maxPathValue {
		return fmt.Errorf("user PATH would exceed %d characters", maxPathValue)
	}

	if err := writeUserPath(key, newValue, valueType); err != nil {
		return err
	}
	if err := setProcessPath(newValue, valueType); err != nil {
		return err
	}
	if err := broadcastEnvironmentChange(); err != nil {
		return fmt.Errorf("PATH was updated, but WM_SETTINGCHANGE failed: %w", err)
	}
	return nil
}

// RemoveUserPath removes dir from the HKCU Environment Path value. Other
// entries and the registry value type are preserved. It reports whether the
// value actually changed.
func RemoveUserPath(dir string) (bool, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return false, err
	}
	abs = filepath.Clean(abs)

	key, err := registry.OpenKey(registry.CURRENT_USER, "Environment", registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, fmt.Errorf("open HKCU\\Environment: %w", err)
	}
	defer key.Close()

	value, valueType, err := readUserPath(key)
	if err != nil {
		return false, err
	}
	updated, changed := removePathEntry(value, abs)
	if !changed {
		return false, nil
	}
	if err := writeUserPath(key, updated, valueType); err != nil {
		return false, err
	}
	if err := setProcessPath(updated, valueType); err != nil {
		return true, err
	}
	if err := broadcastEnvironmentChange(); err != nil {
		return true, fmt.Errorf("PATH was updated, but WM_SETTINGCHANGE failed: %w", err)
	}
	return true, nil
}

func writeUserPath(key registry.Key, value string, valueType uint32) error {
	var err error
	switch valueType {
	case registry.EXPAND_SZ:
		err = key.SetExpandStringValue("Path", value)
	case registry.SZ, 0:
		err = key.SetStringValue("Path", value)
	default:
		return fmt.Errorf("unsupported user PATH registry type %d", valueType)
	}
	if err != nil {
		return fmt.Errorf("write user PATH: %w", err)
	}
	return nil
}

// removePathEntry returns value with every entry matching dir removed, and
// reports whether something was removed.
func removePathEntry(value, dir string) (string, bool) {
	entries, found := findPathEntry(value, dir)
	if !found {
		return value, false
	}
	target := canonicalPath(dir)
	kept := make([]string, 0, len(entries))
	for _, entry := range entries {
		if canonicalPath(entry) == target {
			continue
		}
		kept = append(kept, entry)
	}
	return strings.Join(kept, ";"), true
}

func readUserPath(key registry.Key) (string, uint32, error) {
	buf := make([]byte, 65536)
	n, valueType, err := key.GetValue("Path", buf)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return "", registry.EXPAND_SZ, nil
		}
		return "", 0, fmt.Errorf("read user PATH: %w", err)
	}
	if n == 0 {
		return "", valueType, nil
	}
	if n > len(buf) {
		n = len(buf)
	}
	return decodeUTF16(buf[:n]), valueType, nil
}

func decodeUTF16(data []byte) string {
	if len(data)%2 != 0 {
		data = data[:len(data)-1]
	}
	u := make([]uint16, len(data)/2)
	for i := range u {
		u[i] = binary.LittleEndian.Uint16(data[i*2:])
	}
	return windows.UTF16ToString(u)
}

func findPathEntry(value, dir string) ([]string, bool) {
	var entries []string
	target := canonicalPath(dir)
	found := false
	for _, raw := range strings.Split(value, ";") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		entries = append(entries, entry)
		if canonicalPath(entry) == target {
			found = true
		}
	}
	return entries, found
}

func canonicalPath(value string) string {
	value = strings.Trim(strings.TrimSpace(value), `"`)
	value = expandWindowsEnv(value)
	value = filepath.Clean(value)
	return strings.ToLower(value)
}

func expandWindowsEnv(value string) string {
	return percentVariable.ReplaceAllStringFunc(value, func(match string) string {
		name := strings.Trim(match, "%")
		if expanded, ok := os.LookupEnv(name); ok {
			return expanded
		}
		return match
	})
}

func setProcessPath(value string, valueType uint32) error {
	if valueType == registry.EXPAND_SZ {
		value = expandWindowsEnv(value)
	}
	if err := os.Setenv("PATH", value); err != nil {
		return fmt.Errorf("update process PATH: %w", err)
	}
	return nil
}

var (
	user32                   = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeoutW  = user32.NewProc("SendMessageTimeoutW")
	errBroadcastNotDelivered = errors.New("no window accepted WM_SETTINGCHANGE")
)

func broadcastEnvironmentChange() error {
	environment, err := syscall.UTF16PtrFromString("Environment")
	if err != nil {
		return err
	}
	var result uintptr
	ret, _, callErr := procSendMessageTimeoutW.Call(
		0xffff, // HWND_BROADCAST
		0x001A, // WM_SETTINGCHANGE
		0,
		uintptr(unsafe.Pointer(environment)),
		0x0002, // SMTO_ABORTIFHUNG
		5000,
		uintptr(unsafe.Pointer(&result)),
	)
	if ret == 0 {
		if callErr != nil && !errors.Is(callErr, syscall.Errno(0)) {
			return callErr
		}
		return errBroadcastNotDelivered
	}
	return nil
}
