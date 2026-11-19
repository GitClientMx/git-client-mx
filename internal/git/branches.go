package git

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Branch is een lokale of remote branch.
type Branch struct {
	// Name is de korte naam: "main" of "origin/main".
	Name   string
	Remote bool
	// Current betekent dat HEAD naar deze (lokale) branch wijst.
	Current bool
	Commit  string
	// Upstream is de remote branch die deze lokale branch volgt, zoals "origin/main"; leeg als
	// er geen is.
	Upstream string
	// UpstreamGone betekent dat de upstream is ingesteld maar niet meer bestaat, bijvoorbeeld na
	// het verwijderen op de server en een fetch met --prune.
	UpstreamGone bool
	// Ahead en Behind tellen de commits ten opzichte van de upstream.
	Ahead      int
	Behind     int
	Subject    string
	CommitTime time.Time
}

// Tag is een tag met de commit waar hij naar wijst.
type Tag struct {
	Name string
	// Commit is de commit, ook bij een geannoteerde tag (die zelf een tag-object is).
	Commit     string
	Subject    string
	CommitTime time.Time
	// Annotated: een tag-object met bericht, geen lichte tag.
	Annotated bool
	// Signed is het soort handtekening op de tag, of leeg als hij er geen heeft. De handtekening is
	// hier niet gecontroleerd (zie VerifyTag).
	Signed SignatureFormat
}

// ErrInvalidBranchName betekent dat git de naam niet als branchnaam accepteert.
var ErrInvalidBranchName = errors.New("git: invalid branch name")

// Velden gescheiden door NUL, records door RS; for-each-ref vertaalt %00 en %1e zelf.
const (
	branchFormat = "%(refname)%00%(objectname)%00%(HEAD)%00%(upstream:short)%00%(upstream:track,nobracket)%00%(committerdate:unix)%00%(contents:subject)%1e"
	tagFormat    = "%(refname:short)%00%(objectname)%00%(*objectname)%00%(creatordate:unix)%00%(contents:subject)%00%(objecttype)%00%(contents:signature)%1e"
)

// Branches geeft de lokale en remote branches, op naam gesorteerd.
func (r *Runner) Branches(ctx context.Context, root string) ([]Branch, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--format="+branchFormat, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}

	return parseBranches(out)
}

// Tags geeft de tags, de nieuwste eerst: op de datum van het tag-object, of bij een lichte tag
// die van de commit. Bij dezelfde datum gaat de hoogste versie voor, zodat v1.10 boven v1.9 staat.
func (r *Runner) Tags(ctx context.Context, root string) ([]Tag, error) {
	// Bij meer dan één --sort is de laatste de hoofdsleutel.
	out, err := r.Read(ctx, root, "for-each-ref", "--sort=-version:refname", "--sort=-creatordate", "--format="+tagFormat, "refs/tags")
	if err != nil {
		return nil, err
	}

	var tags []Tag
	for _, record := range records(out) {
		fields := strings.Split(record, "\x00")
		if len(fields) != 7 {
			return nil, fmt.Errorf("git for-each-ref: unexpected record %q", record)
		}

		tag := Tag{Name: fields[0], Commit: fields[1], Subject: fields[4], Annotated: fields[5] == "tag"}
		if armored := strings.TrimSpace(fields[6]); armored != "" {
			tag.Signed = armoredFormat(armored)
		}
		// Bij een geannoteerde tag is objectname het tag-object en *objectname de commit.
		if fields[2] != "" {
			tag.Commit = fields[2]
		}
		if seconds, err := strconv.ParseInt(fields[3], 10, 64); err == nil {
			tag.CommitTime = time.Unix(seconds, 0).UTC()
		}
		tags = append(tags, tag)
	}

	return tags, nil
}

func parseBranches(out []byte) ([]Branch, error) {
	var branches []Branch

	for _, record := range records(out) {
		fields := strings.Split(record, "\x00")
		if len(fields) != 7 {
			return nil, fmt.Errorf("git for-each-ref: unexpected record %q", record)
		}

		ref := fields[0]
		branch := Branch{Commit: fields[1], Current: fields[2] == "*", Upstream: fields[3], Subject: fields[6]}

		switch {
		case strings.HasPrefix(ref, "refs/heads/"):
			branch.Name = strings.TrimPrefix(ref, "refs/heads/")
		case strings.HasPrefix(ref, "refs/remotes/"):
			branch.Name = strings.TrimPrefix(ref, "refs/remotes/")
			branch.Remote = true
			// origin/HEAD wijst alleen naar de standaardbranch van de remote.
			if strings.HasSuffix(branch.Name, "/HEAD") {
				continue
			}
		default:
			continue
		}

		branch.Ahead, branch.Behind, branch.UpstreamGone = parseTrack(fields[4])
		if seconds, err := strconv.ParseInt(fields[5], 10, 64); err == nil {
			branch.CommitTime = time.Unix(seconds, 0).UTC()
		}
		branches = append(branches, branch)
	}

	return branches, nil
}

// parseTrack leest %(upstream:track,nobracket): "ahead 2", "behind 1", "ahead 2, behind 1",
// "gone", of leeg als de branch gelijk is aan zijn upstream (of er geen heeft).
func parseTrack(track string) (ahead, behind int, gone bool) {
	if track == "gone" {
		return 0, 0, true
	}

	for _, part := range strings.Split(track, ", ") {
		word, number, _ := strings.Cut(part, " ")
		n, err := strconv.Atoi(number)
		if err != nil {
			continue
		}

		switch word {
		case "ahead":
			ahead = n
		case "behind":
			behind = n
		}
	}

	return ahead, behind, false
}

// records splitst uitvoer met RS als scheiding; git zet na elk record nog een regeleinde.
func records(out []byte) []string {
	var result []string

	for _, record := range strings.Split(string(out), "\x1e") {
		record = strings.TrimLeft(record, "\n")
		if record != "" {
			result = append(result, record)
		}
	}

	return result
}

// CheckBranchName controleert een nieuwe branchnaam zoals git dat doet, en geeft de naam zoals
// git hem zou opslaan.
func (r *Runner) CheckBranchName(ctx context.Context, root, name string) (string, error) {
	// Een naam die met "-" begint, zou check-ref-format zelf als optie lezen. "@" is als ref
	// verboden, maar --branch leest het als afkorting voor HEAD en laat het soms door.
	if name == "" || name == "@" || strings.HasPrefix(name, "-") {
		return "", ErrInvalidBranchName
	}

	out, err := r.Read(ctx, root, "check-ref-format", "--branch", name)
	if isExit(err, 128) || isExit(err, 1) {
		return "", ErrInvalidBranchName
	}
	if err != nil {
		return "", err
	}

	// --branch klapt afkortingen uit: "@" wordt de huidige branch, "@{-1}" de vorige. Als naam
	// voor een nieuwe branch is dat nooit de bedoeling.
	checked := strings.TrimSpace(string(out))
	if checked != name {
		return "", ErrInvalidBranchName
	}

	return checked, nil
}

// upstreamOf geeft de upstream van lokale branch name, zoals "origin/main"; leeg als er geen is.
// Via for-each-ref, zodat de naam nooit als optie of revisie-uitdrukking gelezen wordt.
func (r *Runner) upstreamOf(ctx context.Context, root, name string) (string, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(upstream:short)", "refs/heads/"+name)
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}
