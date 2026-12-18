package mas

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

func TestAdapterMetadataAndCapabilities(t *testing.T) {
	adp := NewAdapter(context.Background())
	info := adp.Info()

	if info.ID != "mas" || info.Name != "mas" || info.ExecName != "mas" {
		t.Fatalf("unexpected info: %+v", info)
	}
	caps := info.Capabilities
	if !caps.ListInstalled || !caps.ListOutdated || !caps.Detail || !caps.Search || !caps.Install || !caps.Uninstall || !caps.Update {
		t.Errorf("expected core capabilities enabled: %+v", caps)
	}
	if caps.ListVersions {
		t.Errorf("expected ListVersions disabled: %+v", caps)
	}
	if _, err := adp.ListVersions(manager.Package{Name: "Xcode", Fullname: "497799835"}); err == nil {
		t.Error("ListVersions succeeded on adapter with ListVersions=false")
	}
}

func TestParseMasInstalledNDJSON(t *testing.T) {
	raw := `{"name":""}
{"adamID":497799835,"name":"Xcode","version":"27.1","path":"/System/Volumes/Data/Applications/Xcode.app","description":"Developer tools.\nMore details."}
{"adamID":836500024,"name":"微信","version":"4.2.1","path":"/System/Volumes/Data/Applications/WeChat.app","description":""}
`
	pkgs, err := parseMasInstalled(raw, "mas")
	if err != nil {
		t.Fatalf("parseMasInstalled: %v", err)
	}
	if len(pkgs) != 2 {
		t.Fatalf("got %d packages, want 2: %+v", len(pkgs), pkgs)
	}
	if pkgs[0].Name != "Xcode" || pkgs[0].Fullname != "497799835" || pkgs[0].Version != "27.1" || !pkgs[0].Installed {
		t.Errorf("pkgs[0] = %+v", pkgs[0])
	}
	if pkgs[0].Description != "Developer tools." {
		t.Errorf("pkgs[0].Description = %q, want first paragraph", pkgs[0].Description)
	}
	if pkgs[1].Name != "微信" || pkgs[1].Fullname != "836500024" {
		t.Errorf("pkgs[1] = %+v", pkgs[1])
	}
}

func TestParseMasOutdatedNDJSON(t *testing.T) {
	raw := `{"adamID":497799835,"name":"Xcode","version":"27.1","newVersion":"27.3"}
{"adamID":547166701,"name":"百度网盘","version":"4.54.9","newVersion":"8.11.2"}
`
	pkgs, err := parseMasOutdated(raw, "mas")
	if err != nil {
		t.Fatalf("parseMasOutdated: %v", err)
	}
	if len(pkgs) != 2 {
		t.Fatalf("got %d packages, want 2", len(pkgs))
	}
	if pkgs[0].Fullname != "497799835" || pkgs[0].Version != "27.1" || pkgs[0].LatestVersion != "27.3" || !pkgs[0].Outdated {
		t.Errorf("pkgs[0] = %+v", pkgs[0])
	}
}

func TestParseMasSearchAndLookup(t *testing.T) {
	raw := `{"adamID":497799835,"name":"Xcode","version":"27.3","description":"Xcode offers the tools.\n\nSecond paragraph.","developerName":"Apple","sellerName":"Apple Distribution International","sellerURL":"http://developer.apple.com/xcode","appStorePageURL":"https://apps.apple.com/app/id497799835"}
`
	searchPkgs, err := parseMasSearch(raw, "mas")
	if err != nil {
		t.Fatalf("parseMasSearch: %v", err)
	}
	if len(searchPkgs) != 1 || searchPkgs[0].Fullname != "497799835" || searchPkgs[0].Installed {
		t.Fatalf("searchPkgs = %+v", searchPkgs)
	}

	entry, ok, err := parseMasLookup(raw)
	if err != nil || !ok {
		t.Fatalf("parseMasLookup = (%+v, %v, %v)", entry, ok, err)
	}
	if entry.DeveloperName != "Apple" || entry.SellerURL != "http://developer.apple.com/xcode" {
		t.Errorf("lookup entry = %+v", entry)
	}
}

func TestMasActionArgsPreferFullname(t *testing.T) {
	pkgs := []manager.Package{
		{Name: "Xcode", Fullname: "497799835"},
		{Name: "836500024"},
	}

	got, err := masActionArgs("install", pkgs, false)
	if err != nil {
		t.Fatalf("masActionArgs install: %v", err)
	}
	want := []string{"install", "497799835", "836500024"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("install args = %v, want %v", got, want)
	}

	gotDry, err := masActionArgs("uninstall", pkgs[:1], true)
	if err != nil {
		t.Fatalf("masActionArgs uninstall: %v", err)
	}
	wantDry := []string{"uninstall", "--dry-run", "497799835"}
	if !reflect.DeepEqual(gotDry, wantDry) {
		t.Errorf("uninstall dry-run args = %v, want %v", gotDry, wantDry)
	}

	if _, err := masActionArgs("update", nil, false); err == nil {
		t.Error("expected error for empty package list")
	}
	if _, err := masActionArgs("install", []manager.Package{{Name: "--force"}}, false); err == nil {
		t.Error("expected error for non-numeric app ID")
	}
}

func TestDecodeJSONStreamRejectsPureText(t *testing.T) {
	if _, err := parseMasInstalled("497799835 Xcode (27.1)\n", "mas"); err == nil {
		t.Fatal("expected error for non-JSON text output")
	}
}

func TestNormalizeAppPath(t *testing.T) {
	if got := normalizeAppPath("/System/Volumes/Data/Applications/Xcode.app"); got != "/Applications/Xcode.app" {
		t.Errorf("normalizeAppPath = %q, want /Applications/Xcode.app", got)
	}
	if got := normalizeAppPath("/Applications/Safari.app"); got != "/Applications/Safari.app" {
		t.Errorf("normalizeAppPath = %q, want /Applications/Safari.app", got)
	}
}

func TestDetailWithFakeMasBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script fixture")
	}
	script := filepath.Join(t.TempDir(), "fake-mas")
	body := `#!/bin/sh
case "$1" in
  lookup)
    printf '%s\n' '{"adamID":497799835,"name":"Xcode","version":"27.3","description":"Build apps.\nSecond line.","developerName":"Apple","sellerURL":"https://developer.apple.com/xcode"}'
    ;;
  list)
    printf '%s\n' '{"adamID":497799835,"name":"Xcode","version":"27.1","path":"/System/Volumes/Data/Applications/Xcode.app"}'
    ;;
  *)
    exit 1
    ;;
esac
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake mas: %v", err)
	}

	adp := NewAdapter(context.Background()).(*Adapter)
	adp.info.ExecPath = script

	detail, err := adp.Detail(manager.Package{Name: "Xcode", Fullname: "497799835", Version: "27.1", Installed: true})
	if err != nil {
		t.Fatalf("Detail: %v", err)
	}
	if detail.Name != "Xcode" || detail.Version != "27.1" || detail.Latest != "27.3" {
		t.Errorf("versions = %+v", detail)
	}
	if detail.Summary != "Build apps." || detail.Publisher != "Apple" || detail.Homepage != "https://developer.apple.com/xcode" {
		t.Errorf("metadata = %+v", detail)
	}
	if detail.Path != "/Applications/Xcode.app" || detail.Source != "Mac App Store" {
		t.Errorf("path/source = %+v", detail)
	}
}

func TestShouldFallbackToMasGet(t *testing.T) {
	if !shouldFallbackToMasGet("Error: No downloads initiated for ADAM ID 897446215") {
		t.Error("expected fallback for 'No downloads initiated'")
	}
	if shouldFallbackToMasGet("Error: Not signed in") {
		t.Error("unexpected fallback for unrelated error")
	}
}

func TestPackageIDAndResolveAfterNormalization(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script fixture")
	}
	script := filepath.Join(t.TempDir(), "fake-mas")
	body := `#!/bin/sh
case "$1" in
  list)
    printf '%s\n' '{"adamID":497799835,"name":"Xcode","version":"27.1","path":"/Applications/Xcode.app"}'
    ;;
  lookup)
    if [ "$3" != "497799835" ]; then
      exit 1
    fi
    printf '%s\n' '{"adamID":497799835,"name":"Xcode","version":"27.3","description":"Build apps."}'
    ;;
  *)
    exit 1
    ;;
esac
`
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake mas: %v", err)
	}

	adp := NewAdapter(context.Background()).(*Adapter)
	adp.info.ExecPath = script

	if got := adp.PackageID(manager.Package{Name: "Xcode", Fullname: "497799835"}); got != "497799835" {
		t.Fatalf("PackageID = %q, want 497799835", got)
	}

	// Simulate a legacy task retry where normalizePackages filled pkg.ID with
	// the non-numeric display name before resolvePackageIDs runs.
	resolved := adp.resolvePackageIDs([]manager.Package{{ID: "Xcode", Name: "Xcode"}}, false)
	if len(resolved) != 1 || resolved[0].ID != "497799835" || resolved[0].Fullname != "497799835" {
		t.Fatalf("resolved = %+v, want ID and Fullname set to 497799835", resolved)
	}
	args, err := masActionArgs("upgrade", resolved, false)
	if err != nil {
		t.Fatalf("masActionArgs after resolve: %v", err)
	}
	if len(args) != 2 || args[0] != "upgrade" || args[1] != "497799835" {
		t.Fatalf("args = %v, want [upgrade 497799835]", args)
	}

	// Detail must honor pkg.ID even when Fullname is empty.
	detail, err := adp.Detail(manager.Package{ID: "497799835", Name: "Xcode", Version: "27.1", Installed: true})
	if err != nil {
		t.Fatalf("Detail with ID only: %v", err)
	}
	if detail.Latest != "27.3" || detail.Path != "/Applications/Xcode.app" {
		t.Fatalf("detail = %+v, want latest=27.3 path=/Applications/Xcode.app", detail)
	}
}
