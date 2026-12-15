package git

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Ondertekende tags: de handtekening staat in het tag-object, achter het bericht. for-each-ref
// geeft hem als %(contents:signature), zonder ssh-keygen of gpg te starten; controleren doet
// `git verify-tag`, en alleen voor de tags die het nodig hebben.

// SignedTag is een ondertekende tag, zonder dat de handtekening gecontroleerd is.
type SignedTag struct {
	// Object is het tag-object. Een andere tag met dezelfde naam (opnieuw gemaakt) heeft een ander
	// object, dus het is een goede sleutel voor een cache.
	Object  string
	Format  SignatureFormat
	Armored string
}

// SignedTags geeft de ondertekende tags, per naam. Lichte tags en tags zonder handtekening staan er
// niet in.
func (r *Runner) SignedTags(ctx context.Context, root string) (map[string]SignedTag, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(refname:short)%00%(objectname)%00%(contents:signature)%1e", "refs/tags")
	if err != nil {
		return nil, err
	}

	result := map[string]SignedTag{}
	for _, record := range records(out) {
		fields := strings.Split(record, "\x00")
		if len(fields) != 3 {
			return nil, fmt.Errorf("git for-each-ref: unexpected record %q", record)
		}
		if armored := strings.TrimSpace(fields[2]); armored != "" {
			result[fields[0]] = SignedTag{Object: fields[1], Format: armoredFormat(armored), Armored: armored}
		}
	}

	return result, nil
}

var (
	// goodSSH: `Good "git" signature for jan@example.invalid with ED25519 key SHA256:…`. Zonder
	// "for <principal>" (de sleutel staat niet in allowed signers) volgt "No principal matched."
	goodSSH       = regexp.MustCompile(`Good "[^"]*" signature(?: for (\S+))? with (\S+) key (\S+)`)
	goodOpenPGP   = regexp.MustCompile(`Good signature from "([^"]*)"`)
	signatureFail = regexp.MustCompile(`Could not verify signature|incorrect signature|BAD signature`)
)

// VerifyTag laat git de handtekening van tag name controleren (`git verify-tag`) en vertaalt de
// uitkomst naar dezelfde letters als %G? bij een commit: G goed, U goed maar de sleutel is niet
// bekend, B fout, E niet te controleren. Dat start ssh-keygen of gpg.
func (r *Runner) VerifyTag(ctx context.Context, root, name string) (SignatureCheck, error) {
	// De volledige ref: een naam die met - begint, wordt dan nooit een optie.
	result, err := r.Exec(ctx, root, true, append(signingArgs(ctx), "verify-tag", "refs/tags/"+name)...)
	if err != nil {
		return SignatureCheck{}, err
	}

	return parseTagVerification(string(result.Stdout)+"\n"+string(result.Stderr), result.ExitCode), nil
}

// parseTagVerification leest de uitvoer van git verify-tag. De meldingen van ssh-keygen zijn nooit
// vertaald; die van git zelf alleen als de gebruiker een andere taal instelde, en dan valt het
// terug op E.
func parseTagVerification(output string, exitCode int) SignatureCheck {
	if match := goodSSH.FindStringSubmatch(output); match != nil {
		check := SignatureCheck{Result: "G", Signer: match[1], Key: match[3], Fingerprint: match[3]}
		if exitCode != 0 || match[1] == "" {
			check.Result = "U"
		}

		return check
	}
	if match := goodOpenPGP.FindStringSubmatch(output); match != nil && exitCode == 0 {
		return SignatureCheck{Result: "G", Signer: match[1]}
	}
	if signatureFail.MatchString(output) {
		return SignatureCheck{Result: "B"}
	}

	return SignatureCheck{Result: "E"}
}

// createSignedTag voert `git tag --sign` uit en controleert daarna of de tag echt een handtekening
// heeft. Dat is nodig: git 2.43 meldt een mislukte ondertekening (een sleutel die er niet is, een
// passphrase die niet kwam) alleen op stderr, maakt dan toch een tag zonder handtekening en
// eindigt met exitcode 0. Een tag die er ondertekend uit moest zien, maar het niet is, is erger
// dan een fout; die tag halen we weer weg.
func (r *Runner) createSignedTag(ctx context.Context, root, name string, args []string) error {
	result, err := r.Exec(ctx, root, false, args...)
	if err != nil {
		return err
	}

	stderr := message(result.Stderr, result.Stdout)
	if result.ExitCode != 0 {
		return &Error{Args: args, ExitCode: result.ExitCode, Stderr: stderr}
	}

	signed, err := r.tagHasSignature(ctx, root, name)
	if err != nil {
		return err
	}
	if signed {
		return nil
	}

	// Ook als de aanroeper annuleerde: een half werk van ons laten we niet liggen.
	_ = r.DeleteTag(context.WithoutCancel(ctx), root, name)

	return &Error{Args: args, ExitCode: 128, Stderr: strings.TrimSpace(stderr + "\nfatal: unable to sign the tag")}
}

// tagHasSignature zegt of tag name een handtekening heeft. for-each-ref neemt een patroon: de naam
// "v1" valt ook samen met "v1/x", dus alleen de ref met precies deze naam telt.
func (r *Runner) tagHasSignature(ctx context.Context, root, name string) (bool, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(refname)%00%(contents:signature)%1e", "refs/tags/"+name)
	if err != nil {
		return false, err
	}

	for _, record := range records(out) {
		ref, armored, _ := strings.Cut(record, "\x00")
		if ref == "refs/tags/"+name {
			return strings.TrimSpace(armored) != "", nil
		}
	}

	return false, nil
}

// TagOptions zijn de keuzes bij CreateTag.
type TagOptions struct {
	// Message maakt er een geannoteerde tag van.
	Message string
	// Sign ondertekent de tag met de sleutel uit de git-config; het bericht is dan verplicht.
	Sign bool
}

// TagObject is wat refs/tags/name bevat: de hash van het tag-object bij een geannoteerde of
// ondertekende tag, of van de commit zelf bij een lichte tag. Leeg als de tag er niet is.
func (r *Runner) TagObject(ctx context.Context, root, name string) (string, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--format=%(refname)%00%(objectname)%1e", "refs/tags/"+name)
	if err != nil {
		return "", err
	}

	for _, record := range records(out) {
		ref, object, _ := strings.Cut(record, "\x00")
		if ref == "refs/tags/"+name {
			return strings.TrimSpace(object), nil
		}
	}

	return "", nil
}

// SetTagObject zet refs/tags/name op object, maar alleen als de tag nog op old staat: zo
// overschrijft hij niets wat intussen veranderde.
func (r *Runner) SetTagObject(ctx context.Context, root, name, object, old string) error {
	if !ValidHash(object) || !ValidHash(old) {
		return ErrInvalidRevision
	}

	_, err := r.Run(ctx, root, "update-ref", "--no-deref", "refs/tags/"+name, object, old)

	return err
}

// SignTag vervangt de bestaande tag name door een ondertekende op dezelfde commit, met bericht
// message. Het geeft de objecten van vóór en na.
//
// De ondertekende tag komt eerst onder een tijdelijke naam. Onderteken je met `git tag -s -f`, dan
// laat git 2.43 bij een mislukte ondertekening een niet-ondertekende tag achter onder de oude
// naam (zie createSignedTag): de oorspronkelijke tag zou weg zijn. Zo blijft hij staan tot de
// handtekening er echt is, en gaat de naam met één update-ref over.
func (r *Runner) SignTag(ctx context.Context, root, name, message string) (before, after string, err error) {
	before, err = r.TagObject(ctx, root, name)
	if err != nil {
		return "", "", err
	}
	if before == "" {
		return "", "", fmt.Errorf("tag %q does not exist", name)
	}
	commit, err := r.Read(ctx, root, "rev-parse", "--verify", "--end-of-options", "refs/tags/"+name+"^{commit}")
	if err != nil {
		return "", "", err
	}

	var random [4]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", "", err
	}
	temp := "git-client-mx-signing-" + hex.EncodeToString(random[:])
	args := []string{"tag", "--sign", "--message", message, "--end-of-options", temp, strings.TrimSpace(string(commit))}
	if err := r.createSignedTag(ctx, root, temp, args); err != nil {
		return "", "", err
	}
	// Ook als de aanroeper annuleert: de tijdelijke tag ruimen we altijd op.
	defer func() { _ = r.DeleteTag(context.WithoutCancel(ctx), root, temp) }()

	after, err = r.TagObject(ctx, root, temp)
	if err != nil {
		return "", "", err
	}
	if err := r.SetTagObject(ctx, root, name, after, before); err != nil {
		return "", "", err
	}

	return before, after, nil
}

// TagDetail is wat de tag zelf zegt: bericht en tagger. Een lichte tag heeft geen van beide.
type TagDetail struct {
	Name string
	// Commit is de commit waar de tag naar wijst, ook bij een geannoteerde tag.
	Commit    string
	Annotated bool
	// Signed is het soort handtekening, of leeg zonder (niet gecontroleerd, zie VerifyTag).
	Signed SignatureFormat
	// Message is het volledige bericht, zonder de handtekening.
	Message     string
	TaggerName  string
	TaggerEmail string
	TaggerTime  time.Time
}

// tagDetailFormat: velden gescheiden door NUL; het bericht staat voorlaatst en de handtekening laatst.
const tagDetailFormat = "%(refname)%00%(objectname)%00%(*objectname)%00%(objecttype)%00%(taggername)%00%(taggeremail)%00%(taggerdate:unix)%00%(contents:subject)%00%(contents:body)%00%(contents:signature)%1e"

// TagDetails geeft de details van tag name, of ErrTagNotFound als hij er niet is.
func (r *Runner) TagDetails(ctx context.Context, root, name string) (TagDetail, error) {
	out, err := r.Read(ctx, root, "for-each-ref", "--format="+tagDetailFormat, "refs/tags/"+name)
	if err != nil {
		return TagDetail{}, err
	}

	for _, record := range records(out) {
		fields := strings.Split(record, "\x00")
		if len(fields) != 10 {
			return TagDetail{}, fmt.Errorf("git for-each-ref: unexpected record %q", record)
		}
		if fields[0] != "refs/tags/"+name {
			continue
		}

		detail := TagDetail{Name: name, Commit: fields[1], Annotated: fields[3] == "tag", TaggerName: fields[4]}
		if fields[2] != "" {
			detail.Commit = fields[2]
		}
		detail.TaggerEmail = strings.Trim(fields[5], "<>")
		if seconds, err := strconv.ParseInt(fields[6], 10, 64); err == nil && fields[6] != "" {
			detail.TaggerTime = time.Unix(seconds, 0).UTC()
		}
		if detail.Annotated {
			detail.Message = strings.TrimSpace(strings.TrimSpace(fields[7]) + "\n\n" + strings.TrimSpace(fields[8]))
		}
		if armored := strings.TrimSpace(fields[9]); armored != "" {
			detail.Signed = armoredFormat(armored)
		}

		return detail, nil
	}

	return TagDetail{}, ErrTagNotFound
}

// ErrTagNotFound betekent dat de tag er niet is.
var ErrTagNotFound = errors.New("git: tag not found")
