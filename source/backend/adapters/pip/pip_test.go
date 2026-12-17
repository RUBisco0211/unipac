package pip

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
// then runs body, so a test reads what the adapter asked pip to do.
func fakeTool(t *testing.T, body string) (*Adapter, string) {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> '" + calls + "'\n" + body + "\n"
	path := filepath.Join(dir, "pip")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Adapter{ctx: context.Background(), info: &manager.Info{
		ID: "pip", Name: "Pip", ExecName: "pip", ExecPath: path,
	}}, calls
}

func adapter(t *testing.T) *Adapter {
	t.Helper()
	return &Adapter{ctx: context.Background(), info: &manager.Info{ID: "pip"}}
}

// `pip list --format=json --verbose` answers an array with each package's
// location; the listing turns it into the inventory's rows.
func TestListInstalledReadsTheJSON(t *testing.T) {
	a, calls := fakeTool(t, `if [ "$1" = "list" ]; then
cat <<'EOF'
[{"name":"requests","version":"2.31.0","location":"","installer":"pip"},
 {"name":"pip","version":"26.2.1","location":"","installer":"pip"}]
EOF
fi`)

	pkgs, err := a.ListInstalled()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(pkgs) != 2 || pkgs[0].Name != "requests" || pkgs[0].Version != "2.31.0" {
		t.Fatalf("packages = %+v", pkgs)
	}
	for _, pkg := range pkgs {
		if !pkg.Installed || pkg.Manager != "pip" || pkg.Outdated {
			t.Errorf("%q = %+v, want an installed pip package with nothing else", pkg.Name, pkg)
		}
	}
	if got, want := readCalls(t, calls), []string{"list --format=json --verbose"}; !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}

	// A pip that cannot answer is an error, not an empty inventory.
	broken, _ := fakeTool(t, `echo "ERROR: invalid choice: 'list'" >&2; exit 2`)
	if _, err := broken.ListInstalled(); err == nil {
		t.Fatal("a failed listing read as an empty inventory")
	}
}

// `pip list --outdated --format=json` names the version the registry has, and
// the rows it makes are the outdated ones.
func TestListOutdatedReadsTheJSON(t *testing.T) {
	a, calls := fakeTool(t, `if [ "$1" = "list" ]; then
printf '[{"name":"requests","version":"2.31.0","latest_version":"2.32.5","latest_filetype":"wheel"}]\n'
fi`)

	pkgs, err := a.ListOutdated()
	if err != nil {
		t.Fatalf("outdated: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("packages = %+v", pkgs)
	}
	got := pkgs[0]
	if got.Name != "requests" || got.Version != "2.31.0" || got.LatestVersion != "2.32.5" ||
		!got.Outdated || !got.Installed {
		t.Errorf("package = %+v, want requests 2.31.0 -> 2.32.5", got)
	}
	if got, want := readCalls(t, calls), []string{"list --outdated --format=json"}; !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

// A pip that prints something that is not its JSON is an error with the reason,
// not an empty inventory.
func TestListInstalledReportsUnreadableOutput(t *testing.T) {
	a, _ := fakeTool(t, `echo "WARNING: Package(s) not found"`)
	if _, err := a.ListInstalled(); err == nil ||
		!strings.Contains(err.Error(), "failed to parse pip installed output") {
		t.Fatalf("error = %v, want a parse failure", err)
	}
}

// An install names the version it was asked for; a search result's own version
// is used when the caller named none, and a bare name only when there is
// nothing else, which is when pip resolves the newest.
func TestPipPackageSpecsNameTheVersion(t *testing.T) {
	cases := []struct {
		name string
		pkg  manager.Package
		opt  manager.ActionOptions
		want string
	}{
		{"chosen version", manager.Package{Name: "requests"}, manager.ActionOptions{Version: "2.32.5"}, "requests==2.32.5"},
		{"search result", manager.Package{Name: "requests", Version: "2.31.0"}, manager.ActionOptions{}, "requests==2.31.0"},
		{"installed package", manager.Package{Name: "requests", Version: "2.31.0", Installed: true}, manager.ActionOptions{}, "requests"},
	}
	for _, tc := range cases {
		if got := pipPackageSpecs([]manager.Package{tc.pkg}, tc.opt); !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s: specs = %v, want %s", tc.name, got, tc.want)
		}
	}
}

// The three actions are one command each, and removing is the one that needs
// pip's confirmation flag.
func TestActionsRunOneCommandEach(t *testing.T) {
	a, calls := fakeTool(t, "")

	if result, err := a.Install([]manager.Package{{Name: "requests"}, {Name: "httpx", Version: "0.28.1"}},
		manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("install = %+v, %v", result, err)
	}
	if result, err := a.Uninstall([]manager.Package{{Name: "requests"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("uninstall = %+v, %v", result, err)
	}
	if result, err := a.Update([]manager.Package{{Name: "requests"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("update = %+v, %v", result, err)
	}

	want := []string{
		"install requests httpx==0.28.1",
		"uninstall -y requests",
		"install --upgrade requests",
	}
	if got := readCalls(t, calls); !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

// A failing action is a result whose message is pip's own words: the task ends
// failed, and the console has something to show.
func TestFailedActionKeepsPipsWords(t *testing.T) {
	a, _ := fakeTool(t, `echo "ERROR: No matching distribution found for nothere" >&2; exit 1`)
	result, err := a.Install([]manager.Package{{Name: "nothere"}}, manager.ActionOptions{})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
	if result.Success || !strings.Contains(result.Message, "No matching distribution") {
		t.Fatalf("result = %+v, want pip's message", result)
	}
}

// Actions disable interactive input in pip and git so credential or confirmation
// prompts fail fast instead of stalling.
func TestActionsRunNonInteractively(t *testing.T) {
	envFile := filepath.Join(t.TempDir(), "env")
	a, _ := fakeTool(t, `printf 'PIP_NO_INPUT=%s\nGIT_TERMINAL_PROMPT=%s\n' \
  "$PIP_NO_INPUT" "$GIT_TERMINAL_PROMPT" > '`+envFile+`'`)

	if result, err := a.Install([]manager.Package{{Name: "requests"}}, manager.ActionOptions{}); err != nil || !result.Success {
		t.Fatalf("install = %+v, %v", result, err)
	}
	got, err := os.ReadFile(envFile)
	if err != nil {
		t.Fatalf("read env: %v", err)
	}
	want := "PIP_NO_INPUT=1\nGIT_TERMINAL_PROMPT=0\n"
	if string(got) != want {
		t.Errorf("env = %q, want %q", string(got), want)
	}
}

// `pip show` prints one fact per line, may continue a value on indented lines,
// and its location is where the copy lives.
func TestParseShow(t *testing.T) {
	output := `Name: requests
Version: 2.31.0
Summary: Python HTTP for Humans.
Home-page: https://requests.readthedocs.io
Author: Kenneth Reitz
Author-email: Kenneth Reitz <me@kennethreitz.org>
License: Copyright (c) 2013 Kenneth Reitz
        Licensed under the Apache License, Version 2.0
Location: /opt/homebrew/lib/python3.14/site-packages
Requires: certifi, charset-normalizer, idna, urllib3
`

	detail := parseShow(output, manager.Package{Name: "requests", Version: "0"})
	if detail.Name != "requests" || detail.Version != "2.31.0" {
		t.Errorf("name/version = %q %q", detail.Name, detail.Version)
	}
	if detail.Summary != "Python HTTP for Humans." || detail.Homepage != "https://requests.readthedocs.io" {
		t.Errorf("facts = %+v", detail)
	}
	if detail.Publisher != "Kenneth Reitz" {
		t.Errorf("publisher = %q", detail.Publisher)
	}
	if !strings.Contains(detail.License, "Apache License") || !strings.HasPrefix(detail.License, "Copyright") {
		t.Errorf("the continuation line was dropped from the license: %q", detail.License)
	}
	if want := "/opt/homebrew/lib/python3.14/site-packages/requests"; detail.Path != want {
		t.Errorf("path = %q, want %q", detail.Path, want)
	}
}

// A package that declares only an address has that as its publisher, and one
// that declares only a license expression has that as its license: PEP 639
// package metadata names them this way.
func TestParseShowFallsBackToEmailAndExpression(t *testing.T) {
	output := `Name: agentseek
Version: 0.1.6
Author-email: Chojan Shang <psiace@apache.org>
License-Expression: MIT
`
	detail := parseShow(output, manager.Package{Name: "agentseek"})
	if detail.Publisher != "Chojan Shang" {
		t.Errorf("publisher = %q", detail.Publisher)
	}
	if detail.License != "MIT" {
		t.Errorf("license = %q", detail.License)
	}
}

func TestEmailName(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"Chojan Shang <psiace@apache.org>", "Chojan Shang"},
		{"psiace@apache.org", "psiace@apache.org"},
		{" Chojan Shang ", "Chojan Shang"},
		{"", ""},
	} {
		if got := emailName(tc.in); got != tc.want {
			t.Errorf("emailName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// The capabilities are the design: pip lists, searches nothing, and shows a
// page; only search and a version list are off.
func TestCapabilities(t *testing.T) {
	info := NewAdapter(t.Context()).Info()
	caps := info.Capabilities
	if info.ID != "pip" || !caps.ListInstalled || !caps.ListOutdated || !caps.Install ||
		!caps.Uninstall || !caps.Update || !caps.Detail {
		t.Errorf("info = %+v, want pip's listings, actions and page", info)
	}
	if caps.Search || caps.ListVersions {
		t.Errorf("capabilities = %+v, want search and versions off", caps)
	}
	if _, err := (&Adapter{info: info}).Search("requests"); err == nil {
		t.Error("search answered for a manager that does not offer it")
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
