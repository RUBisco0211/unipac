package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/tasks"
	"github.com/RUBisco0211/unipac/source/backend/util"
)

// The About section links the project's home; the constant must not drift from
// the repository the code is actually pushed to. A checkout may name it over
// https or ssh, which are the same repository.
func TestAppRepositoryIsTheRemote(t *testing.T) {
	out, err := exec.Command("git", "remote", "get-url", "origin").Output()
	if err != nil {
		t.Skipf("no git origin on this machine: %v", err)
	}
	remote := repoPath(string(out))
	if want := repoPath(appRepository); remote != want {
		t.Errorf("origin names %q, appRepository %q", remote, want)
	}
}

// repoPath is the owner/repo part of a git remote, in https, ssh or scp form.
func repoPath(remote string) string {
	remote = strings.TrimSuffix(strings.TrimSpace(remote), ".git")
	if _, rest, ok := strings.Cut(remote, "://"); ok {
		if at := strings.Index(rest, "@"); at >= 0 {
			rest = rest[at+1:]
		}
		if _, path, ok := strings.Cut(rest, "/"); ok {
			return path
		}
		return ""
	}
	if at := strings.LastIndex(remote, "@"); at >= 0 {
		rest := remote[at+1:]
		if _, path, ok := strings.Cut(rest, ":"); ok {
			return path
		}
	}
	return ""
}

// An install records the version it goes to. A search result is not installed,
// so it carries that version in Version and has no latest of its own.
func TestTaskVersions(t *testing.T) {
	cases := []struct {
		name      string
		kind      tasks.Kind
		pkg       manager.Package
		opt       manager.ActionOptions
		old, next string
	}{
		{"install from search", tasks.KindInstall, manager.Package{Version: "1.2.3"}, manager.ActionOptions{}, "", "1.2.3"},
		{"install of a chosen version", tasks.KindInstall, manager.Package{Version: "1.2.3"}, manager.ActionOptions{Version: "2.0.0"}, "", "2.0.0"},
		{"install with a latest", tasks.KindInstall, manager.Package{Version: "1.2.3", LatestVersion: "2.0.0"}, manager.ActionOptions{}, "", "2.0.0"},
		{"update", tasks.KindUpdate, manager.Package{Version: "1.2.3", LatestVersion: "2.0.0"}, manager.ActionOptions{}, "1.2.3", "2.0.0"},
		{"update without a latest", tasks.KindUpdate, manager.Package{Version: "1.2.3"}, manager.ActionOptions{}, "1.2.3", "1.2.3"},
		{"uninstall", tasks.KindUninstall, manager.Package{Version: "1.2.3", LatestVersion: "2.0.0"}, manager.ActionOptions{}, "1.2.3", ""},
	}
	for _, tc := range cases {
		old, next := taskVersions(tc.kind, tc.pkg, tc.opt)
		if old != tc.old || next != tc.next {
			t.Errorf("%s: versions = %q -> %q, want %q -> %q", tc.name, old, next, tc.old, tc.next)
		}
	}
}

// The directory the app keeps its files in is the bundle identifier, and the
// two must not drift apart: the identifier names the app to the system, and
// this names it on disk.
func TestAppDirNameIsTheBundleIdentifier(t *testing.T) {
	raw, err := os.ReadFile("../mygo.json")
	if err != nil {
		t.Skipf("mygo.json is not beside the package: %v", err)
	}
	var manifest struct {
		Identifier string `json:"identifier"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("mygo.json: %v", err)
	}
	if util.AppDirName != manifest.Identifier {
		t.Errorf("app dir = %q, bundle identifier = %q", util.AppDirName, manifest.Identifier)
	}
}
