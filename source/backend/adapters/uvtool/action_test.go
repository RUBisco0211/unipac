package uvtool

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

// fakeTool is the adapter pointed at a script that records its arguments and
// then runs body, so a test reads what the adapter asked uv to do.
func fakeTool(t *testing.T, body string) (*Adapter, string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + calls + "'\n" + body + "\n"
	path := filepath.Join(dir, "uv")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Adapter{ctx: context.Background(), info: &manager.Info{
		ID: managerID, Name: "UV Tool", ExecName: "uv", ExecPath: path,
	}}, calls
}

// The listing command is asked for the version specifiers and paths, and its
// answer becomes the inventory's rows under the manager's own ID.
func TestListInstalledReadsTheTools(t *testing.T) {
	a, calls := fakeTool(t, `if [ "$1" = "tool" ] && [ "$2" = "list" ]; then
printf 'ruff v0.8.0 (ruff==0.8.0) (CPython 3.12.7)\n  Path: /Users/example/.local/share/uv/tools/ruff\n'
fi`)

	pkgs, err := a.ListInstalled()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("packages = %+v", pkgs)
	}
	if got := pkgs[0]; got.Name != "ruff" || got.Version != "0.8.0" || got.Manager != managerID || !got.Installed {
		t.Errorf("package = %+v, want ruff 0.8.0 of %s", got, managerID)
	}
	want := []string{
		"tool list --show-version-specifiers --show-paths --show-python",
		// The descriptions come from the metadata in the tool directory, so the
		// listing asks where that is.
		"tool dir",
	}
	if got := readCalls(t, calls); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

// uv says it has nothing installed in words rather than with an empty table;
// that is an empty inventory, not a failure.
func TestListInstalledWithNoTools(t *testing.T) {
	a, _ := fakeTool(t, `echo "No tools installed"`)
	pkgs, err := a.ListInstalled()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(pkgs) != 0 {
		t.Fatalf("packages = %+v, want none", pkgs)
	}
}

// An install names the version it was asked for; a search result's own version
// is used when the caller named none, and a bare name only when there is
// nothing else.
func TestUVToolPackageSpecsNameTheVersion(t *testing.T) {
	chosen := uvToolPackageSpecs([]manager.Package{{Name: "ruff", Installed: true}}, manager.ActionOptions{Version: "0.9.1"})
	if want := []string{"ruff==0.9.1"}; !slices.Equal(chosen, want) {
		t.Errorf("chosen version = %v", chosen)
	}

	found := uvToolPackageSpecs([]manager.Package{{Name: "ruff", Version: "0.8.0"}}, manager.ActionOptions{})
	if want := []string{"ruff==0.8.0"}; !slices.Equal(found, want) {
		t.Errorf("search result = %v", found)
	}

	installed := uvToolPackageSpecs([]manager.Package{{Name: "ruff", Version: "0.8.0", Installed: true}}, manager.ActionOptions{})
	if want := []string{"ruff"}; !slices.Equal(installed, want) {
		t.Errorf("installed package = %v, want a bare name", installed)
	}
}

// Each tool is installed by a command of its own, since uv resolves one
// requirement at a time, and the whole list is attempted even when one fails.
func TestInstallRunsEveryToolAndAggregatesFailures(t *testing.T) {
	a, calls := fakeTool(t, `case "$*" in
*tool install bad*) echo "error: bad broke"; exit 1 ;;
esac`)

	result, err := a.Install([]manager.Package{{Name: "ok"}, {Name: "bad"}, {Name: "also-ok"}}, manager.ActionOptions{})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if result.Success {
		t.Fatal("a failed install reported success")
	}
	if !strings.Contains(result.Message, "bad: ") || !strings.Contains(result.Message, "bad broke") {
		t.Errorf("message = %q, want the failed tool named with its error", result.Message)
	}
	if got := readCalls(t, calls); len(got) != 3 {
		t.Errorf("calls = %v, want all three tools attempted", got)
	}

	// A clean run succeeds and says so.
	clean, _ := fakeTool(t, "")
	if result, err := clean.Install([]manager.Package{{Name: "ok"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("clean install = %+v, %v", result, err)
	}
}

// Updating and removing are one command with every name, and nothing to do is
// a success that says so rather than an empty command.
func TestUpdateAndUninstallNameTheTools(t *testing.T) {
	a, calls := fakeTool(t, "")

	if result, err := a.Update([]manager.Package{{Name: "ruff"}, {Name: "httpie"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("update = %+v, %v", result, err)
	}
	if result, err := a.Uninstall([]manager.Package{{Name: "ruff"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("uninstall = %+v, %v", result, err)
	}
	want := []string{"tool upgrade ruff httpie", "tool uninstall ruff"}
	if got := readCalls(t, calls); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}

	empty, _ := fakeTool(t, "")
	for _, run := range []func() (manager.ActionResult, error){
		func() (manager.ActionResult, error) { return empty.Update(nil, manager.ActionOptions{}) },
		func() (manager.ActionResult, error) { return empty.Uninstall(nil, manager.ActionOptions{}) },
		func() (manager.ActionResult, error) { return empty.Install(nil, manager.ActionOptions{}) },
	} {
		if result, err := run(); err != nil || !result.Success {
			t.Errorf("nothing to do = %+v, %v; want success", result, err)
		}
	}
}

// The commands run without uv's progress display, which would otherwise fill
// the console with frames that are not output.
func TestEnvKeepsUVQuiet(t *testing.T) {
	if !slices.Contains(uvToolEnv(), "UV_NO_PROGRESS=1") {
		t.Errorf("env = %v, want UV_NO_PROGRESS", uvToolEnv())
	}
}

func readCalls(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the calls: %v", err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}
