package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	// DefaultSiteURL points at the curated package registry hosted on GitHub Pages.
	// It is a plain file, because /octdl itself is the bootstrap script.
	DefaultSiteURL = "https://overcumatosis.github.io/octdl.json"
	// LegacySiteURL was the registry location before /octdl became the
	// one-line installer. Existing configs are migrated in Normalize.
	LegacySiteURL = "https://overcumatosis.github.io/octdl/index.json"
	// DefaultSiteTimeout is the timeout for fetching the site index.
	DefaultSiteTimeout = 5
)

var ownerPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)

// Config is persisted in %USERPROFILE%\.octdl\config.json.
type Config struct {
	SiteURL            string   `json:"site_url"`
	DefaultOwners      []string `json:"default_owners"`
	SiteTimeoutSeconds int      `json:"site_timeout_seconds"`
	// SelfDir records a non-default folder chosen with "octdl self install --dir".
	SelfDir string `json:"self_dir,omitempty"`
}

func DefaultConfig() Config {
	return Config{
		SiteURL:            DefaultSiteURL,
		DefaultOwners:      []string{"overcumatosis"},
		SiteTimeoutSeconds: DefaultSiteTimeout,
	}
}

// LoadConfig reads config.json and falls back to defaults when the file does
// not exist yet. Missing individual fields are also filled with defaults.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			cfg.Normalize()
			return cfg, cfg.Validate()
		}
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if len(strings.TrimSpace(string(data))) > 0 {
		if err := json.Unmarshal(data, &cfg); err != nil {
			return Config{}, fmt.Errorf("parse config: %w", err)
		}
	}
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// LoadOrCreateConfig loads config.json and writes defaults on first use.
func LoadOrCreateConfig(path string) (Config, error) {
	cfg, err := LoadConfig(path)
	if err != nil {
		return Config{}, err
	}
	if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
		if err := SaveConfig(path, cfg); err != nil {
			return Config{}, err
		}
	}
	return cfg, nil
}

func SaveConfig(path string, cfg Config) error {
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		return err
	}
	return WriteJSON(path, cfg)
}

func (c *Config) Normalize() {
	c.SiteURL = strings.TrimSpace(c.SiteURL)
	if c.SiteURL == "" || isLegacySiteURL(c.SiteURL) {
		c.SiteURL = DefaultSiteURL
	}
	if c.SiteTimeoutSeconds <= 0 {
		c.SiteTimeoutSeconds = DefaultSiteTimeout
	}
	seen := make(map[string]bool, len(c.DefaultOwners))
	owners := make([]string, 0, len(c.DefaultOwners))
	for _, owner := range c.DefaultOwners {
		owner = strings.TrimSpace(owner)
		if owner == "" {
			continue
		}
		key := strings.ToLower(owner)
		if seen[key] {
			continue
		}
		seen[key] = true
		owners = append(owners, owner)
	}
	if len(owners) == 0 {
		owners = []string{"overcumatosis"}
	}
	c.DefaultOwners = owners
}

func isLegacySiteURL(value string) bool {
	return strings.EqualFold(strings.TrimRight(strings.TrimSpace(value), "/"), strings.TrimRight(LegacySiteURL, "/"))
}

func (c Config) Validate() error {
	u, err := url.Parse(c.SiteURL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return fmt.Errorf("site_url must be an absolute http(s) URL, got %q", c.SiteURL)
	}
	if c.SiteTimeoutSeconds < 1 || c.SiteTimeoutSeconds > 120 {
		return fmt.Errorf("site_timeout_seconds must be between 1 and 120")
	}
	if len(c.DefaultOwners) == 0 {
		return fmt.Errorf("default_owners must not be empty")
	}
	for _, owner := range c.DefaultOwners {
		if !ownerPattern.MatchString(owner) {
			return fmt.Errorf("invalid GitHub owner %q", owner)
		}
	}
	return nil
}

func (c Config) SiteTimeout() time.Duration {
	timeout := c.SiteTimeoutSeconds
	if timeout <= 0 {
		timeout = DefaultSiteTimeout
	}
	return time.Duration(timeout) * time.Second
}
