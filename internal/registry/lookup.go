package registry

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
)

// De vragen per register. Elk vult in Facts alleen wat het register echt zegt.

type npmVersion struct {
	Version string            `json:"version"`
	Scripts map[string]string `json:"scripts"`
	// GypFile: npm bouwt dan bij het installeren, ook zonder script.
	GypFile bool `json:"gypfile"`
}

func (c *Client) npm(ctx context.Context, name string, facts *Facts) error {
	// De schuine streep van een scope hoort in dit adres gecodeerd.
	address := c.endpoints.NPM + "/" + url.PathEscape(name)
	var document struct {
		Tags     map[string]string     `json:"dist-tags"`
		Time     map[string]any        `json:"time"`
		Versions map[string]npmVersion `json:"versions"`
	}
	var latest npmVersion
	known := false

	err := c.get(ctx, address, &document)
	switch {
	case errors.Is(err, errTooLarge):
		// Het hele document past niet; de nieuwste versie alleen wel. De leeftijd blijft onbekend.
		if err := c.get(ctx, address+"/latest", &latest); err != nil {
			return err
		}
		facts.Latest, known = latest.Version, latest.Version != ""
	case err != nil:
		return err
	default:
		// Een teruggetrokken pakket heeft nog een document, maar geen versies.
		if len(document.Versions) == 0 {
			return errMissing
		}
		created, _ := document.Time["created"].(string)
		facts.Created = parseTime(created)
		facts.Latest = document.Tags["latest"]
		published, _ := document.Time[facts.Latest].(string)
		facts.LatestAt = parseTime(published)
		latest, known = document.Versions[facts.Latest]
	}

	if known {
		var found []string
		for _, script := range []string{"preinstall", "install", "postinstall"} {
			if latest.Scripts[script] != "" {
				found = append(found, script)
			}
		}
		if latest.GypFile && !slices.Contains(found, "install") {
			found = append(found, "native build")
		}
		facts.Scripts, facts.ScriptsNote = ScriptsNo, "latest version"
		if len(found) > 0 {
			facts.Scripts, facts.ScriptsNote = ScriptsYes, strings.Join(found, ", ")+" in the latest version"
		}
	}

	var downloads struct {
		Downloads *int64 `json:"downloads"`
	}
	// Zonder dit getal blijft de rest staan.
	if c.get(ctx, c.endpoints.NPMDownloads+"/downloads/point/last-week/"+escapePath(name), &downloads) == nil && downloads.Downloads != nil {
		facts.Downloads, facts.DownloadsPeriod = downloads.Downloads, "last week"
	}

	return nil
}

func (c *Client) pypi(ctx context.Context, name string, facts *Facts) error {
	type file struct {
		Uploaded string `json:"upload_time_iso_8601"`
		Kind     string `json:"packagetype"`
	}
	var document struct {
		Info struct {
			Version string `json:"version"`
		} `json:"info"`
		Releases map[string][]file `json:"releases"`
		URLs     []file            `json:"urls"`
	}
	if err := c.get(ctx, c.endpoints.PyPI+"/pypi/"+url.PathEscape(name)+"/json", &document); err != nil {
		return err
	}

	facts.Latest = document.Info.Version
	for _, files := range document.Releases {
		for _, release := range files {
			facts.Created = earliest(facts.Created, parseTime(release.Uploaded))
		}
	}
	wheel := false
	for _, release := range document.URLs {
		facts.LatestAt = earliest(facts.LatestAt, parseTime(release.Uploaded))
		wheel = wheel || release.Kind == "bdist_wheel"
	}
	switch {
	case wheel:
		facts.ScriptsNote = "has wheels, which run nothing; without a matching wheel the source is built"
	case len(document.URLs) > 0:
		facts.Scripts, facts.ScriptsNote = ScriptsYes, "source only, so installing runs its build code"
	}

	return nil
}

// waitForCrates houdt het tempo aan dat crates.io vraagt.
func (c *Client) waitForCrates(ctx context.Context) error {
	c.mu.Lock()
	next := c.lastCrates.Add(c.pause)
	if now := time.Now(); next.Before(now) {
		next = now
	}
	c.lastCrates = next
	c.mu.Unlock()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(time.Until(next)):
		return nil
	}
}

func (c *Client) crates(ctx context.Context, name string, facts *Facts) error {
	if err := c.waitForCrates(ctx); err != nil {
		return err
	}
	var document struct {
		Crate struct {
			Created string `json:"created_at"`
			Recent  *int64 `json:"recent_downloads"`
			Total   *int64 `json:"downloads"`
			Latest  string `json:"max_version"`
		} `json:"crate"`
	}
	if err := c.get(ctx, c.endpoints.Crates+"/api/v1/crates/"+url.PathEscape(name), &document); err != nil {
		return err
	}

	crate := document.Crate
	facts.Created, facts.Latest = parseTime(crate.Created), crate.Latest
	switch {
	case crate.Recent != nil:
		facts.Downloads, facts.DownloadsPeriod = crate.Recent, "last 90 days"
	case crate.Total != nil:
		facts.Downloads, facts.DownloadsPeriod = crate.Total, "in total"
	}
	facts.ScriptsNote = "crates.io does not say whether there is a build script"

	return nil
}

// goEscape is hoe de proxy hoofdletters schrijft: !a voor A.
func goEscape(module string) string {
	var escaped strings.Builder
	for _, r := range module {
		if r >= 'A' && r <= 'Z' {
			escaped.WriteByte('!')
			r += 'a' - 'A'
		}
		escaped.WriteRune(r)
	}

	return escaped.String()
}

func (c *Client) goModule(ctx context.Context, name string, facts *Facts) error {
	var latest struct {
		Version string
		Time    string
	}
	// Het uitroepteken van de proxy blijft zoals het is.
	module := strings.ReplaceAll(escapePath(goEscape(name)), "%21", "!")
	if err := c.get(ctx, c.endpoints.Go+"/"+module+"/@latest", &latest); err != nil {
		return err
	}
	// De proxy geeft de datum van de commit, niet wanneer de module voor het eerst verscheen.
	facts.Latest, facts.LatestAt = latest.Version, parseTime(latest.Time)
	facts.Scripts, facts.ScriptsNote = ScriptsNo, "Go runs no install scripts"

	return nil
}

func (c *Client) packagist(ctx context.Context, name string, facts *Facts) error {
	var document struct {
		Package struct {
			Time      string `json:"time"`
			Type      string `json:"type"`
			Downloads struct {
				Monthly *int64 `json:"monthly"`
			} `json:"downloads"`
		} `json:"package"`
	}
	if err := c.get(ctx, c.endpoints.Packagist+"/packages/"+escapePath(strings.ToLower(name))+".json", &document); err != nil {
		return err
	}

	pkg := document.Package
	facts.Created = parseTime(pkg.Time)
	if pkg.Downloads.Monthly != nil {
		facts.Downloads, facts.DownloadsPeriod = pkg.Downloads.Monthly, "last month"
	}
	switch pkg.Type {
	case "":
	case "composer-plugin", "composer-installer":
		facts.Scripts, facts.ScriptsNote = ScriptsYes, "a Composer plugin runs code during install"
	default:
		facts.Scripts, facts.ScriptsNote = ScriptsNo, "Composer runs no scripts of dependencies"
	}

	return nil
}

type nugetPage struct {
	ID    string `json:"@id"`
	Items []struct {
		Entry struct {
			Published string `json:"published"`
		} `json:"catalogEntry"`
	} `json:"items"`
}

func (c *Client) nuget(ctx context.Context, name string, facts *Facts) error {
	var index struct {
		Items []nugetPage `json:"items"`
	}
	lower := strings.ToLower(name)
	if err := c.get(ctx, c.endpoints.NuGet+"/v3/registration5-gz-semver2/"+url.PathEscape(lower)+"/index.json", &index); err != nil {
		return err
	}

	// De pagina's lopen van oud naar nieuw. Staat de eerste er niet bij, dan haalt de app hem op, maar
	// alleen van hetzelfde adres.
	if len(index.Items) > 0 {
		page := index.Items[0]
		if len(page.Items) == 0 && strings.HasPrefix(page.ID, c.endpoints.NuGet+"/") {
			if c.get(ctx, page.ID, &page) != nil {
				page.Items = nil
			}
		}
		for _, item := range page.Items {
			facts.Created = earliest(facts.Created, parseTime(item.Entry.Published))
		}
	}

	var search struct {
		Data []struct {
			ID      string `json:"id"`
			Version string `json:"version"`
			Total   *int64 `json:"totalDownloads"`
		} `json:"data"`
	}
	query := url.Values{"q": {"packageid:" + name}, "prerelease": {"true"}, "semVerLevel": {"2.0.0"}}
	if c.get(ctx, c.endpoints.NuGetSearch+"/query?"+query.Encode(), &search) == nil {
		for _, found := range search.Data {
			if !strings.EqualFold(found.ID, name) {
				continue
			}
			facts.Latest = found.Version
			if found.Total != nil {
				facts.Downloads, facts.DownloadsPeriod = found.Total, "in total"
			}
		}
	}
	facts.ScriptsNote = "NuGet does not say whether the package runs code at build time"

	return nil
}
