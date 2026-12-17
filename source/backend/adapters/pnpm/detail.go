package pnpm

import (
	"path/filepath"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/adapters/internal/npmregistry"
	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/util"
)

// Detail reads a package's facts from the npm registry and attaches the global
// install path reported by `pnpm root -g`.
func (a *Adapter) Detail(pkg manager.Package) (manager.Detail, error) {
	detail, err := npmregistry.Detail(a.ctx, pkg.Name, pkg.Version)
	if nm := a.globalNodeModules(); nm != "" && pkg.Name != "" {
		detail.Path = filepath.Join(nm, pkg.Name)
	}
	return detail, err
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
