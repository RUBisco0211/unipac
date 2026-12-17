package adapters

import (
	"github.com/RUBisco0211/unipac/source/backend/adapters/brew"
	"github.com/RUBisco0211/unipac/source/backend/adapters/bun"
	"github.com/RUBisco0211/unipac/source/backend/adapters/cargo"
	"github.com/RUBisco0211/unipac/source/backend/adapters/golang"
	"github.com/RUBisco0211/unipac/source/backend/adapters/mas"
	"github.com/RUBisco0211/unipac/source/backend/adapters/npm"
	"github.com/RUBisco0211/unipac/source/backend/adapters/pip"
	"github.com/RUBisco0211/unipac/source/backend/adapters/pipx"
	"github.com/RUBisco0211/unipac/source/backend/adapters/pnpm"
	"github.com/RUBisco0211/unipac/source/backend/adapters/uvtool"
	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

func GetAdapterConstructors() []manager.AdapterConstructor {
	return []manager.AdapterConstructor{
		brew.NewAdapter,
		bun.NewAdapter,
		npm.NewAdapter,
		pip.NewAdapter,
		pipx.NewAdapter,
		pnpm.NewAdapter,
		cargo.NewAdapter,
		golang.NewAdapter,
		mas.NewAdapter,
		uvtool.NewAdapter,
	}
}
