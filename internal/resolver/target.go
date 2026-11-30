package resolver

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

var namePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

var windowsReserved = map[string]bool{
	"con": true, "prn": true, "aux": true, "nul": true,
	"com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true,
	"lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true,
	"lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true,
}

type TargetKind int

const (
	ShortName TargetKind = iota
	GitHubRepo
)

type Target struct {
	Kind  TargetKind
	Owner string
	Repo  string
	Name  string
}

// ParseTarget accepts either "owner/repo" (optionally a github.com URL) or a
// curated short package name.
func ParseTarget(raw string) (Target, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return Target{}, fmt.Errorf("empty package target")
	}
	if strings.ContainsAny(value, "\x00\r\n\t") {
		return Target{}, fmt.Errorf("invalid package target")
	}

	if strings.Contains(value, "://") {
		u, err := url.Parse(value)
		if err != nil || !strings.EqualFold(u.Host, "github.com") {
			return Target{}, fmt.Errorf("unsupported URL %q; use owner/repo or a github.com URL", raw)
		}
		parts := splitPath(u.Path)
		if len(parts) < 2 {
			return Target{}, fmt.Errorf("GitHub URL must contain owner/repo")
		}
		return githubTarget(parts[0], strings.TrimSuffix(parts[1], ".git"))
	}

	if strings.Contains(value, "/") {
		parts := strings.Split(value, "/")
		if len(parts) != 2 {
			return Target{}, fmt.Errorf("expected owner/repo, got %q", raw)
		}
		return githubTarget(parts[0], strings.TrimSuffix(parts[1], ".git"))
	}

	if err := validateSegment(value); err != nil {
		return Target{}, fmt.Errorf("invalid package name %q: %w", value, err)
	}
	return Target{Kind: ShortName, Name: value}, nil
}

func githubTarget(owner, repo string) (Target, error) {
	if err := validateSegment(owner); err != nil {
		return Target{}, fmt.Errorf("invalid GitHub owner %q: %w", owner, err)
	}
	if err := validateSegment(repo); err != nil {
		return Target{}, fmt.Errorf("invalid GitHub repository %q: %w", repo, err)
	}
	return Target{Kind: GitHubRepo, Owner: owner, Repo: repo}, nil
}

func splitPath(path string) []string {
	var out []string
	for _, part := range strings.Split(strings.Trim(path, "/"), "/") {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func validateSegment(value string) error {
	if value == "" {
		return fmt.Errorf("empty value")
	}
	if len(value) > 100 {
		return fmt.Errorf("value is too long")
	}
	if value == "." || value == ".." || strings.Contains(value, "..") {
		return fmt.Errorf("relative path segments are not allowed")
	}
	if strings.HasSuffix(value, ".") || strings.HasSuffix(value, " ") {
		return fmt.Errorf("trailing dot or space is not allowed")
	}
	if !namePattern.MatchString(value) {
		return fmt.Errorf("only letters, digits, dot, dash and underscore are allowed")
	}
	if windowsReserved[strings.ToLower(value)] {
		return fmt.Errorf("reserved Windows name")
	}
	return nil
}

// SafeName converts an arbitrary display name into a safe path segment.
func SafeName(value string) string {
	return safeSegment(value, "package", 80)
}

// SafeVersion converts a release tag into a safe directory segment.
func SafeVersion(value string) string {
	return safeSegment(value, "0.0.0", 64)
}

func safeSegment(value, fallback string, limit int) string {
	value = strings.TrimSpace(value)
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := strings.Trim(b.String(), ". ")
	if len(out) > limit {
		out = out[:limit]
	}
	out = strings.Trim(out, ". ")
	if out == "" {
		return fallback
	}
	if windowsReserved[strings.ToLower(out)] {
		return out + "_"
	}
	return out
}
