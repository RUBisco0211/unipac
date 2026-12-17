package brew

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

// A cask from an untrusted tap makes `brew list --cask --versions` fail as a
// whole; its --json form is the one that lists every cask anyway, so the adapter
// reads that and takes the linked version.
func TestParseCaskList(t *testing.T) {
	output := `{"formulae":[],"casks":[
		{"token":"android-platform-tools","versions":["36.0.2"],"pinned_version":null},
		{"token":"bettercmdtab","versions":["26.7,20260813144806"],"pinned_version":null},
		{"token":"flux-markdown","versions":["1.2.0"],"pinned_version":null}
	]}`
	casks, err := parseCaskList(output)
	if err != nil {
		t.Fatalf("parseCaskList: %v", err)
	}
	if len(casks) != 3 {
		t.Fatalf("casks = %d, want 3: %+v", len(casks), casks)
	}
	for _, want := range []struct{ name, version string }{
		{"android-platform-tools", "36.0.2"},
		{"bettercmdtab", "26.7,20260813144806"},
		{"flux-markdown", "1.2.0"},
	} {
		var found *manager.Package
		for i := range casks {
			if casks[i].Name == want.name {
				found = &casks[i]
			}
		}
		if found == nil {
			t.Fatalf("%s is missing from %+v", want.name, casks)
		}
		if found.Version != want.version {
			t.Errorf("%s version = %q, want %q", want.name, found.Version, want.version)
		}
		if !found.Installed {
			t.Errorf("%s = %+v, want an installed package", want.name, found)
		}
	}
}

// The line parser takes the name and the linked version: a package with an older
// version still installed used to come out as one version holding both.
func TestLineParserTakesTheLinkedVersion(t *testing.T) {
	a := &Adapter{ctx: context.Background(), info: &manager.Info{ID: "brew"}}
	parse := a.lineParserFunc()

	pkg, err := parse("aom 3.14.1 3.15.3")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if pkg.Name != "aom" || pkg.Version != "3.15.3" {
		t.Fatalf("package = %+v, want aom at 3.15.3", pkg)
	}
	if !pkg.Installed || pkg.Manager != "brew" {
		t.Errorf("package = %+v, want an installed formula of brew", pkg)
	}

	one, err := parse("mole 1.68.0")
	if err != nil || one.Version != "1.68.0" {
		t.Fatalf("package = %+v, %v", one, err)
	}

	if _, err := parse("aom"); err == nil {
		t.Error("a line without a version parsed")
	}
}

// Homebrew installs a cask with --cask and a formula without; the split follows
// what the names resolved to, not a field on the package.
func TestSplitBrewPackageNamesRoutesCasks(t *testing.T) {
	pkgs := []manager.Package{{Name: "mole"}, {Name: "flux-markdown"}, {Name: "wget"}}
	formulas, casks := splitBrewPackageNames(pkgs, map[string]bool{"flux-markdown": true})
	if want := []string{"mole", "wget"}; !slices.Equal(formulas, want) {
		t.Errorf("formulas = %v, want %v", formulas, want)
	}
	if want := []string{"flux-markdown"}; !slices.Equal(casks, want) {
		t.Errorf("casks = %v, want %v", casks, want)
	}
}

// Homebrew publishes one version per formula, so it does not advertise version
// lookup: a choice of one is not a choice, and the interface shows no picker.
func TestVersionLookupIsNotOffered(t *testing.T) {
	a := &Adapter{ctx: context.Background(), info: &manager.Info{ID: "brew"}}
	if a.Info().Capabilities.ListVersions {
		t.Fatal("brew advertises version lookup")
	}
	if _, err := a.ListVersions(manager.Package{Name: "mole"}); err == nil {
		t.Error("ListVersions answered for a manager that does not offer it")
	}
}

// One `brew info --json=v2` describes the hits of a search: a formula by its
// name, a cask by its token, which is what `brew search` printed.
func TestSearchResultsTakeTheirFactsFromOneInfo(t *testing.T) {
	const info = `{
	  "formulae": [{"name": "ripgrep", "desc": "line-oriented search tool", "versions": {"stable": "14.1.1"}}],
	  "casks": [{"token": "flux-markdown", "desc": "markdown editor", "version": "1.2.0"}]
	}`
	lookup := parseBrewInfo(info)
	if got := lookup["ripgrep"]; got.version != "14.1.1" || got.desc != "line-oriented search tool" {
		t.Errorf("formula = %+v", got)
	}
	if got := lookup["flux-markdown"]; got.version != "1.2.0" || got.desc != "markdown editor" {
		t.Errorf("cask = %+v", got)
	}

	pkgs := buildSearchResults([]searchEntry{{Name: "ripgrep"}, {Name: "unanswered"}}, lookup)
	if len(pkgs) != 2 {
		t.Fatalf("packages = %+v", pkgs)
	}
	if pkgs[0].Version != "14.1.1" || pkgs[0].Description == "" || pkgs[0].Manager != "brew" {
		t.Errorf("hit = %+v, want the info's facts", pkgs[0])
	}
	// A name brew did not describe is still a hit, with nothing claimed about it.
	if pkgs[1].Name != "unanswered" || pkgs[1].Version != "" || pkgs[1].Description != "" {
		t.Errorf("undescribed hit = %+v", pkgs[1])
	}

	// An answer that is not the JSON is no details at all rather than a failure.
	if lookup := parseBrewInfo("Error: unknown formula"); lookup != nil {
		t.Errorf("lookup = %v, want none", lookup)
	}
}

// fakeTool is the adapter pointed at a script that records its arguments and
// then runs body, so a test reads what the adapter asked brew to do.
func fakeTool(t *testing.T, body string) (*Adapter, string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + calls + "'\n" + body + "\n"
	path := filepath.Join(dir, "brew")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Adapter{ctx: context.Background(), info: &manager.Info{
		ID: "brew", Name: "Homebrew", ExecName: "brew", ExecPath: path,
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

// A cask takes --cask and a formula does not, and the split is read from the
// cask list rather than from the row: both are the same kind of package to the
// interface.
func TestActionsSplitCasksFromFormulae(t *testing.T) {
	a, calls := fakeTool(t, `case "$1" in
list) printf '{"formulae":[],"casks":[{"token":"flux-markdown","versions":["1.2.0"]}]}\n' ;;
esac`)

	pkgs := []manager.Package{
		{Name: "mole", Installed: true},
		{Name: "flux-markdown", Installed: true},
	}
	if result, err := a.Install(pkgs, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("install = %+v, %v", result, err)
	}
	if result, err := a.Uninstall(pkgs, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("uninstall = %+v, %v", result, err)
	}

	want := []string{
		"list --cask --versions --json",
		"install mole",
		"install --cask flux-markdown",
		"list --cask --versions --json",
		"uninstall mole",
		"uninstall --cask flux-markdown",
	}
	if got := readCalls(t, calls); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

// A failed install is the adapter's result with brew's own words, stripped of
// the escape sequences it uses when it colors a pipe.
func TestFailedActionKeepsBrewsWords(t *testing.T) {
	a, _ := fakeTool(t, `printf '\033[31mError: No available formula\033[0m\n' >&2; exit 1`)
	result, err := a.Install([]manager.Package{{Name: "nope", Installed: true}}, manager.ActionOptions{})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if result.Success || !strings.Contains(result.Message, "No available formula") {
		t.Fatalf("result = %+v, want brew's message", result)
	}
	if strings.ContainsRune(result.Message, 0x1b) {
		t.Errorf("the message kept its escape sequence: %q", result.Message)
	}
}

// Actions disable Homebrew's ask mode and interactive prompts so an install or
// upgrade never stalls waiting for a y/N answer.
func TestActionsRunNonInteractively(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), "env")
	a, _ := fakeTool(t, `if [ "$1" = "install" ]; then
printf 'HOMEBREW_NO_ASK=%s\nNONINTERACTIVE=%s\nGIT_TERMINAL_PROMPT=%s\n' \
  "$HOMEBREW_NO_ASK" "$NONINTERACTIVE" "$GIT_TERMINAL_PROMPT" > '`+envFile+`'
fi`)

	if result, err := a.Install([]manager.Package{{Name: "mole", Installed: true}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("install = %+v, %v", result, err)
	}
	got, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	want := "HOMEBREW_NO_ASK=1\nNONINTERACTIVE=1\nGIT_TERMINAL_PROMPT=0\n"
	if string(got) != want {
		t.Errorf("env = %q, want %q", string(got), want)
	}
}
