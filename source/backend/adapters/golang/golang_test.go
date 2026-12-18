package golang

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

	if info.ID != "go" || info.Name != "Go" || info.ExecName != "go" {
		t.Fatalf("unexpected info: %+v", info)
	}
	caps := info.Capabilities
	if !caps.ListInstalled || !caps.ListOutdated || !caps.Detail || !caps.Install || !caps.Uninstall || !caps.Update {
		t.Errorf("expected core capabilities enabled: %+v", caps)
	}
	if caps.Search || caps.ListVersions {
		t.Errorf("expected Search and ListVersions disabled: %+v", caps)
	}
	if _, err := adp.Search("air"); err == nil {
		t.Error("Search succeeded on adapter with Search=false")
	}
	if _, err := adp.ListVersions(manager.Package{Name: "air"}); err == nil {
		t.Error("ListVersions succeeded on adapter with ListVersions=false")
	}
}

func TestResolveBinDir(t *testing.T) {
	if got := resolveBinDir(goEnv{GOBIN: "/custom/bin", GOPATH: "/ignored"}); got != "/custom/bin" {
		t.Errorf("GOBIN priority: got %q, want /custom/bin", got)
	}
	multi := filepath.Join("/first", "go") + string(filepath.ListSeparator) + filepath.Join("/second", "go")
	want := filepath.Join("/first", "go", "bin")
	if got := resolveBinDir(goEnv{GOPATH: multi}); got != want {
		t.Errorf("GOPATH fallback: got %q, want %q", got, want)
	}
	if got := resolveBinDir(goEnv{}); got != "" {
		t.Errorf("empty env: got %q, want empty", got)
	}
}

func TestScanInstalledBinariesSkipsNonGoFilesAndMissingDir(t *testing.T) {
	pkgs, err := scanInstalledBinaries(filepath.Join(t.TempDir(), "does-not-exist"), "go")
	if err != nil || len(pkgs) != 0 {
		t.Fatalf("missing dir = (%+v, %v), want empty nil", pkgs, err)
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "not-a-go-bin"), []byte("hello"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "subdir"), 0o755); err != nil {
		t.Fatal(err)
	}
	pkgs, err = scanInstalledBinaries(dir, "go")
	if err != nil || len(pkgs) != 0 {
		t.Fatalf("non-go files = (%+v, %v), want empty nil", pkgs, err)
	}
}

func TestGoInstallArgs(t *testing.T) {
	pkgs := []manager.Package{
		{Name: "air", Fullname: "github.com/air-verse/air", Version: "v1.52.0", LatestVersion: "v1.61.0", Installed: true},
	}

	gotInstall, err := goInstallArgs(pkgs, manager.ActionOptions{}, false)
	if err != nil {
		t.Fatalf("install args: %v", err)
	}
	wantInstall := [][]string{{"install", "github.com/air-verse/air@latest"}}
	if !reflect.DeepEqual(gotInstall, wantInstall) {
		t.Errorf("install args = %v, want %v", gotInstall, wantInstall)
	}

	gotPinned, err := goInstallArgs(pkgs, manager.ActionOptions{Version: "v1.60.0"}, false)
	if err != nil {
		t.Fatalf("pinned install args: %v", err)
	}
	wantPinned := [][]string{{"install", "github.com/air-verse/air@v1.60.0"}}
	if !reflect.DeepEqual(gotPinned, wantPinned) {
		t.Errorf("pinned install args = %v, want %v", gotPinned, wantPinned)
	}

	gotUpdate, err := goInstallArgs(pkgs, manager.ActionOptions{}, true)
	if err != nil {
		t.Fatalf("update args: %v", err)
	}
	wantUpdate := [][]string{{"install", "github.com/air-verse/air@v1.61.0"}}
	if !reflect.DeepEqual(gotUpdate, wantUpdate) {
		t.Errorf("update args = %v, want %v", gotUpdate, wantUpdate)
	}

	// Already version-qualified targets must not get double-@ suffixes.
	gotStripped, err := goInstallArgs([]manager.Package{{Fullname: "example.com/tool@v1.0.0", LatestVersion: "v2.0.0"}}, manager.ActionOptions{}, true)
	if err != nil || !reflect.DeepEqual(gotStripped, [][]string{{"install", "example.com/tool@v2.0.0"}}) {
		t.Errorf("stripped update args = (%v, %v)", gotStripped, err)
	}

	if _, err := goInstallArgs([]manager.Package{{Name: "-race"}}, manager.ActionOptions{}, false); err == nil {
		t.Error("accepted flag-like package target")
	}
	if _, err := goInstallArgs(nil, manager.ActionOptions{}, false); err == nil {
		t.Error("accepted empty package list")
	}
}

func TestRemoveInstalledBinary(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "air")
	if err := os.WriteFile(bin, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../escape", ".", "..", "C:foo", "a/b"} {
		if err := removeInstalledBinary(dir, bad); err == nil {
			t.Fatalf("accepted unsafe binary name %q", bad)
		}
	}
	if err := removeInstalledBinary(dir, "air"); err != nil {
		t.Fatalf("removeInstalledBinary: %v", err)
	}
	if _, err := os.Stat(bin); !os.IsNotExist(err) {
		t.Fatalf("binary still exists after removal: %v", err)
	}
}

func TestPreflightWithFakeGoBinary(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell script fixture")
	}
	script := filepath.Join(t.TempDir(), "fake-go")
	body := "#!/bin/sh\nif [ \"$1\" != \"version\" ]; then exit 2; fi\necho 'go version go1.27.4 darwin/arm64'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake go: %v", err)
	}

	adp := NewAdapter(context.Background()).(*Adapter)
	adp.info.ExecPath = script

	if err := adp.Preflight(); err != nil {
		t.Fatalf("Preflight: %v", err)
	}
	if adp.Info().Version != "1.27.4" {
		t.Fatalf("version = %q, want 1.27.4", adp.Info().Version)
	}
}
