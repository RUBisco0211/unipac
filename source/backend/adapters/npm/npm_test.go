package npm

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

// An update installs the version the scan found, not whatever latest is by the
// time it runs, so the row the user acted on and the task agree.
func TestUpdateSpecsNameTheVersion(t *testing.T) {
	pkgs := []manager.Package{
		{Name: "@quasar/cli", Manager: "npm", Installed: true, Version: "5.0.4", LatestVersion: "5.0.9"},
		{Name: "bun", Manager: "npm", Installed: true, Version: "1.4.2", LatestVersion: "1.4.4"},
	}
	got := updateSpecs(pkgs, manager.ActionOptions{})
	want := []string{"@quasar/cli@5.0.9", "bun@1.4.4"}
	if !slices.Equal(got, want) {
		t.Fatalf("specs = %v, want %v", got, want)
	}
}

// A caller that chose a version keeps it; the scan's answer does not override.
func TestUpdateSpecsPreferTheRequestedVersion(t *testing.T) {
	pkgs := []manager.Package{{Name: "bun", Manager: "npm", Installed: true, LatestVersion: "1.4.4"}}
	got := updateSpecs(pkgs, manager.ActionOptions{Version: "1.2.0"})
	if want := []string{"bun@1.2.0"}; !slices.Equal(got, want) {
		t.Fatalf("specs = %v, want %v", got, want)
	}
}

// Without a version from either source the update asks for latest, which is
// what npm resolves on its own, rather than a bare name.
func TestUpdateSpecsFallBackToLatest(t *testing.T) {
	pkgs := []manager.Package{{Name: "bun", Manager: "npm", Installed: true}}
	got := updateSpecs(pkgs, manager.ActionOptions{})
	if want := []string{"bun@latest"}; !slices.Equal(got, want) {
		t.Fatalf("specs = %v, want %v", got, want)
	}
}

// `npm view <name> versions --json` answers an array for a package with more
// than one version and a bare string for one published once. Both are the list,
// in npm's order: sorting it is the picker's job, not the adapter's.
func TestParseVersions(t *testing.T) {
	cases := []struct {
		name  string
		stdin string
		want  []string
	}{
		{
			name:  "every version, oldest first",
			stdin: `["1.0.0","1.1.0","2.0.0-rc.1"]`,
			want:  []string{"1.0.0", "1.1.0", "2.0.0-rc.1"},
		},
		{
			name:  "a single version",
			stdin: `"1.0.0"`,
			want:  []string{"1.0.0"},
		},
	}
	for _, tc := range cases {
		got, err := parseVersions([]byte(tc.stdin))
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: versions = %v, want %v", tc.name, got, tc.want)
		}
	}

	if _, err := parseVersions([]byte("npm error E404")); err == nil {
		t.Error("an error page parsed as a version list")
	}
}

// An install names the version it was asked for; a search result's own version
// is used when the caller named none, and a bare name only when there is
// nothing else.
func TestNpmPackageSpecsNameTheVersion(t *testing.T) {
	chosen := npmPackageSpecs([]manager.Package{{Name: "bun"}}, manager.ActionOptions{Version: "1.2.0"})
	if want := []string{"bun@1.2.0"}; !slices.Equal(chosen, want) {
		t.Errorf("chosen version = %v", chosen)
	}

	found := npmPackageSpecs([]manager.Package{{Name: "bun", Version: "1.1.0"}}, manager.ActionOptions{})
	if want := []string{"bun@1.1.0"}; !slices.Equal(found, want) {
		t.Errorf("search result = %v", found)
	}

	installed := npmPackageSpecs([]manager.Package{{Name: "bun", Version: "1.1.0", Installed: true}}, manager.ActionOptions{})
	if want := []string{"bun"}; !slices.Equal(installed, want) {
		t.Errorf("installed package = %v, want a bare name", installed)
	}
}

// fakeTool is the adapter pointed at a script that records its arguments and
// then runs body, so a test reads what the adapter asked npm to do.
func fakeTool(t *testing.T, body string) (*Adapter, string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + calls + "'\n" + body + "\n"
	path := filepath.Join(dir, "npm")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Adapter{ctx: context.Background(), info: &manager.Info{
		ID: "npm", Name: "NPM", ExecName: "npm", ExecPath: path,
	}}, calls
}

// The actions go to the global tree, an update installs the version it chose
// rather than running `npm update`, and removing names the packages.
func TestActionsUseTheGlobalTree(t *testing.T) {
	a, calls := fakeTool(t, "")

	if result, err := a.Install([]manager.Package{{Name: "bun", Version: "1.4.4"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("install = %+v, %v", result, err)
	}
	if result, err := a.Update([]manager.Package{{Name: "typescript", LatestVersion: "6.0.0"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("update = %+v, %v", result, err)
	}
	if result, err := a.Uninstall([]manager.Package{{Name: "@quasar/cli"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("uninstall = %+v, %v", result, err)
	}

	want := []string{
		"install -g bun@1.4.4",
		"install -g typescript@6.0.0",
		"uninstall -g @quasar/cli",
	}
	data, err := os.ReadFile(calls)
	if err != nil {
		t.Fatalf("read the calls: %v", err)
	}
	if got := strings.Split(strings.TrimSpace(string(data)), "\n"); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

// A failing action is a result whose message is npm's own words: the task ends
// failed, and the console has something to show.
func TestFailedActionKeepsNpmsWords(t *testing.T) {
	a, _ := fakeTool(t, `echo "npm error 404 Not Found - GET https://registry.npmjs.org/nope"; exit 1`)
	result, err := a.Install([]manager.Package{{Name: "nope"}}, manager.ActionOptions{})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if result.Success || !strings.Contains(result.Message, "404 Not Found") {
		t.Fatalf("result = %+v, want npm's message", result)
	}
}

// Actions auto-confirm npm prompts and advertise CI mode so lifecycle scripts
// and git dependencies do not block on interactive input.
func TestActionsRunNonInteractively(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), "env")
	a, _ := fakeTool(t, `printf 'npm_config_yes=%s\nCI=%s\nGIT_TERMINAL_PROMPT=%s\n' \
  "$npm_config_yes" "$CI" "$GIT_TERMINAL_PROMPT" > '`+envFile+`'`)

	if result, err := a.Install([]manager.Package{{Name: "bun"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("install = %+v, %v", result, err)
	}
	got, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	want := "npm_config_yes=true\nCI=true\nGIT_TERMINAL_PROMPT=0\n"
	if string(got) != want {
		t.Errorf("env = %q, want %q", string(got), want)
	}
}
