package cargo

// crates.io registry reader: the cargo tool itself only lists what is
// installed, so a crate's description, homepage, license and publisher are read
// from crates.io.

import (
	"context"
	"strings"

	"github.com/RUBisco0211/unipac/source/backend/core/manager"
	"github.com/RUBisco0211/unipac/source/backend/util"
)

// cratesioBase is where crates.io answers. A test points it at a server of its own.
var cratesioBase = "https://crates.io"

// cratesioDocument is crates.io's answer for one crate: the crate itself, with
// the version it calls newest, and the versions it published with their dates.
type cratesioDocument struct {
	Crate struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Homepage    string `json:"homepage"`
		Repository  string `json:"repository"`
		MaxVersion  string `json:"max_version"`
	} `json:"crate"`
	Versions []struct {
		Num     string `json:"num"`
		License string `json:"license"`
	} `json:"versions"`
}

// cratesioOwners is crates.io's answer for who owns a crate: its GitHub
// accounts, the first of which is the account that publishes it.
type cratesioOwners struct {
	Users []struct {
		Login string `json:"login"`
		Name  string `json:"name"`
	} `json:"users"`
}

// cratesioDetail reads one crate: its description, where its page is, its terms, and who
// publishes it. The crate has no author field of its own — its owners are a second
// call, which is what the publisher is — and the repository stands in for a page
// the crate does not declare.
func cratesioDetail(ctx context.Context, name, version string) (manager.Detail, error) {
	var doc cratesioDocument
	if err := util.GetJSON(ctx, util.HTTPClient(), cratesioBase+"/api/v1/crates/"+name, &doc); err != nil {
		return manager.Detail{Name: name, Version: version}, err
	}
	detail := manager.Detail{
		Name:     strings.TrimSpace(doc.Crate.Name),
		Version:  version,
		Latest:   doc.Crate.MaxVersion,
		Summary:  strings.TrimSpace(doc.Crate.Description),
		Homepage: doc.Crate.Homepage,
		Source:   "crates.io",
	}
	if detail.Name == "" {
		detail.Name = name
	}
	if detail.Homepage == "" {
		detail.Homepage = doc.Crate.Repository
	}
	if detail.Version == "" {
		detail.Version = detail.Latest
	}
	for _, published := range doc.Versions {
		if published.Num == detail.Version {
			detail.License = published.License
			break
		}
	}
	// The owners are a second answer; a registry that does not give it costs the
	// publisher and nothing else.
	var owned cratesioOwners
	if err := util.GetJSON(ctx, util.HTTPClient(), cratesioBase+"/api/v1/crates/"+name+"/owners", &owned); err == nil {
		detail.Publisher = cratesioOwnerName(owned)
	}
	return detail, nil
}

// cratesioOwnerName is the first owner of a crate, named as a person when
// crates.io knows one and by login otherwise.
func cratesioOwnerName(doc cratesioOwners) string {
	for _, user := range doc.Users {
		if user.Name != "" {
			return user.Name
		}
		if user.Login != "" {
			return user.Login
		}
	}
	return ""
}
