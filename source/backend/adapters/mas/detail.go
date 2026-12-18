package mas

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/util"
)

// Detail fetches App Store metadata via `mas lookup --json <app-id>` and adds
// the local .app bundle path when the app is installed on this machine.
func (a Adapter) Detail(pkg manager.Package) (manager.Detail, error) {
	detail := manager.Detail{
		Name:    pkg.Name,
		Version: pkg.Version,
		Source:  "Mac App Store",
	}

	appID := strings.TrimSpace(pkg.Fullname)
	if appID == "" && isDigits(strings.TrimSpace(pkg.Name)) {
		appID = strings.TrimSpace(pkg.Name)
	}
	if appID == "" {
		// Fallback for callers that only passed the display name: look up the
		// installed entry once to recover its numeric App ID and bundle path.
		if entry, ok := a.findInstalledByName(pkg.Name); ok {
			appID = strconv.FormatInt(entry.AdamID, 10)
			if detail.Path == "" {
				detail.Path = normalizeAppPath(entry.Path)
			}
		}
	}
	if appID == "" {
		return detail, fmt.Errorf("mas detail requires an app ID for %q", pkg.Name)
	}

	res, err := util.Run(util.WithoutReporting(a.ctx), a.info.ExecPath, []string{"lookup", "--json", appID}, masEnvs())
	if err != nil {
		return detail, err
	}
	entry, ok, err := parseMasLookup(res.Stdout)
	if err != nil {
		return detail, err
	}
	if !ok {
		return detail, fmt.Errorf("mas app %s not found", appID)
	}

	if name := strings.TrimSpace(entry.Name); name != "" {
		detail.Name = name
	}
	detail.Latest = strings.TrimSpace(entry.Version)
	if detail.Version == "" {
		detail.Version = detail.Latest
	}
	detail.Summary = firstParagraph(entry.Description)
	detail.Homepage = strings.TrimSpace(entry.SellerURL)
	if detail.Homepage == "" {
		detail.Homepage = strings.TrimSpace(entry.AppStorePageURL)
	}
	detail.Publisher = strings.TrimSpace(entry.DeveloperName)
	if detail.Publisher == "" {
		detail.Publisher = strings.TrimSpace(entry.SellerName)
	}

	if detail.Path == "" && pkg.Installed {
		if installed, found := a.findInstalledByID(appID); found {
			detail.Path = normalizeAppPath(installed.Path)
		}
	}
	return detail, nil
}

func (a Adapter) findInstalledByID(appID string) (masInstalledEntry, bool) {
	res, err := util.Run(util.WithoutReporting(a.ctx), a.info.ExecPath, []string{"list", "--json", appID}, masEnvs())
	if err != nil {
		return masInstalledEntry{}, false
	}
	entries, err := decodeJSONStream[masInstalledEntry](res.Stdout)
	if err != nil {
		return masInstalledEntry{}, false
	}
	for _, entry := range entries {
		if entry.AdamID > 0 && strconv.FormatInt(entry.AdamID, 10) == appID {
			return entry, true
		}
	}
	return masInstalledEntry{}, false
}

func (a Adapter) findInstalledByName(name string) (masInstalledEntry, bool) {
	res, err := util.Run(util.WithoutReporting(a.ctx), a.info.ExecPath, []string{"list", "--json"}, masEnvs())
	if err != nil {
		return masInstalledEntry{}, false
	}
	entries, err := decodeJSONStream[masInstalledEntry](res.Stdout)
	if err != nil {
		return masInstalledEntry{}, false
	}
	for _, entry := range entries {
		if entry.AdamID > 0 && strings.EqualFold(strings.TrimSpace(entry.Name), strings.TrimSpace(name)) {
			return entry, true
		}
	}
	return masInstalledEntry{}, false
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
