package git

import (
	"context"
	"strings"
)

// Tags op een remote: opzoeken waar een tag daar staat en hem verwijderen, met een lease op dat object.

// RemoteTag geeft het object waar tag name op remote naar wijst, en de commit daarachter; allebei leeg als de remote
// de tag niet heeft. Bij een lichte tag zijn ze gelijk.
func (r *Runner) RemoteTag(ctx context.Context, root, remote, name string) (object, commit string, err error) {
	if remote == "" || strings.HasPrefix(remote, "-") || name == "" || strings.HasPrefix(name, "-") {
		return "", "", ErrInvalidRevision
	}

	ref := "refs/tags/" + name
	// "^{}" is de regel met de commit achter een geannoteerde tag.
	out, err := r.Run(ctx, root, "ls-remote", "--end-of-options", remote, ref, ref+"^{}")
	if err != nil {
		return "", "", err
	}

	for line := range strings.Lines(string(out)) {
		hash, found, ok := strings.Cut(strings.TrimRight(line, "\r\n"), "\t")
		if !ok {
			continue
		}
		// ls-remote past het patroon op het staartstuk toe; alleen de ref zelf telt.
		switch found {
		case ref:
			object = hash
		case ref + "^{}":
			commit = hash
		}
	}
	if commit == "" {
		commit = object
	}

	return object, commit, nil
}

// DeleteRemoteTag verwijdert tag name op remote, alleen als hij daar nog naar object expect wijst. Anders is de fout
// ErrLeaseStale.
func (r *Runner) DeleteRemoteTag(ctx context.Context, root, remote, name, expect string) error {
	if remote == "" || strings.HasPrefix(remote, "-") || name == "" || strings.HasPrefix(name, "-") || !FullHash(expect) {
		return ErrInvalidRevision
	}

	ref := "refs/tags/" + name
	out, err := r.RunProgress(ctx, root, nil, "push", "--porcelain", "--force-with-lease="+ref+":"+expect, "--end-of-options", remote, ":"+ref)
	for line := range strings.Lines(string(out)) {
		if strings.HasPrefix(line, "!\t") && strings.Contains(line, "(stale info)") {
			return ErrLeaseStale
		}
	}

	return err
}

// RestoreTag zet een verwijderde tag terug op object, alleen als er intussen geen tag met die naam is.
func (r *Runner) RestoreTag(ctx context.Context, root, name, object string) error {
	if !FullHash(object) {
		return ErrInvalidRevision
	}

	// Een lege oude waarde: de ref mag nog niet bestaan.
	_, err := r.Run(ctx, root, "update-ref", "--no-deref", "refs/tags/"+name, object, "")

	return err
}
