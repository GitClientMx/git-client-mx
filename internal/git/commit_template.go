package git

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// MaxTemplateSize is de grootste commit.template die we lezen. Het pad kan uit de config van de
// repository komen, dus we lezen geen onbegrensd bestand.
const MaxTemplateSize = 64 * 1024

// CoAuthor is iemand die mee aan een commit werkte: komt als trailer Co-authored-by in het bericht.
type CoAuthor struct {
	Name  string
	Email string
	// Commits is bij een suggestie het aantal commits van deze persoon in de bekeken geschiedenis.
	Commits int
}

// Trailer is de waarde voor `git commit --trailer`: "Co-authored-by: Naam <e-mail>". Een naam of
// e-mail met een regeleinde of haakjes is geen geldige trailer.
func (c CoAuthor) Trailer() (string, error) {
	name := strings.TrimSpace(c.Name)
	email := strings.TrimSpace(c.Email)

	if name == "" || email == "" || strings.ContainsAny(name+email, "\r\n<>\x00") || !strings.Contains(email, "@") {
		return "", errors.New("git: invalid co-author")
	}

	return "Co-authored-by: " + name + " <" + email + ">", nil
}

// CommitTemplate leest het bestand uit commit.template. Leeg als er geen sjabloon is, het bestand
// ontbreekt, geen gewoon bestand is of groter is dan MaxTemplateSize. ~ is de thuismap (dat regelt
// git zelf), een relatief pad begint in de werkmap van de repository.
func (r *Runner) CommitTemplate(ctx context.Context, root string) (string, error) {
	out, err := r.Read(ctx, root, "config", "--type=path", "--get", "commit.template")
	if isExit(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}

	path := strings.TrimSpace(string(out))
	if path == "" {
		return "", nil
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > MaxTemplateSize {
		return "", nil
	}

	file, err := os.Open(path)
	if err != nil {
		return "", nil
	}
	defer func() { _ = file.Close() }()

	// De limiet geldt ook bij het lezen: het bestand kan na de Stat gegroeid zijn.
	data, err := io.ReadAll(io.LimitReader(file, MaxTemplateSize+1))
	if err != nil || len(data) > MaxTemplateSize {
		return "", nil
	}

	return string(data), nil
}

// CommentPrefix is waarmee een regel in een commitbericht een opmerking is: core.commentString,
// anders core.commentChar, anders "#". Bij "auto" kiest git zelf een teken dat nog niet voorkomt;
// wij nemen "#".
func (r *Runner) CommentPrefix(ctx context.Context, root string) string {
	for _, key := range []string{"core.commentstring", "core.commentchar"} {
		out, err := r.Read(ctx, root, "config", "--get", key)
		if err != nil {
			continue
		}

		value := strings.TrimRight(string(out), "\r\n")
		if value != "" && value != "auto" {
			return value
		}
	}

	return "#"
}

// StripComments haalt de regels weg die met prefix beginnen, en lege regels aan het begin en einde,
// zoals git bij het opschonen van een bericht doet.
func StripComments(message, prefix string) string {
	if prefix == "" {
		prefix = "#"
	}

	lines := strings.Split(strings.ReplaceAll(message, "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))

	for _, line := range lines {
		if !strings.HasPrefix(line, prefix) {
			kept = append(kept, strings.TrimRight(line, " \t"))
		}
	}

	return strings.Trim(strings.Join(kept, "\n"), "\n")
}

// CoAuthorSuggestions geeft de auteurs van de laatste limit commits (git shortlog -sne), de meeste
// commits eerst. Zonder commits is de lijst leeg.
func (r *Runner) CoAuthorSuggestions(ctx context.Context, root string, limit int) ([]CoAuthor, error) {
	if limit <= 0 {
		limit = 500
	}

	// HEAD als argument: zonder revisie leest shortlog stdin.
	out, err := r.Read(ctx, root, "shortlog", "-sne", "--no-merges", "--max-count="+strconv.Itoa(limit), "HEAD")
	if isExit(err, 128) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var result []CoAuthor

	for _, line := range strings.Split(string(out), "\n") {
		count, rest, found := strings.Cut(strings.TrimSpace(line), "\t")
		if !found {
			continue
		}

		rest = strings.TrimSpace(rest)
		open := strings.LastIndex(rest, "<")
		if open < 0 || !strings.HasSuffix(rest, ">") {
			continue
		}

		commits, _ := strconv.Atoi(strings.TrimSpace(count))
		result = append(result, CoAuthor{
			Name:    strings.TrimSpace(rest[:open]),
			Email:   rest[open+1 : len(rest)-1],
			Commits: commits,
		})
	}

	return result, nil
}
