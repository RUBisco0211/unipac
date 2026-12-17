package golang

import (
	"debug/buildinfo"
	"os"
	"path/filepath"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

// Detail returns the local binary path, module homepage on pkg.go.dev, and
// latest version from the configured Go module proxy when available.
func (a Adapter) Detail(pkg manager.Package) (manager.Detail, error) {
	detail := manager.Detail{
		Name:    pkg.Name,
		Version: pkg.Version,
		Source:  "go",
	}

	env, err := a.readEnv()
	if err != nil {
		return detail, err
	}

	pkgPath := strings.TrimSpace(pkg.Fullname)
	modPath := ""
	binDir := resolveBinDir(env)
	if binDir != "" && pkg.Name != "" && !strings.ContainsAny(pkg.Name, `/\`) {
		candidate := filepath.Join(binDir, pkg.Name)
		if stat, statErr := os.Stat(candidate); statErr == nil && !stat.IsDir() {
			detail.Path = candidate
			if info, biErr := buildinfo.ReadFile(candidate); biErr == nil {
				modPath = strings.TrimSpace(info.Main.Path)
				if pkgPath == "" {
					if p := strings.TrimSpace(info.Path); p != "" && p != "command-line-arguments" {
						pkgPath = p
					} else {
						pkgPath = modPath
					}
				}
				if detail.Version == "" && info.Main.Version != "" && info.Main.Version != "(devel)" {
					detail.Version = info.Main.Version
				}
			}
		}
	}

	if pkgPath != "" {
		detail.Homepage = "https://pkg.go.dev/" + pkgPath
	}
	if modPath == "" {
		modPath = pkgPath
	}
	if modPath != "" {
		if proxyBase := resolveProxyBase(env.GOPROXY); proxyBase != "" && !isPrivateModule(modPath, env.GOPRIVATE, env.GONOPROXY) {
			if latest, latestErr := fetchLatestVersion(a.ctx, proxyBase, modPath); latestErr == nil && latest != "" {
				detail.Latest = latest
			}
		}
	}

	return detail, nil
}
