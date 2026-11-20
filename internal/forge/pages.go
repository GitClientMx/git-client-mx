package forge

// CommitURL is de pagina op de forge waar de CI van een commit te zien is: de checks bij GitHub, de
// pipelines bij GitLab, de commit zelf bij Forgejo (die de uitslag er naast zet). Leeg voor een
// forge waarvan de app de pagina niet kent.
func CommitURL(kind Kind, remote Remote, sha string) string {
	base := remote.WebURL() + "/" + remote.Path

	switch kind {
	case GitHub:
		return base + "/commit/" + sha + "/checks"
	case GitLab:
		return base + "/-/commit/" + sha + "/pipelines"
	case Forgejo:
		return base + "/commit/" + sha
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
	default:
		return ""
	}
}
