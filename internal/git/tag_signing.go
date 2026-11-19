package git

import (
	"context"
	"fmt"
	"regexp"
	"strings"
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
	result, err := r.Exec(ctx, root, true, "verify-tag", "refs/tags/"+name)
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
