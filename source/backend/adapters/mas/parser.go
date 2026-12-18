package mas

import (
	"bufio"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
)

type masInstalledEntry struct {
	AdamID      int64  `json:"adamID"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	NewVersion  string `json:"newVersion"`
	Description string `json:"description"`
	Path        string `json:"path"`
}

type masStoreEntry struct {
	AdamID          int64  `json:"adamID"`
	Name            string `json:"name"`
	Version         string `json:"version"`
	Description     string `json:"description"`
	DeveloperName   string `json:"developerName"`
	SellerName      string `json:"sellerName"`
	SellerURL       string `json:"sellerURL"`
	AppStorePageURL string `json:"appStorePageURL"`
}

// decodeJSONStream decodes either a JSON array or newline-delimited JSON
// objects (mas 7.x emits NDJSON for --json).
func decodeJSONStream[T any](output string) ([]T, error) {
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		return nil, nil
	}
	if strings.HasPrefix(trimmed, "[") {
		var items []T
		if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
			return nil, fmt.Errorf("parse mas JSON array: %w", err)
		}
		return items, nil
	}

	scanner := bufio.NewScanner(strings.NewReader(trimmed))
	// App Store entries with screenshot URLs and release notes can exceed the
	// default 64 KB scanner buffer.
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)

	var (
		items   []T
		skipped int
	)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "{") {
			skipped++
			continue
		}
		var item T
		if err := json.Unmarshal([]byte(line), &item); err != nil {
			return nil, fmt.Errorf("parse mas JSON line: %w", err)
		}
		items = append(items, item)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if len(items) == 0 && skipped > 0 {
		return nil, fmt.Errorf("unexpected non-JSON output from mas (%d line(s))", skipped)
	}
	return items, nil
}

func parseMasInstalled(output string, managerID string) ([]manager.Package, error) {
	entries, err := decodeJSONStream[masInstalledEntry](output)
	if err != nil {
		return nil, err
	}
	pkgs := make([]manager.Package, 0, len(entries))
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name)
		if entry.AdamID <= 0 || name == "" {
			continue
		}
		id := strconv.FormatInt(entry.AdamID, 10)
		pkgs = append(pkgs, manager.Package{
			ID:          id,
			Name:        name,
			Fullname:    id,
			Version:     strings.TrimSpace(entry.Version),
			Manager:     managerID,
			Installed:   true,
			Description: firstParagraph(entry.Description),
		})
	}
	return pkgs, nil
}

func parseMasOutdated(output string, managerID string) ([]manager.Package, error) {
	entries, err := decodeJSONStream[masInstalledEntry](output)
	if err != nil {
		return nil, err
	}
	pkgs := make([]manager.Package, 0, len(entries))
	for _, entry := range entries {
		name := strings.TrimSpace(entry.Name)
		if entry.AdamID <= 0 || name == "" {
			continue
		}
		id := strconv.FormatInt(entry.AdamID, 10)
		pkgs = append(pkgs, manager.Package{
			ID:            id,
			Name:          name,
			Fullname:      id,
			Version:       strings.TrimSpace(entry.Version),
			LatestVersion: strings.TrimSpace(entry.NewVersion),
			Manager:       managerID,
			Installed:     true,
			Outdated:      true,
		})
	}
	return pkgs, nil
}

func parseMasSearch(output string, managerID string) ([]manager.Package, error) {
	entries, err := decodeJSONStream[masStoreEntry](output)
	if err != nil {
		return nil, err
	}
	// Keep up to MaxSearchResults+1 so Registry.SearchPackages can detect
	// truncation and set SearchResult.Truncated accurately.
	maxKeep := manager.MaxSearchResults + 1
	limit := min(len(entries), maxKeep)
	pkgs := make([]manager.Package, 0, limit)
	for _, entry := range entries {
		if len(pkgs) >= maxKeep {
			break
		}
		name := strings.TrimSpace(entry.Name)
		if entry.AdamID <= 0 || name == "" {
			continue
		}
		id := strconv.FormatInt(entry.AdamID, 10)
		pkgs = append(pkgs, manager.Package{
			ID:          id,
			Name:        name,
			Fullname:    id,
			Version:     strings.TrimSpace(entry.Version),
			Manager:     managerID,
			Installed:   false,
			Description: firstParagraph(entry.Description),
		})
	}
	return pkgs, nil
}

func parseMasLookup(output string) (masStoreEntry, bool, error) {
	entries, err := decodeJSONStream[masStoreEntry](output)
	if err != nil {
		return masStoreEntry{}, false, err
	}
	for _, entry := range entries {
		if entry.AdamID > 0 || strings.TrimSpace(entry.Name) != "" {
			return entry, true, nil
		}
	}
	return masStoreEntry{}, false, nil
}

func firstParagraph(s string) string {
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return ""
}

func normalizeAppPath(p string) string {
	p = strings.TrimSpace(p)
	p = strings.TrimPrefix(p, "/System/Volumes/Data")
	return p
}
