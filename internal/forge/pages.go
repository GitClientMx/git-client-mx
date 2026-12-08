package forge

import (
	"net/url"
	"strings"
)

// CommitURL is de pagina op de forge waar de CI van een commit te zien is: de checks bij GitHub, de
// pipelines bij GitLab, de commit zelf bij Forgejo en Bitbucket (die de uitslag er naast zetten). Leeg
// voor een forge waarvan de app de pagina niet kent.
func CommitURL(kind Kind, remote Remote, sha string) string {
	base := remote.WebURL() + "/" + remote.Path

	switch kind {
	case GitHub:
		return base + "/commit/" + sha + "/checks"
	case GitLab:
		return base + "/-/commit/" + sha + "/pipelines"
	case Forgejo:
		return base + "/commit/" + sha
	case Bitbucket:
		return base + "/commits/" + sha
	default:
		return ""
	}
}

// IssueURL is de pagina van een issue op de forge: id is het nummer, of een sjabloon als "{id}". Leeg voor een forge
// waarvan de app de pagina niet kent.
func IssueURL(kind Kind, remote Remote, id string) string {
	base := remote.WebURL() + "/" + remote.Path

	switch kind {
	case GitHub, Forgejo:
		return base + "/issues/" + id
	case GitLab:
		return base + "/-/issues/" + id
	case Azure:
		adapter, err := newAzureAdapter(remote, nil)
		if err != nil {
			return ""
		}

		return adapter.API + "/" + url.PathEscape(adapter.Project) + "/_workitems/edit/" + id
	default:
		return ""
	}
}

// FileURL is de pagina op de forge van bestand of map item zoals het in commit sha stond. Leeg voor een forge waarvan de
// app de pagina niet kent.
func FileURL(kind Kind, remote Remote, sha, item string, folder bool) string {
	base := remote.WebURL() + "/" + remote.Path

	parts := strings.Split(strings.Trim(item, "/"), "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	escaped := strings.Join(parts, "/")

	view := "blob"
	if folder {
		view = "tree"
	}

	switch kind {
	case GitHub:
		return base + "/" + view + "/" + sha + "/" + escaped
	case GitLab:
		return base + "/-/" + view + "/" + sha + "/" + escaped
	case Forgejo:
		return base + "/src/commit/" + sha + "/" + escaped
	default:
		return ""
	}
}
