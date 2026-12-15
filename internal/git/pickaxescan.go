package git

import (
	"context"
	"strings"
)

// Zoeken in de wijzigingen in stappen. `git log -S` kan niet hervat worden: --skip telt treffers,
// dus een volgende pagina laat git opnieuw door alle commits van de vorige pagina's diffen. Hier
// gaat het in twee delen: RevList geeft goedkoop (zonder diffs) alle commits in logvolgorde, en
// LogAmong laat git alleen in een stuk daarvan zoeken. Wie het stuk bijhoudt waar hij was, gaat
// verder waar hij ophield, en weet ook echt hoeveel commits er gecontroleerd zijn.

// RevList geeft de hashes van alle commits die Log doorloopt, in dezelfde volgorde, zonder
// bericht-, auteur- of inhoudsfilter: alleen het pad beperkt de lijst.
func (r *Runner) RevList(ctx context.Context, root string, opt LogOptions) ([]string, error) {
	args := []string{"rev-list", "--date-order"}

	born, err := r.hasHead(ctx, root)
	if err != nil {
		return nil, err
	}
	if opt.All {
		args = append(args, "--branches", "--remotes", "--tags")
	} else if !born {
		return nil, nil
	}
	if born {
		args = append(args, "HEAD", "--glob=refs/bisect/*")
	}

	args = append(args, "--")
	if opt.Path != "" {
		args = append(args, opt.Path)
	}

	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	return strings.Fields(string(out)), nil
}

// FollowsRenames zegt of Log bij deze opties de historie van één bestand over hernoemingen heen
// volgt (--follow). Dan is de lijst van RevList niet voldoende om in te zoeken.
func (r *Runner) FollowsRenames(ctx context.Context, root string, opt LogOptions) bool {
	return opt.Path != "" && r.IsFileAtHead(ctx, root, opt.Path)
}

// LogAmong is Log, maar alleen over de gegeven commits (in die volgorde): git kijkt niet naar hun
// ouders. Met de filters van opt (bericht, auteur, inhoud, pad) blijven de commits over die
// erbij passen. Skip, Limit en All doen hier niets.
func (r *Runner) LogAmong(ctx context.Context, root string, hashes []string, opt LogOptions) ([]Commit, error) {
	if len(hashes) == 0 {
		return nil, nil
	}

	args := []string{"log", "--no-walk=unsorted", "--decorate=full", "--format=" + logFormat}
	if opt.Grep != "" {
		args = append(args, "--grep="+opt.Grep)
	}
	if opt.Author != "" {
		args = append(args, "--author="+opt.Author)
	}
	if opt.Content != "" {
		// --no-textconv: zonder start git een diff.<driver>.textconv uit de config van de repository, ook bij zoeken.
		args = append(args, "--no-textconv", pickaxeArg(opt.Content, opt.ContentRegex))
	}
	// Zie Log: onderscheid in hoofdletters geldt in git voor alle filters tegelijk.
	if opt.Grep != "" || opt.Author != "" || opt.Content != "" {
		args = append(args, "--regexp-ignore-case")
	}
	if opt.Grep != "" || opt.Author != "" {
		args = append(args, "--fixed-strings")
	}

	// De hashes via stdin: een stuk van duizenden past niet op de opdrachtregel van Windows.
	args = append(args, "--stdin", "--")
	if opt.Path != "" {
		args = append(args, opt.Path)
	}

	out, err := r.run(ctx, root, true, []byte(strings.Join(hashes, "\n")+"\n"), args)
	if err != nil {
		if opt.Content != "" {
			return nil, asRegexError(err)
		}

		return nil, err
	}

	return parseCommits(out)
}
