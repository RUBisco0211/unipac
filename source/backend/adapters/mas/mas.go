package mas

import (
	"cmp"
	"context"
	"fmt"
	"runtime"
	"strconv"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/util"
)

type Adapter struct {
	ctx  context.Context
	info *manager.Info
}

func NewAdapter(ctx context.Context) manager.Adapter {
	return &Adapter{
		ctx: ctx,
		info: &manager.Info{
			ID:       "mas",
			Name:     "mas",
			Website:  "https://github.com/mas-cli/mas",
			ExecName: "mas",
			Capabilities: *manager.
				DefaultCapabilities().
				WithListOutdated(true).
				WithDetail(true).
				WithSearch(true).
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

// PackageID returns the Mac App Store's unique numeric ADAM ID for pkg,
// separating identity from the display Name (which is not unique on the store).
func (a Adapter) PackageID(pkg manager.Package) string {
	return cmp.Or(strings.TrimSpace(pkg.ID), strings.TrimSpace(pkg.Fullname), strings.TrimSpace(pkg.Name))
}

// WithContext returns a copy of the adapter whose commands run with ctx, so
// one action's output goes to that action's console.
func (a *Adapter) WithContext(ctx context.Context) manager.Adapter {
	clone := *a
	clone.ctx = ctx
	return &clone
}

func (a Adapter) Preflight() error {
	if runtime.GOOS != "darwin" {
		return fmt.Errorf("mas is only supported on macOS")
	}
	return manager.Preflight(a, a.ctx)
}

func (a Adapter) Setup() error {
	return nil
}

func masEnvs() []string {
	// Prevent mas from triggering background Spotlight re-indexing and noisy
	// warnings during inventory scans.
	return []string{"MAS_NO_AUTO_INDEX=1"}
}

func (a Adapter) ListInstalled() ([]manager.Package, error) {
	res, err := util.Run(util.WithoutReporting(a.ctx), a.info.ExecPath, []string{"list", "--json"}, masEnvs())
	if err != nil {
		return nil, err
	}
	return parseMasInstalled(res.Stdout, a.info.ID)
}

func (a Adapter) ListOutdated() ([]manager.Package, error) {
	// Keep the default --inaccurate mode to avoid triggering downloads or
	// interactive dialogs during background scans.
	res, err := util.Run(util.WithoutReporting(a.ctx), a.info.ExecPath, []string{"outdated", "--json", "--inaccurate"}, masEnvs())
	if err != nil {
		return nil, err
	}
	return parseMasOutdated(res.Stdout, a.info.ID)
}

func (a Adapter) Search(keyword string) ([]manager.Package, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, nil
	}
	res, err := util.Run(util.WithoutReporting(a.ctx), a.info.ExecPath, []string{"search", "--json", "--", keyword}, masEnvs())
	if err != nil {
		return nil, err
	}
	return parseMasSearch(res.Stdout, a.info.ID)
}

func (a Adapter) ListVersions(manager.Package) ([]string, error) {
	return nil, fmt.Errorf("list versions not available for mas")
}

func (a Adapter) Install(pkgs []manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
	resolved := a.resolvePackageIDs(pkgs, true)
	args, err := masActionArgs("install", resolved, false)
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	res, err := a.runElevatedAction(args, "Installed Mac App Store app(s)")
	if err != nil || res.Success {
		return res, err
	}
	// `mas install` only installs previously acquired apps; for free apps not
	// yet associated with the user's Apple ID, mas exits with "No downloads
	// initiated" and requires `mas get` to acquire and install them.
	if shouldFallbackToMasGet(res.Message) {
		getArgs, getErr := masActionArgs("get", resolved, false)
		if getErr == nil {
			return a.runElevatedAction(getArgs, "Installed Mac App Store app(s)")
		}
	}
	return res, nil
}

func shouldFallbackToMasGet(message string) bool {
	return strings.Contains(strings.ToLower(message), "no downloads initiated")
}

func (a Adapter) Update(pkgs []manager.Package, _ manager.ActionOptions) (manager.ActionResult, error) {
	args, err := masActionArgs("update", a.resolvePackageIDs(pkgs, false), false)
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	return a.runElevatedAction(args, "Updated Mac App Store app(s)")
}

func (a Adapter) Uninstall(pkgs []manager.Package, opt manager.ActionOptions) (manager.ActionResult, error) {
	args, err := masActionArgs("uninstall", a.resolvePackageIDs(pkgs, false), opt.DryRun)
	if err != nil {
		return manager.ErrorResult(err.Error()), nil
	}
	return a.runElevatedAction(args, "Uninstalled Mac App Store app(s)")
}

// resolvePackageIDs ensures each target carries a numeric App ID in both ID and
// Fullname even when called from an older persisted task retry that only saved Name.
func (a Adapter) resolvePackageIDs(pkgs []manager.Package, searchStore bool) []manager.Package {
	out := make([]manager.Package, len(pkgs))
	for i, pkg := range pkgs {
		if masNumericAppID(pkg) == "" && strings.TrimSpace(pkg.Name) != "" {
			if entry, ok := a.findInstalledByName(pkg.Name); ok {
				id := strconv.FormatInt(entry.AdamID, 10)
				pkg.ID = id
				pkg.Fullname = id
			} else if searchStore {
				if entry, ok := a.findStoreByName(pkg.Name); ok {
					id := strconv.FormatInt(entry.AdamID, 10)
					pkg.ID = id
					pkg.Fullname = id
				}
			}
		}
		out[i] = pkg
	}
	return out
}

func (a Adapter) findStoreByName(name string) (masStoreEntry, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return masStoreEntry{}, false
	}
	res, err := util.Run(util.WithoutReporting(a.ctx), a.info.ExecPath, []string{"search", "--json", "--", name}, masEnvs())
	if err != nil {
		return masStoreEntry{}, false
	}
	entries, err := decodeJSONStream[masStoreEntry](res.Stdout)
	if err != nil {
		return masStoreEntry{}, false
	}
	for _, entry := range entries {
		if entry.AdamID > 0 && strings.EqualFold(strings.TrimSpace(entry.Name), name) {
			return entry, true
		}
	}
	return masStoreEntry{}, false
}

func (a Adapter) runElevatedAction(args []string, successMsg string) (manager.ActionResult, error) {
	res, err := util.RunElevated(a.ctx, a.info.ExecPath, args, masEnvs())
	if err != nil {
		msg := util.StripANSI(res.Output())
		if msg == "" {
			msg = err.Error()
		}
		return manager.ErrorResult(msg), nil
	}
	return manager.SuccessResult(successMsg), nil
}

func masNumericAppID(pkg manager.Package) string {
	for _, candidate := range []string{pkg.ID, pkg.Fullname, pkg.Name} {
		if id := strings.TrimSpace(candidate); isDigits(id) {
			return id
		}
	}
	return ""
}

func masAppID(pkg manager.Package) string {
	return cmp.Or(masNumericAppID(pkg), strings.TrimSpace(pkg.ID), strings.TrimSpace(pkg.Fullname), strings.TrimSpace(pkg.Name))
}

func masActionArgs(subcommand string, pkgs []manager.Package, dryRun bool) ([]string, error) {
	args := []string{subcommand}
	if subcommand == "uninstall" && dryRun {
		args = append(args, "--dry-run")
	}
	count := 0
	for _, pkg := range pkgs {
		id := masAppID(pkg)
		if id == "" {
			continue
		}
		if !isDigits(id) {
			return nil, fmt.Errorf("invalid Mac App Store app ID %q for %s", id, subcommand)
		}
		args = append(args, id)
		count++
	}
	if count == 0 {
		return nil, fmt.Errorf("no Mac App Store app ID specified for %s", subcommand)
	}
	return args, nil
}
