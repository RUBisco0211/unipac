package locales

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/egoist/mygo/i18n"
)

// catalog is one JSON file of messages, with the "@"-prefixed entries that say
// what a placeholder means kept out of the translations.
type catalog map[string]any

func readCatalog(t *testing.T, path string) catalog {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var messages catalog
	if err := json.Unmarshal(data, &messages); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return messages
}

// messages is the part of a catalog the interface can show, keyed by message.
func (c catalog) messages() map[string]string {
	out := make(map[string]string, len(c))
	for key, value := range c {
		if strings.HasPrefix(key, "@") {
			continue
		}
		text, ok := value.(string)
		if !ok {
			continue
		}
		out[key] = text
	}
	return out
}

// A language that is missing a message falls back to English silently, so the
// hole shows as English text in a translated window and nothing fails. The
// catalogs must name the same messages, and none may be blank.
func TestCatalogsNameTheSameMessages(t *testing.T) {
	en := readCatalog(t, "en.json").messages()
	zh := readCatalog(t, "zh-CN.json").messages()

	for key, text := range en {
		if strings.TrimSpace(text) == "" {
			t.Errorf("en: %q is blank", key)
		}
		translated, ok := zh[key]
		if !ok {
			t.Errorf("zh-CN is missing %q", key)
			continue
		}
		if strings.TrimSpace(translated) == "" {
			t.Errorf("zh-CN: %q is blank", key)
		}
		if got, want := placeholders(translated), placeholders(text); !equalSets(got, want) {
			t.Errorf("%q formats %v, but its English text formats %v", key, got, want)
		}
	}
	for key := range zh {
		if _, ok := en[key]; !ok {
			t.Errorf("zh-CN names %q, which en does not", key)
		}
	}
}

// placeholders is the set of arguments a message formats, sorted: the name
// before the comma of a top-level "{...}", which covers both "{error}" and the
// ICU plural "{count, plural, one {# package} other {# packages}}". A
// translation that drops one renders an argument the translator never placed;
// one that invents one fails at the call.
func placeholders(text string) []string {
	var names []string
	depth := 0
	start := 0
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '{':
			if depth == 0 {
				start = i
			}
			depth++
		case '}':
			if depth == 0 {
				continue
			}
			depth--
			if depth != 0 {
				continue
			}
			body := text[start+1 : i]
			if name, _, _ := strings.Cut(body, ","); isArgumentName(strings.TrimSpace(name)) {
				names = append(names, strings.TrimSpace(name))
			}
		}
	}
	sort.Strings(names)
	return names
}

func isArgumentName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		letter := r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !letter && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func equalSets(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Every language the catalog holds is one the app can show, and a message
// resolves in each of them rather than falling back to its key.
func TestEveryCatalogLanguageResolves(t *testing.T) {
	for _, tag := range Catalog.Languages() {
		text := Catalog.Format(tag, "navPackages", nil)
		if text == "" || text == "navPackages" {
			t.Errorf("%s: navPackages resolved to %q", tag, text)
		}
	}
	if !strings.Contains(strings.Join(Catalog.Languages(), ","), "zh-CN") {
		t.Errorf("languages = %v, want the Chinese catalog", Catalog.Languages())
	}
}

// In(locale) reads one language and the package's own functions read the app's,
// which are the same until the app chooses another.
func TestInReadsTheLanguageItNames(t *testing.T) {
	zh := "zh-CN"
	if got, want := In(zh).NavPackages(), Catalog.Format(zh, "navPackages", nil); got != want {
		t.Errorf("In(%q).NavPackages() = %q, want %q", zh, got, want)
	}
	// The source language is the empty tag, and it is the catalog's own.
	if got, want := In("").NavPackages(), Catalog.Format("en", "navPackages", nil); got != want {
		t.Errorf("In(\"\").NavPackages() = %q, want %q", got, want)
	}
	if In("").NavPackages() == "" {
		t.Error("the source language resolved to nothing")
	}
}

// The catalog is registered, which is what makes its languages the app's: the
// interface asks i18n for them, not this package.
func TestCatalogIsRegistered(t *testing.T) {
	languages := i18n.Languages()
	if len(languages) == 0 {
		t.Fatal("no language is registered")
	}
	found := false
	for _, tag := range languages {
		if tag == "zh-CN" {
			found = true
		}
	}
	if !found {
		t.Errorf("i18n languages = %v, want zh-CN among them", languages)
	}
}
