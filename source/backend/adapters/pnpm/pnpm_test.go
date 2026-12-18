package pnpm

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

func TestAdapterMetadataAndCapabilities(t *testing.T) {
	adp := NewAdapter(context.Background())
	info := adp.Info()

	if info.ID != "pnpm" || info.Name != "pnpm" || info.ExecName != "pnpm" {
		t.Fatalf("unexpected info: %+v", info)
	}
	caps := info.Capabilities
	if !caps.ListInstalled || !caps.ListOutdated || !caps.Detail || !caps.Install || !caps.Uninstall || !caps.Update {
		t.Errorf("expected core capabilities enabled: %+v", caps)
	}
	if caps.Search || caps.ListVersions {
		t.Errorf("expected Search and ListVersions disabled: %+v", caps)
	}
	if _, err := adp.Search("typescript"); err == nil {
		t.Error("Search succeeded on adapter with Search=false")
	}
	if _, err := adp.ListVersions(manager.Package{Name: "typescript"}); err == nil {
		t.Error("ListVersions succeeded on adapter with ListVersions=false")
	}
}

func TestParsePnpmInstalled(t *testing.T) {
	raw := `[
  {
    "path": "/Users/me/Library/pnpm/global/v11",
    "private": true,
    "dependencies": {
      "typescript": {
        "from": "typescript",
        "version": "5.9.3"
      },
      "@biomejs/biome": {
        "from": "@biomejs/biome",
        "version": "2.0.0"
      }
    }
  }
]`
	pkgs, root, depPaths, err := parsePnpmInstalled(raw, "pnpm")
	if err != nil {
		t.Fatalf("parsePnpmInstalled: %v", err)
	}
	if root != "/Users/me/Library/pnpm/global/v11" || depPaths == nil {
		t.Errorf("root = %q, depPaths = %v", root, depPaths)
	}
	if len(pkgs) != 2 {
		t.Fatalf("got %d packages, want 2: %+v", len(pkgs), pkgs)
	}
	if pkgs[0].Name != "@biomejs/biome" || pkgs[0].Version != "2.0.0" || !pkgs[0].Installed {
		t.Errorf("pkgs[0] = %+v", pkgs[0])
	}
	if pkgs[1].Name != "typescript" || pkgs[1].Version != "5.9.3" {
		t.Errorf("pkgs[1] = %+v", pkgs[1])
	}
}

func TestParsePnpmOutdated(t *testing.T) {
	raw := `{
  "typescript": {
    "current": "5.8.0",
    "latest": "5.9.3",
    "wanted": "5.8.3"
  },
  "already-latest": {
    "current": "1.0.0",
    "latest": "1.0.0",
    "wanted": "1.0.0"
  }
}`
	pkgs, err := parsePnpmOutdated(raw, "pnpm")
	if err != nil {
		t.Fatalf("parsePnpmOutdated: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("got %d outdated, want 1: %+v", len(pkgs), pkgs)
	}
	if pkgs[0].Name != "typescript" || pkgs[0].Version != "5.8.0" || pkgs[0].LatestVersion != "5.9.3" || !pkgs[0].Outdated {
		t.Errorf("pkgs[0] = %+v", pkgs[0])
	}

	empty, err := parsePnpmOutdated("{}", "pnpm")
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty outdated = (%+v, %v)", empty, err)
	}
}

func TestAddDescriptions(t *testing.T) {
	root := t.TempDir()
	pkgDir := filepath.Join(root, "node_modules", "typescript")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "package.json"), []byte(`{"description":"TypeScript is a language for application scale JavaScript development"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	pkgs := []manager.Package{{Name: "typescript", Version: "5.9.3"}}
	addDescriptions(pkgs, root, nil)
	if pkgs[0].Description == "" {
		t.Fatal("expected description populated from package.json")
	}
}

func TestPnpmActionArgs(t *testing.T) {
	installArgs, err := pnpmInstallArgs([]manager.Package{{Name: "typescript"}}, manager.ActionOptions{Version: "5.9.3"})
	if err != nil {
		t.Fatalf("pnpmInstallArgs: %v", err)
	}
	if !reflect.DeepEqual(installArgs, []string{"add", "-g", "typescript@5.9.3"}) {
		t.Errorf("install args = %v", installArgs)
	}

	updateArgs, err := pnpmUpdateArgs([]manager.Package{{Name: "typescript", LatestVersion: "5.9.3"}}, manager.ActionOptions{})
	if err != nil {
		t.Fatalf("pnpmUpdateArgs: %v", err)
	}
	if !reflect.DeepEqual(updateArgs, []string{"add", "-g", "typescript@5.9.3"}) {
		t.Errorf("update args = %v", updateArgs)
	}

	removeArgs, err := pnpmRemoveArgs([]manager.Package{{Name: "typescript"}, {Name: "@biomejs/biome"}})
	if err != nil {
		t.Fatalf("pnpmRemoveArgs: %v", err)
	}
	if !reflect.DeepEqual(removeArgs, []string{"remove", "-g", "typescript", "@biomejs/biome"}) {
		t.Errorf("remove args = %v", removeArgs)
	}
}

func TestWithGlobalBinInPath(t *testing.T) {
	got := withGlobalBinInPath("/usr/bin"+string(filepath.ListSeparator)+"/opt/homebrew/bin", []string{"/Users/me/Library/pnpm/bin", "/usr/bin"})
	want := "/usr/bin" + string(filepath.ListSeparator) + "/opt/homebrew/bin" + string(filepath.ListSeparator) + "/Users/me/Library/pnpm/bin"
	if got != want {
		t.Errorf("withGlobalBinInPath = %q, want %q", got, want)
	}
	if unchanged := withGlobalBinInPath("/usr/bin", []string{"/usr/bin"}); unchanged != "" {
		t.Errorf("expected empty string when already present, got %q", unchanged)
	}
}
