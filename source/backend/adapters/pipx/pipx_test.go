package pipx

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
// then runs body, so a test reads what the adapter asked pipx to do.
func fakeTool(t *testing.T, body string) (*Adapter, string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + calls + "'\n" + body + "\n"
	path := filepath.Join(dir, "pipx")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Adapter{ctx: context.Background(), info: &manager.Info{
		ID: "pipx", Name: "Pipx", ExecName: "pipx", ExecPath: path,
	}}, calls
}

// fakeList is a pipx whose `list --json` prints output.
func fakeList(t *testing.T, output string) *Adapter {
	t.Helper()
	a, _ := fakeTool(t, `if [ "$1" = "list" ]; then
cat <<'EOF'
`+output+`
EOF
fi`)
	return a
}

// `pipx list --json` names each environment and, inside it, the project pipx
// installed there: that project is the package, not the environment's directory
// name.
func TestListInstalledReadsTheVenvs(t *testing.T) {
	a := fakeList(t, `{"venvs":{
  "ruff":{"metadata":{"main_package":{"package":"ruff","package_version":"0.8.0"}}},
  "zotero-mcp":{"metadata":{"main_package":{"package":"zotero-mcp-server","package_version":"0.2.2"}}}
}}`)

	pkgs, err := a.ListInstalled()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	byName := map[string]manager.Package{}
	for _, pkg := range pkgs {
		byName[pkg.Name] = pkg
		if !pkg.Installed || pkg.Manager != "pipx" {
			t.Errorf("%q = %+v, want an installed pipx package", pkg.Name, pkg)
		}
	}
	if len(pkgs) != 2 || byName["ruff"].Version != "0.8.0" {
		t.Fatalf("packages = %+v", pkgs)
	}
	if got := byName["zotero-mcp-server"]; got.Version != "0.2.2" {
		t.Errorf("the environment's name was used instead of the project's: %+v", got)
	}
}

// An environment whose metadata names no project falls back to the directory
// pipx made for it, so the row is not nameless.
func TestListInstalledFallsBackToTheVenvName(t *testing.T) {
	a := fakeList(t, `{"venvs":{"my-tool":{"metadata":{"main_package":{}}}}}`)

	pkgs, err := a.ListInstalled()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(pkgs) != 1 || pkgs[0].Name != "my-tool" || pkgs[0].Version != "" {
		t.Fatalf("packages = %+v, want the environment's name", pkgs)
	}
}

// pipx with nothing installed answers an empty map, which is an empty inventory
// rather than a failure; output that is not its JSON is a failure.
func TestListInstalledEmptyAndBroken(t *testing.T) {
	empty, err := fakeList(t, `{"venvs":{}}`).ListInstalled()
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty = %+v, %v", empty, err)
	}

	broken, _ := fakeTool(t, `echo "pipx: command not found"; exit 1`)
	if _, err := broken.ListInstalled(); err == nil {
		t.Fatal("a failed listing read as an empty inventory")
	}

	notJSON := fakeList(t, `venvs: none`)
	if _, err := notJSON.ListInstalled(); err == nil ||
		!strings.Contains(err.Error(), "failed to parse pipx list output") {
		t.Fatalf("error = %v, want a parse failure", err)
	}
}

// An install names the version it was asked for; a search result's own version
// is used when the caller named none, and a bare name only when there is
// nothing else.
func TestPipxPackageSpecsNameTheVersion(t *testing.T) {
	chosen := pipxPackageSpecs([]manager.Package{{Name: "ruff", Installed: true}}, manager.ActionOptions{Version: "0.9.1"})
	if want := []string{"ruff==0.9.1"}; !slices.Equal(chosen, want) {
		t.Errorf("chosen version = %v", chosen)
	}

	found := pipxPackageSpecs([]manager.Package{{Name: "ruff", Version: "0.8.0"}}, manager.ActionOptions{})
	if want := []string{"ruff==0.8.0"}; !slices.Equal(found, want) {
		t.Errorf("search result = %v", found)
	}

	installed := pipxPackageSpecs([]manager.Package{{Name: "ruff", Version: "0.8.0", Installed: true}}, manager.ActionOptions{})
	if want := []string{"ruff"}; !slices.Equal(installed, want) {
		t.Errorf("installed package = %v, want a bare name", installed)
	}
}

// Each action names one package per command, and a failure stops the rest with
// pipx's own words as the message.
func TestActionsRunOneCommandPerPackage(t *testing.T) {
	a, calls := fakeTool(t, "")

	if result, err := a.Install([]manager.Package{{Name: "ruff"}, {Name: "httpie", Version: "3.2.4"}},
		manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("install = %+v, %v", result, err)
	}
	if result, err := a.Uninstall([]manager.Package{{Name: "ruff"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("uninstall = %+v, %v", result, err)
	}
	if result, err := a.Update([]manager.Package{{Name: "ruff"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("update = %+v, %v", result, err)
	}

	want := []string{
		"install ruff",
		"install httpie==3.2.4",
		"uninstall ruff",
		"upgrade ruff",
	}
	if got := readCalls(t, calls); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestFailedActionStopsTheRest(t *testing.T) {
	a, calls := fakeTool(t, `case "$*" in
*broken*) echo "Error: broken is not a valid package"; exit 1 ;;
esac`)

	result, err := a.Install([]manager.Package{{Name: "broken"}, {Name: "never"}}, manager.ActionOptions{})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if result.Success || !strings.Contains(result.Message, "broken is not a valid package") {
		t.Fatalf("result = %+v, want pipx's message", result)
	}
	if got := readCalls(t, calls); len(got) != 1 {
		t.Errorf("calls = %v, want the failed one alone", got)
	}
}

// The capabilities are the design: pipx shows, installs, updates and removes
// what it manages, and does not advertise outdated, search or versions.
func TestCapabilities(t *testing.T) {
	info := NewAdapter(t.Context()).Info()
	caps := info.Capabilities
	if info.ID != "pipx" || !caps.ListInstalled || !caps.Install || !caps.Uninstall || !caps.Update {
		t.Errorf("info = %+v, want pipx's listing and actions", info)
	}
	if caps.ListOutdated || caps.Search || caps.ListVersions {
		t.Errorf("capabilities = %+v, want outdated, search and versions off", caps)
	}
	if _, err := (Adapter{info: info}).ListOutdated(); err == nil {
		t.Error("an outdated list answered for a manager that does not offer it")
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
