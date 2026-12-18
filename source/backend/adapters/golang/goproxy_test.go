package golang

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

func TestEscapeModulePath(t *testing.T) {
	cases := map[string]string{
		"github.com/air-verse/air":      "github.com/air-verse/air",
		"github.com/Azure/azure-sdk":    "github.com/!azure/azure-sdk",
		"github.com/BurntSushi/ripgrep": "github.com/!burnt!sushi/ripgrep",
		"example.com/FOO/BarBaz":        "example.com/!f!o!o/!bar!baz",
	}
	for in, want := range cases {
		if got := escapeModulePath(in); got != want {
			t.Errorf("escapeModulePath(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveProxyBases(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", []string{defaultGoProxy}},
		{"https://proxy.golang.org,direct", []string{"https://proxy.golang.org"}},
		{"https://goproxy.cn/|https://proxy.golang.org,direct", []string{"https://goproxy.cn", "https://proxy.golang.org"}},
		{"off", nil},
		{"OFF", nil},
		{"direct", nil},
		{"direct,https://goproxy.io", nil},
	}
	for _, tc := range cases {
		if got := resolveProxyBases(tc.in); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("resolveProxyBases(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestIsPrivateModule(t *testing.T) {
	if !isPrivateModule("corp.example.com/team/tool", "corp.example.com/*", "") {
		t.Error("expected corp.example.com/* to match")
	}
	if !isPrivateModule("corp.example.com/team/tool", "corp.example.com/", "") {
		t.Error("expected trailing-slash pattern corp.example.com/ to match")
	}
	if !isPrivateModule("github.com/acme/secret/cmd/cli", "", "github.com/acme") {
		t.Error("expected prefix pattern github.com/acme to match")
	}
	if isPrivateModule("corp.example.com/team/tool", "corp.example.com", "none") {
		t.Error("explicit GONOPROXY=none should override GOPRIVATE")
	}
	if isPrivateModule("github.com/air-verse/air", "corp.example.com", "github.com/acme") {
		t.Error("public module unexpectedly matched private pattern")
	}
}

func TestIsNewerVersion(t *testing.T) {
	cases := []struct {
		installed string
		latest    string
		want      bool
	}{
		{"v1.2.3", "v1.2.4", true},
		{"v1.2.3", "v1.10.0", true},
		{"v1.10.0", "v1.2.3", false},
		{"v1.2.3", "v1.2.3", false},
		{"v1.2.3-rc.1", "v1.2.3", true},
		{"v1.2.3", "v1.2.3-rc.1", false},
		{"v1.2.3-rc.2", "v1.2.3-rc.10", true},
		{"v1.2.3-rc.10", "v1.2.3-rc.2", false},
		{"v1.2.3", "", false},
	}
	for _, tc := range cases {
		if got := isNewerVersion(tc.installed, tc.latest); got != tc.want {
			t.Errorf("isNewerVersion(%q, %q) = %v, want %v", tc.installed, tc.latest, got, tc.want)
		}
	}
}

func TestCheckOutdatedQueriesProxyAndSkipsPrivate(t *testing.T) {
	var (
		mu        sync.Mutex
		requested []string
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requested = append(requested, r.URL.Path)
		mu.Unlock()
		switch r.URL.Path {
		case "/github.com/!air-verse/air/@latest":
			_, _ = w.Write([]byte(`{"Version":"v1.61.0"}`))
		case "/golang.org/x/tools/@latest":
			_, _ = w.Write([]byte(`{"Version":"v0.18.0"}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	installed := []installedBinary{
		{
			pkg:     manager.Package{Name: "air", Fullname: "github.com/Air-verse/air", Version: "v1.52.0", Manager: "go", Installed: true},
			modPath: "github.com/Air-verse/air",
		},
		{
			pkg:     manager.Package{Name: "goimports", Fullname: "golang.org/x/tools/cmd/goimports", Version: "v0.18.0", Manager: "go", Installed: true},
			modPath: "golang.org/x/tools",
		},
		{
			pkg:     manager.Package{Name: "internal", Fullname: "corp.example.com/pkg/internal", Version: "v0.1.0", Manager: "go", Installed: true},
			modPath: "corp.example.com/pkg/internal",
		},
	}

	outdated, err := checkOutdated(context.Background(), installed, []string{srv.URL}, "corp.example.com", "")
	if err != nil {
		t.Fatalf("checkOutdated: %v", err)
	}
	if len(outdated) != 1 {
		t.Fatalf("outdated = %+v, want 1 item", outdated)
	}
	if outdated[0].Name != "air" || outdated[0].LatestVersion != "v1.61.0" || !outdated[0].Outdated {
		t.Errorf("outdated[0] = %+v", outdated[0])
	}
	for _, path := range requested {
		if path == "/corp.example.com/pkg/internal/@latest" {
			t.Error("private module was sent to proxy")
		}
	}
}

func TestCheckOutdatedFallbackAndAllFailed(t *testing.T) {
	failSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer failSrv.Close()

	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"Version":"v2.0.0"}`))
	}))
	defer okSrv.Close()

	bins := []installedBinary{{
		pkg:     manager.Package{Name: "tool", Fullname: "example.com/tool", Version: "v1.0.0", Manager: "go", Installed: true},
		modPath: "example.com/tool",
	}}

	// Falls back to the second proxy when the first fails.
	outdated, err := checkOutdated(context.Background(), bins, []string{failSrv.URL, okSrv.URL}, "", "")
	if err != nil || len(outdated) != 1 || outdated[0].LatestVersion != "v2.0.0" {
		t.Fatalf("fallback = (%+v, %v), want 1 outdated v2.0.0", outdated, err)
	}

	// Returns an error instead of a false empty result when every check fails.
	if _, err := checkOutdated(context.Background(), bins, []string{failSrv.URL}, "", ""); err == nil {
		t.Fatal("expected error when all proxy checks fail")
	}
}
