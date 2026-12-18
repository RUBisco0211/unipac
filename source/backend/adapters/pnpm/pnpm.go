// Package pnpm manages globally installed pnpm packages (`pnpm add -g`).
// Like bun, pnpm keeps its own global store separate from npm, has no search
// subcommand of its own, and fetches package details from the npm registry.
package pnpm

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/util"
)

const managerID = "pnpm"

var actionEnv = []string{
	"FORCE_COLOR=1",
	"CI=true",
	"GIT_TERMINAL_PROMPT=0",
}

type Adapter struct {
	ctx  context.Context
	info *manager.Info
}

func NewAdapter(ctx context.Context) manager.Adapter {
	return &Adapter{
		ctx: ctx,
		info: &manager.Info{
			ID:       managerID,
			Name:     "pnpm",
			Website:  "https://pnpm.io",
			ExecName: "pnpm",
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

func (a *Adapter) Info() *manager.Info {
	return a.info
}

// WithContext returns a copy of the adapter whose commands run with ctx, so
// one action's output goes to that action's console.
func (a *Adapter) WithContext(ctx context.Context) manager.Adapter {
	clone := *a
	clone.ctx = ctx
	return &clone
}

func (a *Adapter) Preflight() error {
	return manager.Preflight(a, a.ctx)
}

func (a *Adapter) Setup() error {
	return nil
}

// pnpmEnvs ensures pnpm's default global bin directory is present on PATH so
// global commands succeed even when the user installed pnpm without running
// `pnpm setup`.
func pnpmEnvs(extra ...string) []string {
	envs := append([]string(nil), extra...)
	if pathVal := withGlobalBinInPath(os.Getenv("PATH"), defaultGlobalBinDirs()); pathVal != "" {
		envs = append(envs, "PATH="+pathVal)
	}
	return envs
}

func defaultGlobalBinDirs() []string {
	var dirs []string
	if home := strings.TrimSpace(os.Getenv("PNPM_HOME")); home != "" {
		dirs = append(dirs, home, filepath.Join(home, "bin"))
	}
	switch runtime.GOOS {
	case "darwin":
		if p := util.HomePath("Library", "pnpm", "bin"); p != "" {
			dirs = append(dirs, p)
		}
		if p := util.HomePath("Library", "pnpm"); p != "" {
			dirs = append(dirs, p)
		}
	case "windows":
		if local := strings.TrimSpace(os.Getenv("LOCALAPPDATA")); local != "" {
			dirs = append(dirs,
				filepath.Join(local, "pnpm", "bin"),
				filepath.Join(local, "pnpm"),
			)
		}
	default:
		if xdg := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); xdg != "" {
			dirs = append(dirs,
				filepath.Join(xdg, "pnpm", "bin"),
				filepath.Join(xdg, "pnpm"),
			)
		}
		if p := util.HomePath(".local", "share", "pnpm"); p != "" {
			dirs = append(dirs, filepath.Join(p, "bin"), p)
		}
	}
	return dirs
}

func pathKey(dir string) string {
	clean := filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		return strings.ToLower(clean)
	}
	return clean
}

func withGlobalBinInPath(currentPath string, candidates []string) string {
	if len(candidates) == 0 {
		return ""
	}
	existing := filepath.SplitList(currentPath)
	seen := make(map[string]struct{}, len(existing))
	for _, entry := range existing {
		seen[pathKey(entry)] = struct{}{}
	}
	added := false
	for _, dir := range candidates {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			continue
		}
		key := pathKey(dir)
		if _, ok := seen[key]; ok {
			continue
		}
		existing = append(existing, dir)
		seen[key] = struct{}{}
		added = true
	}
	if !added {
		return ""
	}
	return strings.Join(existing, string(filepath.ListSeparator))
}

func (a *Adapter) ListInstalled() ([]manager.Package, error) {
	res, err := util.Run(
		util.WithoutReporting(a.ctx),
		a.info.ExecPath,
		[]string{"list", "-g", "--depth=0", "--json"},
		pnpmEnvs(),
	)
	if err != nil {
		return nil, err
	}
	pkgs, root, depPaths, err := parsePnpmInstalled(res.Stdout, a.info.ID)
	if err != nil {
		return nil, err
	}
	addDescriptions(pkgs, root, depPaths)
	return pkgs, nil
}

func (a *Adapter) ListOutdated() ([]manager.Package, error) {
	// `pnpm outdated` exits with status 1 when outdated packages exist, but
	// also exits 1 on real failures (network errors, missing global bin dir).
	res, err := util.RunAllowExitCodes(
		util.WithoutReporting(a.ctx),
		a.info.ExecPath,
		[]string{"outdated", "-g", "--format", "json"},
		pnpmEnvs(),
		0, 1,
	)
	if err != nil {
		return nil, err
	}
	stdout := strings.TrimSpace(res.Stdout)
	stderr := strings.TrimSpace(res.Stderr)
	if res.ExitCode == 1 && stdout == "" && stderr != "" {
		return nil, fmt.Errorf("pnpm outdated failed: %s", util.StripANSI(stderr))
	}
	pkgs, parseErr := parsePnpmOutdated(res.Stdout, a.info.ID)
	if parseErr != nil {
		if stderr != "" {
			return nil, fmt.Errorf("pnpm outdated failed: %s", util.StripANSI(stderr))
		}
		return nil, parseErr
	}
	return pkgs, nil
}

func (a *Adapter) Search(string) ([]manager.Package, error) {
	return nil, fmt.Errorf("search not available for pnpm")
}

func (a *Adapter) ListVersions(manager.Package) ([]string, error) {
	return nil, fmt.Errorf("list versions not available for pnpm")
}

func (a *Adapter) Install(pkgs []manager.Package, opt manager.ActionOptions) (manager.ActionResult, error) {
	args, err := pnpmInstallArgs(pkgs, opt)
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	return a.runAction(args, "Installed pnpm package(s)")
}

func (a *Adapter) Uninstall(pkgs []manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
	args, err := pnpmRemoveArgs(pkgs)
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	return a.runAction(args, "Uninstalled pnpm package(s)")
}

func (a *Adapter) Update(pkgs []manager.Package, opt manager.ActionOptions) (manager.ActionResult, error) {
	args, err := pnpmUpdateArgs(pkgs, opt)
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	return a.runAction(args, "Updated pnpm package(s)")
}

func (a *Adapter) runAction(args []string, successMsg string) (manager.ActionResult, error) {
	res, err := util.Run(a.ctx, a.info.ExecPath, args, pnpmEnvs(actionEnv...))
	if err != nil {
		msg := util.StripANSI(res.Output())
		if msg == "" {
			msg = err.Error()
		}
		return manager.ErrorResult(msg), nil
	}
	return manager.SuccessResult(successMsg), nil
}

type pnpmListProject struct {
	Path         string                  `json:"path"`
	Dependencies map[string]pnpmDepEntry `json:"dependencies"`
}

type pnpmDepEntry struct {
	From    string `json:"from"`
	Version string `json:"version"`
	Path    string `json:"path"`
}

func parsePnpmInstalled(output string, managerID string) ([]manager.Package, string, map[string]string, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return []manager.Package{}, "", nil, nil
	}
	var projects []pnpmListProject
	if err := json.Unmarshal([]byte(trimmed), &projects); err != nil {
		// Older pnpm versions occasionally emit a single project object.
		var single pnpmListProject
		if singleErr := json.Unmarshal([]byte(trimmed), &single); singleErr != nil {
			return nil, "", nil, fmt.Errorf("parse pnpm list: %w", err)
		}
		projects = []pnpmListProject{single}
	}
	var (
		pkgs     []manager.Package
		root     string
		depPaths = make(map[string]string)
	)
	for _, proj := range projects {
		if root == "" && proj.Path != "" {
			root = proj.Path
		}
		for name, dep := range proj.Dependencies {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if p := strings.TrimSpace(dep.Path); p != "" {
				depPaths[name] = p
			}
			pkgs = append(pkgs, manager.Package{
				Name:      name,
				Version:   strings.TrimSpace(dep.Version),
				Manager:   managerID,
				Installed: true,
			})
		}
	}
	slices.SortFunc(pkgs, func(a, b manager.Package) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return pkgs, root, depPaths, nil
}

type pnpmOutdatedEntry struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Wanted  string `json:"wanted"`
}

func parsePnpmOutdated(output string, managerID string) ([]manager.Package, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" || trimmed == "{}" {
		return []manager.Package{}, nil
	}
	var entries map[string]pnpmOutdatedEntry
	if err := json.Unmarshal([]byte(trimmed), &entries); err != nil {
		return nil, fmt.Errorf("parse pnpm outdated: %w", err)
	}
	pkgs := make([]manager.Package, 0, len(entries))
	for name, entry := range entries {
		name = strings.TrimSpace(name)
		latest := strings.TrimSpace(entry.Latest)
		if latest == "" {
			latest = strings.TrimSpace(entry.Wanted)
		}
		if name == "" || latest == "" || latest == strings.TrimSpace(entry.Current) {
			continue
		}
		pkgs = append(pkgs, manager.Package{
			Name:          name,
			Version:       strings.TrimSpace(entry.Current),
			LatestVersion: latest,
			Manager:       managerID,
			Installed:     true,
			Outdated:      true,
		})
	}
	slices.SortFunc(pkgs, func(a, b manager.Package) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return pkgs, nil
}

func nodeModulesDir(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	if filepath.Base(root) == "node_modules" {
		return root
	}
	return filepath.Join(root, "node_modules")
}

func addDescriptions(pkgs []manager.Package, root string, depPaths map[string]string) {
	nm := nodeModulesDir(root)
	for i := range pkgs {
		if pkgs[i].Description != "" {
			continue
		}
		pkgDir := ""
		if depPaths != nil {
			pkgDir = depPaths[pkgs[i].Name]
		}
		if pkgDir == "" && nm != "" {
			pkgDir = filepath.Join(nm, pkgs[i].Name)
		}
		if pkgDir == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(pkgDir, "package.json"))
		if err != nil {
			continue
		}
		var manifest struct {
			Description string `json:"description"`
		}
		if err := json.Unmarshal(data, &manifest); err != nil {
			continue
		}
		pkgs[i].Description = strings.TrimSpace(manifest.Description)
	}
}

func pnpmInstallArgs(pkgs []manager.Package, opt manager.ActionOptions) ([]string, error) {
	args := []string{"add", "-g"}
	count := 0
	for _, pkg := range pkgs {
		name := strings.TrimSpace(pkg.Name)
		if name == "" {
			continue
		}
		spec := name
		if ver := strings.TrimSpace(opt.Version); ver != "" {
			spec = name + "@" + ver
		} else if !pkg.Installed && strings.TrimSpace(pkg.Version) != "" {
			spec = name + "@" + strings.TrimSpace(pkg.Version)
		}
		args = append(args, spec)
		count++
	}
	if count == 0 {
		return nil, fmt.Errorf("no pnpm package specified for install")
	}
	return args, nil
}

func pnpmUpdateArgs(pkgs []manager.Package, opt manager.ActionOptions) ([]string, error) {
	args := []string{"add", "-g"}
	count := 0
	for _, pkg := range pkgs {
		name := strings.TrimSpace(pkg.Name)
		if name == "" {
			continue
		}
		ver := strings.TrimSpace(opt.Version)
		if ver == "" {
			ver = strings.TrimSpace(pkg.LatestVersion)
		}
		if ver == "" {
			ver = "latest"
		}
		args = append(args, name+"@"+ver)
		count++
	}
	if count == 0 {
		return nil, fmt.Errorf("no pnpm package specified for update")
	}
	return args, nil
}

func pnpmRemoveArgs(pkgs []manager.Package) ([]string, error) {
	args := []string{"remove", "-g"}
	count := 0
	for _, pkg := range pkgs {
		name := strings.TrimSpace(pkg.Name)
		if name == "" {
			continue
		}
		args = append(args, name)
		count++
	}
	if count == 0 {
		return nil, fmt.Errorf("no pnpm package specified for uninstall")
	}
	return args, nil
}
