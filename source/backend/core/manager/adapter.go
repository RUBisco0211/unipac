package manager

import (
	"context"
	"fmt"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/util"
)

type ActionResult struct {
	Success bool   `json:"success,omitempty"`
	Message string `json:"message,omitempty"`
}

func SuccessResult(msg string) ActionResult {
	return ActionResult{
		Success: true,
		Message: msg,
	}
}

// ErrorResult creates an unsuccessful ActionResult with the given message
func ErrorResult(msg string) ActionResult {
	return ActionResult{
		Success: false,
		Message: msg,
	}
}

// ActionOptions contains optional package action flags.
type ActionOptions struct {
	Version string `json:"version,omitempty"`
	DryRun  bool   `json:"dry_run,omitempty"`
	Verbose bool   `json:"verbose,omitempty"`
}

type Adapter interface {
	Info() *Info

	Preflight() error
	Setup() error

	Detail(pkg Package) (Detail, error)
	ListInstalled() ([]Package, error)
	ListOutdated() ([]Package, error)
	Search(keyword string) ([]Package, error)
	Install(names []Package, opt ActionOptions) (ActionResult, error)
	Uninstall(names []Package, opt ActionOptions) (ActionResult, error)
	Update(names []Package, opt ActionOptions) (ActionResult, error)
	ListVersions(pkg Package) ([]string, error)
}

// ContextualAdapter is implemented by an adapter that can run one action with
// its own context. The registry binds the action's context before calling it,
// so what the action's commands print reaches that action's console and not a
// later one's.
type ContextualAdapter interface {
	WithContext(ctx context.Context) Adapter
}

// IdentifiableAdapter is implemented by an adapter whose packages carry a
// manager-scoped unique identifier distinct from their display Name (for
// example, numeric App Store IDs in mas). Adapters that do not implement it
// default to Package.CanonicalID() (ID or Name).
type IdentifiableAdapter interface {
	PackageID(pkg Package) string
}

// PackageID returns the manager-scoped unique identifier for pkg according to a.
func PackageID(a Adapter, pkg Package) string {
	if a != nil {
		if idAdp, ok := a.(IdentifiableAdapter); ok {
			if id := strings.TrimSpace(idAdp.PackageID(pkg)); id != "" {
				return id
			}
		}
	}
	return pkg.CanonicalID()
}

// AdapterConstructor builds one adapter. It must stay cheap and free of I/O:
// the registry calls it for every manager on each settings change, and runs
// Preflight separately for the managers that actually need checking.
type AdapterConstructor func(ctx context.Context) Adapter

func Preflight(a Adapter, ctx context.Context) error {
	return PreflightWithArgs(a, ctx, []string{"--version"})
}

// PreflightWithArgs resolves and probes a manager's executable using custom
// version arguments (for tools such as `go version` that do not accept
// `--version`).
func PreflightWithArgs(a Adapter, ctx context.Context, versionArgs []string) error {
	info := a.Info()
	// A configured executable is the user's choice: it is checked as given and
	// never replaced by one found on PATH, so a typo shows up as unavailable
	// instead of silently running a different binary.
	if info.ExecPath != "" {
		version, err := util.CommandVersion(ctx, info.ExecPath, versionArgs)
		if err != nil {
			return fmt.Errorf("%s is not usable at %s: %w", info.ID, info.ExecPath, err)
		}
		info.Version = version
		return nil
	}

	path, err := util.GetExecPath(info.ExecName)
	if err != nil {
		return fmt.Errorf("%s not found: %w", info.ID, err)
	}
	info.ExecPath = path
	version, err := util.CommandVersion(ctx, info.ExecPath, versionArgs)
	if err != nil {
		return fmt.Errorf("%s not available: %w", info.ID, err)
	}
	info.Version = version
	return nil
}
