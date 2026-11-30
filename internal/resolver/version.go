package resolver

import (
	"regexp"
	"strconv"
	"strings"
)

var versionToken = regexp.MustCompile(`[0-9]+|[A-Za-z]+`)

// CompareVersions compares two release tags. It understands the common
// numeric forms (1.2.3, v1.2.3, 3.0.0.0) and falls back to a lexicographic
// comparison for unusual tags.
func CompareVersions(a, b string) int {
	at, aok := parseVersion(a)
	bt, bok := parseVersion(b)
	if !aok || !bok {
		return strings.Compare(strings.ToLower(a), strings.ToLower(b))
	}
	max := len(at)
	if len(bt) > max {
		max = len(bt)
	}
	for i := 0; i < max; i++ {
		var av, bv string
		if i < len(at) {
			av = at[i]
		}
		if i < len(bt) {
			bv = bt[i]
		}
		if av == "" && bv == "" {
			continue
		}
		if av == "" {
			return -1
		}
		if bv == "" {
			if _, err := strconv.Atoi(av); err == nil {
				return 1
			}
			return -1
		}
		q, aNum := strconv.ParseInt(av, 10, 64)
		r, bNum := strconv.ParseInt(bv, 10, 64)
		switch {
		case aNum == nil && bNum == nil:
			if q < r {
				return -1
			}
			if q > r {
				return 1
			}
		case aNum == nil && bNum != nil:
			return 1
		case aNum != nil && bNum == nil:
			return -1
		default:
			if av == "" && bv != "" {
				return -1
			}
			if bv == "" && av != "" {
				return 1
			}
			if strings.ToLower(av) < strings.ToLower(bv) {
				return -1
			}
			if strings.ToLower(av) > strings.ToLower(bv) {
				return 1
			}
		}
	}
	return 0
}

// NeedsUpdate reports whether remote is newer than local. When versions cannot
// be parsed, any difference counts as an update.
func NeedsUpdate(remote, local string) bool {
	if strings.EqualFold(strings.TrimSpace(remote), strings.TrimSpace(local)) {
		return false
	}
	if _, ok := parseVersion(remote); !ok {
		return true
	}
	if _, ok := parseVersion(local); !ok {
		return true
	}
	return CompareVersions(remote, local) > 0
}

func parseVersion(value string) ([]string, bool) {
	value = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(value, "v"), "V"))
	if value == "" {
		return nil, false
	}
	tokens := versionToken.FindAllString(value, -1)
	if len(tokens) == 0 {
		return nil, false
	}
	numeric := false
	for _, token := range tokens {
		if _, err := strconv.Atoi(token); err == nil {
			numeric = true
			break
		}
	}
	return tokens, numeric
}
