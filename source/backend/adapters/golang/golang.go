package golang

import (
	"context"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/util"
)

const outdatedConcurrency = 6

type Adapter struct {
	ctx  context.Context
	info *manager.Info
}

func NewAdapter(ctx context.Context) manager.Adapter {
	return &Adapter{
		ctx: ctx,
		info: &manager.Info{
			ID:       "go",
			Name:     "Go",
			Website:  "https://go.dev",
			ExecName: "go",
			Capabilities: *manager.
				DefaultCapabilities().
				WithListOutdated(true).
				WithDetail(true).
				WithSearch(false).
				WithInstall(true).
				WithUninstall(true).
				WithUpdate(true).
				WithListVersions(false),
		},
	}
}

func (a Adapter) Info() *manager.Info {
	return a.info
}

// WithContext returns a copy of the adapter whose commands run with ctx, so
// one action's output goes to that action's console.
func (a *Adapter) WithContext(ctx context.Context) manager.Adapter {
	clone := *a
	clone.ctx = ctx
	return &clone
}

func (a Adapter) Preflight() error {
	return manager.PreflightWithArgs(a, a.ctx, []string{"version"})
}

func (a Adapter) Setup() error {
	return nil
}

type goEnv struct {
	GOBIN     string `json:"GOBIN"`
	GOPATH    string `json:"GOPATH"`
	GOPROXY   string `json:"GOPROXY"`
	GOPRIVATE string `json:"GOPRIVATE"`
	GONOPROXY string `json:"GONOPROXY"`
}

func (a Adapter) readEnv() (goEnv, error) {
	res, err := util.Run(
		util.WithoutReporting(a.ctx),
		a.info.ExecPath,
		[]string{"env", "-json", "GOBIN", "GOPATH", "GOPROXY", "GOPRIVATE", "GONOPROXY"},
		nil,
	)
	if err != nil {
		return goEnv{}, err
	}
	return parseGoEnv(res.Stdout)
}

func parseGoEnv(output string) (goEnv, error) {
	var env goEnv
	if err := json.Unmarshal([]byte(output), &env); err != nil {
		return goEnv{}, fmt.Errorf("parse go env: %w", err)
	}
	return env, nil
}

func resolveBinDir(env goEnv) string {
	if env.GOBIN != "" {
		return env.GOBIN
	}
	for _, entry := range filepath.SplitList(env.GOPATH) {
		if entry != "" {
			return filepath.Join(entry, "bin")
		}
	}
	return ""
}

type installedBinary struct {
	pkg     manager.Package
	modPath string
}

func (a Adapter) ListInstalled() ([]manager.Package, error) {
	env, err := a.readEnv()
	if err != nil {
		return nil, err
	}
	bins, err := scanInstalledBinaries(resolveBinDir(env), a.info.ID)
	if err != nil {
		return nil, err
	}
	pkgs := make([]manager.Package, len(bins))
	for i, bin := range bins {
		pkgs[i] = bin.pkg
	}
	return pkgs, nil
}

func scanInstalledBinaries(binDir string, managerID string) ([]installedBinary, error) {
	if binDir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(binDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	bins := make([]installedBinary, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		fullPath := filepath.Join(binDir, entry.Name())
		stat, err := os.Stat(fullPath)
		if err != nil || stat.IsDir() {
			continue
		}
		info, err := buildinfo.ReadFile(fullPath)
		if err != nil {
			continue
		}
		modPath := strings.TrimSpace(info.Main.Path)
		version := strings.TrimSpace(info.Main.Version)
		if modPath == "" || version == "" || version == "(devel)" {
			continue
		}
		// info.Path is the actual installable main package path (e.g.
		// "golang.org/x/tools/cmd/goimports"), whereas info.Main.Path is the
		// module path ("golang.org/x/tools") used for module proxy queries.
		pkgPath := strings.TrimSpace(info.Path)
		if pkgPath == "" || pkgPath == "command-line-arguments" {
			pkgPath = modPath
		}
		bins = append(bins, installedBinary{
			pkg: manager.Package{
				Name:      entry.Name(),
				Fullname:  pkgPath,
				Version:   version,
				Manager:   managerID,
				Installed: true,
			},
			modPath: modPath,
		})
	}
	slices.SortFunc(bins, func(a, b installedBinary) int {
		return strings.Compare(strings.ToLower(a.pkg.Name), strings.ToLower(b.pkg.Name))
	})
	return bins, nil
}

func (a Adapter) ListOutdated() ([]manager.Package, error) {
	env, err := a.readEnv()
	if err != nil {
		return nil, err
	}
	proxyBases := resolveProxyBases(env.GOPROXY)
	if len(proxyBases) == 0 {
		return nil, nil
	}
	installed, err := scanInstalledBinaries(resolveBinDir(env), a.info.ID)
	if err != nil || len(installed) == 0 {
		return nil, err
	}
	return checkOutdated(a.ctx, installed, proxyBases, env.GOPRIVATE, env.GONOPROXY)
}

func checkOutdated(ctx context.Context, installed []installedBinary, proxyBases []string, goprivate, gonoproxy string) ([]manager.Package, error) {
	if len(proxyBases) == 0 || len(installed) == 0 {
		return nil, nil
	}
	workers := min(outdatedConcurrency, len(installed))
	jobs := make(chan installedBinary, len(installed))
	var (
		mu        sync.Mutex
		outdated  []manager.Package
		attempted int
		succeeded int
		firstErr  error
		wg        sync.WaitGroup
	)
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for bin := range jobs {
				if ctx.Err() != nil {
					return
				}
				modPath := bin.modPath
				if modPath == "" {
					modPath = bin.pkg.Fullname
				}
				if modPath == "" || isPrivateModule(modPath, goprivate, gonoproxy) {
					continue
				}
				mu.Lock()
				attempted++
				mu.Unlock()

				latest, err := fetchLatestVersion(ctx, proxyBases, modPath)
				if err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					continue
				}
				mu.Lock()
				succeeded++
				if isNewerVersion(bin.pkg.Version, latest) {
					pkg := bin.pkg
					pkg.LatestVersion = latest
					pkg.Outdated = true
					outdated = append(outdated, pkg)
				}
				mu.Unlock()
			}
		}()
	}
	for _, bin := range installed {
		jobs <- bin
	}
	close(jobs)
	wg.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if attempted > 0 && succeeded == 0 && firstErr != nil {
		return nil, firstErr
	}
	return outdated, nil
}

func (a Adapter) Search(string) ([]manager.Package, error) {
	return nil, fmt.Errorf("search not available for go")
}

func (a Adapter) ListVersions(manager.Package) ([]string, error) {
	return nil, fmt.Errorf("list versions not available for go")
}

func (a Adapter) Install(pkgs []manager.Package, opt manager.ActionOptions) (manager.ActionResult, error) {
	allArgs, err := goInstallArgs(pkgs, opt, false)
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	for _, args := range allArgs {
		if result, err := a.runAction(args, "Installed Go package"); err != nil || !result.Success {
			return result, err
		}
	}
	return manager.SuccessResult("Installed Go package(s)"), nil
}

func (a Adapter) Update(pkgs []manager.Package, opt manager.ActionOptions) (manager.ActionResult, error) {
	allArgs, err := goInstallArgs(pkgs, opt, true)
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	for _, args := range allArgs {
		if result, err := a.runAction(args, "Updated Go package"); err != nil || !result.Success {
			return result, err
		}
	}
	return manager.SuccessResult("Updated Go package(s)"), nil
}

func (a Adapter) Uninstall(pkgs []manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
	env, err := a.readEnv()
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	binDir := resolveBinDir(env)
	if binDir == "" {
		return manager.ErrorResult("could not determine Go binary directory (GOBIN/GOPATH)"), nil
	}
	for _, pkg := range pkgs {
		if err := removeInstalledBinary(binDir, pkg.Name); err != nil {
			return manager.ErrorResult(err.Error()), nil
		}
	}
	return manager.SuccessResult("Uninstalled Go package(s)"), nil
}

func isSafeBinaryName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\`) {
		return false
	}
	if filepath.Base(name) != name || filepath.VolumeName(name) != "" {
		return false
	}
	// Reject Windows drive-letter relative paths like "C:foo" even when running
	// tests on non-Windows hosts.
	if len(name) >= 2 && name[1] == ':' && ((name[0] >= 'a' && name[0] <= 'z') || (name[0] >= 'A' && name[0] <= 'Z')) {
		return false
	}
	return true
}

func removeInstalledBinary(binDir, name string) error {
	if !isSafeBinaryName(name) {
		return fmt.Errorf("invalid Go binary name %q", name)
	}
	target := filepath.Join(binDir, name)
	if err := os.Remove(target); err != nil {
		return fmt.Errorf("remove %s: %w", target, err)
	}
	return nil
}

func (a Adapter) runAction(args []string, successMsg string) (manager.ActionResult, error) {
	envs := []string{"GIT_TERMINAL_PROMPT=0"}
	res, err := util.Run(a.ctx, a.info.ExecPath, args, envs)
	if err != nil {
		msg := util.StripANSI(res.Output())
		if msg == "" {
			msg = err.Error()
		}
		return manager.ErrorResult(msg), nil
	}
	return manager.SuccessResult(successMsg), nil
}

func goInstallArgs(pkgs []manager.Package, opt manager.ActionOptions, isUpdate bool) ([][]string, error) {
	all := make([][]string, 0, len(pkgs))
	for _, pkg := range pkgs {
		target := strings.TrimSpace(pkg.Fullname)
		if target == "" {
			target = strings.TrimSpace(pkg.Name)
		}
		if target == "" {
			continue
		}
		if strings.HasPrefix(target, "-") || strings.ContainsAny(target, " \t\r\n") {
			return nil, fmt.Errorf("invalid Go package target %q", target)
		}
		base, existingVer, hasAt := strings.Cut(target, "@")
		if base == "" {
			return nil, fmt.Errorf("invalid Go package target %q", target)
		}
		version := "latest"
		switch {
		case strings.TrimSpace(opt.Version) != "":
			version = strings.TrimSpace(opt.Version)
		case isUpdate && strings.TrimSpace(pkg.LatestVersion) != "":
			version = strings.TrimSpace(pkg.LatestVersion)
		case !isUpdate && hasAt && strings.TrimSpace(existingVer) != "":
			version = strings.TrimSpace(existingVer)
		case !isUpdate && !pkg.Installed && strings.TrimSpace(pkg.Version) != "":
			version = strings.TrimSpace(pkg.Version)
		}
		all = append(all, []string{"install", base + "@" + version})
	}
	if len(all) == 0 {
		return nil, fmt.Errorf("no Go package specified")
	}
	return all, nil
}
