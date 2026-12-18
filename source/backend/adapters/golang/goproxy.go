package golang

import (
	"context"
	"fmt"
	"path"
	"strconv"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/util"
)

const defaultGoProxy = "https://proxy.golang.org"

type proxyLatestResponse struct {
	Version string `json:"Version"`
}

// escapeModulePath encodes a Go module path for module proxy URLs: each
// uppercase ASCII letter is replaced by "!" followed by its lowercase letter.
func escapeModulePath(modPath string) string {
	var b strings.Builder
	b.Grow(len(modPath))
	for i := 0; i < len(modPath); i++ {
		c := modPath[i]
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('!')
			b.WriteByte(c + ('a' - 'A'))
		} else {
			b.WriteByte(c)
		}
	}
	return b.String()
}

// resolveProxyBases returns the ordered list of HTTP(S) proxy URLs from
// GOPROXY, stopping at "direct" or "off". An empty GOPROXY defaults to
// proxy.golang.org. Both ',' and '|' are intentionally treated as fallback
// separators for best-effort outdated checks.
func resolveProxyBases(goproxy string) []string {
	goproxy = strings.TrimSpace(goproxy)
	if goproxy == "" {
		return []string{defaultGoProxy}
	}
	fields := strings.FieldsFunc(goproxy, func(r rune) bool {
		return r == ',' || r == '|'
	})
	var bases []string
	for _, entry := range fields {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if strings.EqualFold(entry, "off") || strings.EqualFold(entry, "direct") {
			break
		}
		if strings.HasPrefix(entry, "https://") || strings.HasPrefix(entry, "http://") {
			bases = append(bases, strings.TrimRight(entry, "/"))
		}
	}
	return bases
}

// isPrivateModule reports whether modPath should bypass the module proxy
// according to Go's GONOPROXY / GOPRIVATE rules. Go sets GONOPROXY from
// GOPRIVATE by default; an explicit GONOPROXY (including "none"/"off") takes
// precedence over GOPRIVATE.
func isPrivateModule(modPath, goprivate, gonoproxy string) bool {
	if trimmed := strings.TrimSpace(gonoproxy); trimmed != "" {
		if strings.EqualFold(trimmed, "none") || strings.EqualFold(trimmed, "off") {
			return false
		}
		return matchPrefixPatterns(trimmed, modPath)
	}
	return matchPrefixPatterns(goprivate, modPath)
}

func matchPrefixPatterns(globs, target string) bool {
	for _, pattern := range strings.Split(globs, ",") {
		pattern = strings.TrimSuffix(strings.TrimSpace(pattern), "/")
		if pattern == "" {
			continue
		}
		if matchPrefixPattern(pattern, target) {
			return true
		}
	}
	return false
}

func matchPrefixPattern(pattern, target string) bool {
	if ok, _ := path.Match(pattern, target); ok {
		return true
	}
	// Match any path prefix of target at slash boundaries.
	for i := len(target) - 1; i >= 0; i-- {
		if target[i] == '/' {
			if ok, _ := path.Match(pattern, target[:i]); ok {
				return true
			}
		}
	}
	return false
}

func fetchLatestVersion(ctx context.Context, proxyBases []string, modPath string) (string, error) {
	escaped := escapeModulePath(modPath)
	var lastErr error
	for _, base := range proxyBases {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		url := strings.TrimRight(base, "/") + "/" + escaped + "/@latest"
		var doc proxyLatestResponse
		err := util.GetJSON(ctx, util.HTTPClient(), url, &doc)
		if err == nil {
			if version := strings.TrimSpace(doc.Version); version != "" {
				return version, nil
			}
			lastErr = fmt.Errorf("empty version from %s", util.RedactURL(url))
			continue
		}
		lastErr = err
	}
	return "", lastErr
}

// isNewerVersion reports whether latest is strictly newer than installed.
// Standard vMAJOR.MINOR.PATCH versions are compared numerically; non-standard
// versions fall back to inequality so proxy updates are not silently dropped.
func isNewerVersion(installed, latest string) bool {
	installed = strings.TrimSpace(installed)
	latest = strings.TrimSpace(latest)
	if latest == "" || installed == latest {
		return false
	}
	a, okA := parseSemverCore(installed)
	b, okB := parseSemverCore(latest)
	if okA && okB {
		for i := range 3 {
			if b.nums[i] != a.nums[i] {
				return b.nums[i] > a.nums[i]
			}
		}
		// Same major.minor.patch: stable release is newer than a prerelease.
		if a.prerelease != "" && b.prerelease == "" {
			return true
		}
		if a.prerelease == "" && b.prerelease != "" {
			return false
		}
		return comparePrerelease(b.prerelease, a.prerelease) > 0
	}
	return true
}

// comparePrerelease compares two SemVer 2.0.0 prerelease strings dot-segment by
// dot-segment: numeric identifiers compare as integers, non-numeric identifiers
// compare lexically, and numeric identifiers sort lower than non-numeric ones.
func comparePrerelease(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	for i := 0; i < len(pa) && i < len(pb); i++ {
		if pa[i] == pb[i] {
			continue
		}
		na, errA := strconv.Atoi(pa[i])
		nb, errB := strconv.Atoi(pb[i])
		switch {
		case errA == nil && errB == nil:
			if na < nb {
				return -1
			}
			return 1
		case errA == nil && errB != nil:
			return -1
		case errA != nil && errB == nil:
			return 1
		default:
			return strings.Compare(pa[i], pb[i])
		}
	}
	if len(pa) < len(pb) {
		return -1
	}
	if len(pa) > len(pb) {
		return 1
	}
	return 0
}

type semverCore struct {
	nums       [3]int
	prerelease string
}

func parseSemverCore(v string) (semverCore, bool) {
	v = strings.TrimPrefix(v, "v")
	if idx := strings.IndexByte(v, '+'); idx >= 0 {
		v = v[:idx]
	}
	var pre string
	if idx := strings.IndexByte(v, '-'); idx >= 0 {
		pre = v[idx+1:]
		v = v[:idx]
	}
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return semverCore{}, false
	}
	var out semverCore
	out.prerelease = pre
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return semverCore{}, false
		}
		out.nums[i] = n
	}
	return out, true
}
