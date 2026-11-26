package services

import (
	"context"
	"strings"
	"unicode/utf8"

)

// maxRequestTemplate is hoe groot een sjabloon mag zijn; een groter bestand is geen sjabloon.
const maxRequestTemplate = 64 * 1024

// requestTemplatePaths zijn de plekken waar de forges het sjabloon van een pull of merge request
// zoeken, in de volgorde waarin de app ze probeert: eerst GitHub, dan GitLab, dan Forgejo en Gitea.
// Elke naam komt voor in de root, in docs/ en in de map van de forge.
var requestTemplatePaths = []string{
	".github/pull_request_template.md",
	".github/PULL_REQUEST_TEMPLATE.md",
	"pull_request_template.md",
	"PULL_REQUEST_TEMPLATE.md",
	"docs/pull_request_template.md",
	"docs/PULL_REQUEST_TEMPLATE.md",
	".gitlab/merge_request_templates/Default.md",
	".gitea/pull_request_template.md",
	".gitea/PULL_REQUEST_TEMPLATE.md",
	".forgejo/pull_request_template.md",
	".forgejo/PULL_REQUEST_TEMPLATE.md",
}

// PullRequestTemplate geeft het sjabloon voor een pull of merge request met base als basis-branch,
// of een lege tekst als de repository er geen heeft. Het sjabloon komt uit git (de basis-branch,
// anders die branch op de remote), niet uit de werkmap: wat de gebruiker daar half af heeft, hoort
// er niet in. Een sjabloon dat niet gelezen kan worden, is geen fout: de gebruiker vult dan zelf in.
func (s *ForgeService) PullRequestTemplate(ctx context.Context, root, base string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}

	runner := s.workspace.git
	if _, err := runner.CheckBranchName(ctx, root, base); err != nil {
		return "", toError(err)
	}

	revisions := []string{"refs/heads/" + base}
	if remote, err := runner.RemoteName(ctx, root); err == nil && remote != "" {
		revisions = append(revisions, "refs/remotes/"+remote+"/"+base)
	}

	for _, revision := range revisions {
		if _, err := runner.Read(ctx, root, "rev-parse", "--verify", "--quiet", "--end-of-options", revision+"^{commit}"); err != nil {
			continue
		}
		for _, path := range requestTemplatePaths {
			text, err := runner.BlobAt(ctx, root, revision+":"+path, maxRequestTemplate)
			if err != nil || text == nil || !utf8.Valid(text) || strings.TrimSpace(string(text)) == "" {
				continue
			}

			return strings.ReplaceAll(string(text), "\r\n", "\n"), nil
		}

		// Het sjabloon van de eerste branch die bestaat; staat het daar niet, dan ook niet op de remote.
		return "", nil
	}

	return "", nil
}

