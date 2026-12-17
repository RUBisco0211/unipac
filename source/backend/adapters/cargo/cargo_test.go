package cargo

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
// then runs body, so a test reads what the adapter asked cargo to do.
func fakeTool(t *testing.T, body string) (*Adapter, string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + calls + "'\n" + body + "\n"
	path := filepath.Join(dir, "cargo")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Adapter{ctx: context.Background(), info: &manager.Info{
		ID: "cargo", Name: "Cargo", ExecName: "cargo", ExecPath: path,
	}}, calls
}

func readCalls(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read the calls: %v", err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// `cargo install --list` prints "name vVERSION:" and then the binaries it
// installed, which are not packages; an install from a path carries the path in
// parentheses after the version, which is not part of the version either.
func TestParseCargoInstalled(t *testing.T) {
	output := `cargo-binstall v1.10.23:
    cargo-binstall
ripgrep v14.1.1:
    rg
my-tool v0.1.0 (/Users/me/src/my-tool):
    my-tool
`
	pkgs := parseCargoInstalled(output, "cargo")
	want := []string{"cargo-binstall@1.10.23", "ripgrep@14.1.1", "my-tool@0.1.0"}
	var got []string
	for _, pkg := range pkgs {
		got = append(got, pkg.Name+"@"+pkg.Version)
		if !pkg.Installed || pkg.Manager != "cargo" {
			t.Errorf("%q = %+v, want an installed cargo package", pkg.Name, pkg)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("packages = %v, want %v", got, want)
	}
}

// `cargo search` prints a TOML assignment per hit with the description behind a
// comment, then a note that is not a package.
func TestParseCargoSearch(t *testing.T) {
	output := `serde = "1.0.219"    # A generic serialization/deserialization framework
serde_json = "1.0.140"    # A JSON serialization file format
note: to learn more about a package, run ` + "`cargo info <name>`" + `
`
	pkgs := parseCargoSearch(output, "cargo")
	if len(pkgs) != 2 {
		t.Fatalf("packages = %+v, want two", pkgs)
	}
	first := pkgs[0]
	if first.Name != "serde" || first.Version != "1.0.219" ||
		first.Description != "A generic serialization/deserialization framework" {
		t.Errorf("first = %+v", first)
	}
	if first.Installed || first.Manager != "cargo" {
		t.Errorf("first = %+v, want a search hit", first)
	}
	if pkgs[1].Name != "serde_json" || pkgs[1].Description == "" {
		t.Errorf("second = %+v", pkgs[1])
	}
}

// equalArgs compares a list of command lines, which slices.Equal cannot: its
// elements are slices themselves.
func equalArgs(a, b [][]string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !slices.Equal(a[i], b[i]) {
			return false
		}
	}
	return true
}

// An install names the version it was asked for; a search result's own version
// is used when the caller named none, and a bare name only when there is
// nothing else, which is when cargo resolves the newest.
func TestCargoInstallArgsNameTheVersion(t *testing.T) {
	chosen := cargoInstallArgs([]manager.Package{{Name: "ripgrep"}}, manager.ActionOptions{Version: "14.0.0"})
	if want := [][]string{{"install", "ripgrep", "--version", "14.0.0"}}; !equalArgs(chosen, want) {
		t.Errorf("chosen version = %v", chosen)
	}

	found := cargoInstallArgs([]manager.Package{{Name: "ripgrep", Version: "14.1.1"}}, manager.ActionOptions{})
	if want := [][]string{{"install", "ripgrep", "--version", "14.1.1"}}; !equalArgs(found, want) {
		t.Errorf("search result = %v, want the version it was found at", found)
	}

	installed := cargoInstallArgs([]manager.Package{{Name: "ripgrep", Version: "14.1.1", Installed: true}}, manager.ActionOptions{})
	if want := [][]string{{"install", "ripgrep"}}; !equalArgs(installed, want) {
		t.Errorf("installed package = %v, want a bare name", installed)
	}

	two := cargoInstallArgs([]manager.Package{{Name: "a"}, {Name: "b"}}, manager.ActionOptions{})
	if len(two) != 2 || !slices.Equal(two[0], []string{"install", "a"}) || !slices.Equal(two[1], []string{"install", "b"}) {
		t.Errorf("one command per package = %v", two)
	}
}

// The installed list and the search both run one command; its stdout is what the
// parsers read.
func TestListingRunsTheCommands(t *testing.T) {
	a, calls := fakeTool(t, `case "$1" in
install) printf 'ripgrep v14.1.1:\n    rg\n' ;;
search) printf 'serde = "1.0.219"    # a framework\n' ;;
esac`)

	pkgs, err := a.ListInstalled()
	if err != nil || len(pkgs) != 1 || pkgs[0].Version != "14.1.1" {
		t.Fatalf("ListInstalled = %+v, %v", pkgs, err)
	}
	hits, err := a.Search("serde")
	if err != nil || len(hits) != 1 || hits[0].Name != "serde" {
		t.Fatalf("Search = %+v, %v", hits, err)
	}
	want := []string{"install --list", "search serde --limit 200"}
	if got := readCalls(t, calls); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

// A package whose install fails stops the rest of the batch, with cargo's own
// words as the result's message rather than the exit status alone.
func TestInstallStopsAtTheFirstFailure(t *testing.T) {
	a, calls := fakeTool(t, `case "$*" in
*broken*) echo "error: broken does not build"; exit 1 ;;
esac`)

	result, err := a.Install([]manager.Package{{Name: "ok"}, {Name: "broken"}, {Name: "never"}}, manager.ActionOptions{})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if result.Success || !strings.Contains(result.Message, "broken does not build") {
		t.Fatalf("result = %+v, want the build failure", result)
	}
	if got := readCalls(t, calls); len(got) != 2 {
		t.Errorf("calls = %v, want the two it reached", got)
	}
}

// Removing names one package per command, which is what cargo uninstall takes,
// and a failure is reported with what cargo printed.
func TestUninstallNamesThePackages(t *testing.T) {
	a, calls := fakeTool(t, "")
	if result, err := a.Uninstall([]manager.Package{{Name: "ripgrep"}, {Name: "fd"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("uninstall = %+v, %v", result, err)
	}
	if got, want := readCalls(t, calls), []string{"uninstall ripgrep", "uninstall fd"}; !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}

	failing, _ := fakeTool(t, `echo "error: permission denied"; exit 1`)
	result, err := failing.Uninstall([]manager.Package{{Name: "ripgrep"}}, manager.ActionOptions{})
	if err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if result.Success || !strings.Contains(result.Message, "permission denied") {
		t.Fatalf("result = %+v, want cargo's message", result)
	}
}

// Actions disable git terminal prompts so private or SSH dependencies fail fast
// instead of hanging for credentials.
func TestActionsRunNonInteractively(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), "env")
	a, _ := fakeTool(t, `printf 'GIT_TERMINAL_PROMPT=%s\n' "$GIT_TERMINAL_PROMPT" > '`+envFile+`'`)

	if result, err := a.Install([]manager.Package{{Name: "ripgrep"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("install = %+v, %v", result, err)
	}
	got, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	if want := "GIT_TERMINAL_PROMPT=0\n"; string(got) != want {
		t.Errorf("env = %q, want %q", string(got), want)
	}
}

// The capabilities are the design, so they are pinned: cargo lists and searches
// and installs, and does not claim the three things it cannot answer.
func TestCapabilities(t *testing.T) {
	info := NewAdapter(t.Context()).Info()
	caps := info.Capabilities
	if !caps.ListInstalled || !caps.Search || !caps.Install || !caps.Uninstall {
		t.Errorf("capabilities = %+v, want listing, search and the two actions", caps)
	}
	if caps.ListOutdated || caps.Update || caps.ListVersions {
		t.Errorf("capabilities = %+v, want outdated, update and versions off", caps)
	}
	if _, err := (Adapter{info: info}).ListOutdated(); err == nil {
		t.Error("an outdated list answered for a manager that does not offer it")
	}
	if _, err := (Adapter{info: info}).ListVersions(manager.Package{Name: "ripgrep"}); err == nil {
		t.Error("a version list answered for a manager that does not offer it")
	}
}
