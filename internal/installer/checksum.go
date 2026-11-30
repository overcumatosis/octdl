package installer

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var checksumLinePattern = regexp.MustCompile(`(?i)^([a-f0-9]{64})\s+\*?(.+)$`)
var opensslPattern = regexp.MustCompile(`(?i)^SHA256\s*\((.+)\)\s*=\s*([a-f0-9]{64})$`)

// ParseChecksum extracts the SHA256 for filename from a sidecar or checksums file.
func ParseChecksum(data []byte, filename string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	base := strings.ToLower(filepath.Base(filename))
	var soleHash string
	hashCount := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if match := opensslPattern.FindStringSubmatch(line); match != nil {
			hash := strings.ToLower(match[2])
			if strings.EqualFold(filepath.Base(strings.TrimSpace(match[1])), base) {
				return hash, true
			}
			continue
		}
		if match := checksumLinePattern.FindStringSubmatch(line); match != nil {
			hash := strings.ToLower(match[1])
			name := strings.TrimSpace(match[2])
			if strings.EqualFold(filepath.Base(name), base) || strings.EqualFold(name, base) {
				return hash, true
			}
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 1 && isHash(fields[0]) {
			hashCount++
			soleHash = strings.ToLower(fields[0])
		}
	}
	if hashCount == 1 && soleHash != "" {
		return soleHash, true
	}
	return "", false
}

func isHash(value string) bool {
	if len(value) != 64 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil
}

func VerifyFile(path, expected string) (string, error) {
	expected = strings.ToLower(strings.TrimSpace(expected))
	if expected == "" {
		return "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if actual != expected {
		return actual, fmt.Errorf("SHA256 mismatch for %s: expected %s, got %s", filepath.Base(path), expected, actual)
	}
	return actual, nil
}

// VerifyExtractedChecksums verifies *.sha256 sidecars that were shipped inside
// an archive. It returns the number of checked files.
func VerifyExtractedChecksums(root string) (int, error) {
	checked := 0
	err := filepath.WalkDir(root, func(current string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".sha256") {
			return nil
		}
		target := current[:len(current)-len(".sha256")]
		info, err := os.Stat(target)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.IsDir() {
			return nil
		}
		data, err := os.ReadFile(current)
		if err != nil {
			return err
		}
		hash, ok := ParseChecksum(data, filepath.Base(target))
		if !ok {
			return fmt.Errorf("invalid embedded checksum file %s", filepath.Base(current))
		}
		if _, err := VerifyFile(target, hash); err != nil {
			return err
		}
		checked++
		return nil
	})
	return checked, err
}

// FetchChecksum downloads a small checksum file and returns the hash for filename.
func FetchChecksum(ctx context.Context, client *http.Client, rawURL, filename string) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", false, err
	}
	req.Header.Set("User-Agent", "octdl")
	resp, err := client.Do(req)
	if err != nil {
		return "", false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false, fmt.Errorf("checksum file returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", false, err
	}
	hash, ok := ParseChecksum(data, filename)
	return hash, ok, nil
}
