package pnpm

import (
	"path/filepath"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/adapters/internal/npmregistry"
	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/util"
)

// Detail reads a package's facts from the npm registry and attaches the concrete
// global install path reported by `pnpm list -g --depth=0 --json` (falling back
// to `pnpm root -g`).
func (a *Adapter) Detail(pkg manager.Package) (manager.Detail, error) {
	detail, err := npmregistry.Detail(a.ctx, pkg.Name, pkg.Version)
	if pkg.Installed && pkg.Name != "" {
		if concrete := a.concretePackagePath(pkg.Name); concrete != "" {
			detail.Path = concrete
		} else if nm := a.globalNodeModules(); nm != "" {
			detail.Path = filepath.Join(nm, pkg.Name)
		}
	}
	return detail, err
}

func (a *Adapter) concretePackagePath(name string) string {
	res, err := util.Run(
		util.WithoutReporting(a.ctx),
		a.info.ExecPath,
		[]string{"list", "-g", "--depth=0", "--json"},
		pnpmEnvs(),
	)
	if err != nil {
		return ""
	}
	_, _, depPaths, err := parsePnpmInstalled(res.Stdout, a.info.ID)
	if err != nil || depPaths == nil {
		return ""
	}
	return depPaths[name]
}

func (a *Adapter) globalNodeModules() string {
	res, err := util.Run(
		util.WithoutReporting(a.ctx),
		a.info.ExecPath,
		[]string{"root", "-g"},
		pnpmEnvs(),
	)
	if err != nil {
		return ""
	}
	return nodeModulesDir(strings.TrimSpace(res.Stdout))
}
