package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Ondertekenen doet git zelf: met commit.gpgsign aan ondertekent elke commit die git maakt, ook die
// van revert, cherry-pick, merge, rebase en commit-tree (de proef-merge van de wachtrij). Dit bestand
// leest de instellingen daarvoor, herkent waarom ondertekenen mislukte, en leest en controleert de
// handtekening van commits.

// EffectiveConfig geeft een waarde zoals git hem in dir gebruikt, met de scope waar hij vandaan
// komt; leeg als hij nergens staat. typ is "" of een --type van git config: "bool" geeft "true" of
// "false", "path" zet ~ om naar de thuismap.
func (r *Runner) EffectiveConfig(ctx context.Context, dir, key, typ string) (IdentityValue, error) {
	args := []string{"config", "--show-scope", "-z"}
	if typ != "" {
		args = append(args, "--type="+typ)
	}
	out, err := r.Read(ctx, dir, append(args, "--get", key)...)
	if isExit(err, 1) {
		return IdentityValue{}, nil
	}
	if err != nil {
		return IdentityValue{}, err
	}

	// "<scope>\0<waarde>\0"
	scope, value, _ := strings.Cut(strings.TrimSuffix(string(out), "\x00"), "\x00")

	return IdentityValue{Value: value, Scope: scope}, nil
}

// ConfigEntry is één waarde uit de git-config, met de scope waar hij staat.
type ConfigEntry struct {
	// Scope is "system", "global", "local", "worktree" of "command".
	Scope string
	// Key is zoals git hem geeft: sectie en naam in kleine letters ("gpg.ssh.allowedsignersfile").
	Key   string
	Value string
	// NoValue: de sleutel staat er zonder "=", wat voor een ja/nee-waarde waar is.
	NoValue bool
}

// ConfigList geeft de hele config zoals git hem in dir leest (dir mag buiten een repository
// liggen), van de systeemconfig tot de repository en met includes: bij dezelfde sleutel geldt de
// laatste. Eén aanroep in plaats van één per sleutel: op Windows scheelt dat per git-proces.
func (r *Runner) ConfigList(ctx context.Context, dir string) ([]ConfigEntry, error) {
	out, err := r.Read(ctx, dir, "config", "--list", "--show-scope", "-z")
	if err != nil {
		return nil, err
	}

	// Per waarde "<scope>\0<sleutel>\n<waarde>\0", of "<scope>\0<sleutel>\0" zonder waarde.
	fields := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	entries := make([]ConfigEntry, 0, len(fields)/2)
	for i := 0; i+1 < len(fields); i += 2 {
		key, value, hasValue := strings.Cut(fields[i+1], "\n")
		entries = append(entries, ConfigEntry{Scope: fields[i], Key: key, Value: value, NoValue: !hasValue})
	}

	return entries, nil
}

// SigningProblemKind is waarom git een commit niet kon ondertekenen.
type SigningProblemKind string

// De soorten problemen bij ondertekenen.
const (
	// SigningPassphrase: de sleutel heeft een passphrase, en die kwam er niet (geannuleerd, fout, of
	// geen askpass) en ssh-agent had de sleutel niet.
	SigningPassphrase SigningProblemKind = "passphrase"
	// SigningProgramMissing: git kon ssh-keygen (of gpg) niet starten, of de versie kent -Y sign niet.
	SigningProgramMissing SigningProblemKind = "program"
	// SigningKeyMissing: user.signingkey staat niet ingesteld, of wijst naar een sleutel die er niet
	// (meer) is.
	SigningKeyMissing SigningProblemKind = "key"
	// SigningOther: ondertekenen mislukte om een andere reden; de melding van git zegt welke.
	SigningOther SigningProblemKind = "other"
)

// SigningProblem is een mislukte ondertekening.
type SigningProblem struct {
	Kind SigningProblemKind
	// Program is bij SigningProgramMissing het programma dat git niet kon starten, als git het noemt.
	Program string
}

// cannotRun is de melding van git als een programma niet start: "cannot run ssh-keygen: No such
// file or directory" (Linux) of "cannot spawn ssh-keygen: …" (Git for Windows).
var cannotRun = regexp.MustCompile(`cannot (?:run|spawn) ([^\s:]+(?: [^\s:]+)*):`)

// FindSigningProblem zegt of stderr van een commando dat een commit maakt een mislukte
// ondertekening meldt, en waarom. De meldingen van ssh-keygen zijn nooit vertaald; die van git
// alleen als de gebruiker een andere taal instelde, en dan valt het terug op SigningOther of op
// niets.
func FindSigningProblem(stderr string) (SigningProblem, bool) {
	sshKeygen := strings.Contains(stderr, "ssh-keygen")
	wrote := strings.Contains(stderr, "failed to write commit object") || strings.Contains(stderr, "failed to sign") ||
		strings.Contains(stderr, "unable to sign the tag")
	switch {
	case strings.Contains(stderr, "incorrect passphrase supplied to decrypt private key"),
		strings.Contains(stderr, "ssh_askpass:") && wrote:
		return SigningProblem{Kind: SigningPassphrase}, true
	case strings.Contains(stderr, "ssh-keygen -Y sign is needed"):
		return SigningProblem{Kind: SigningProgramMissing, Program: "ssh-keygen"}, true
	case strings.Contains(stderr, "user.signingKey needs to be set"),
		strings.Contains(stderr, "Couldn't load public key"),
		strings.Contains(stderr, "Load key") && strings.Contains(stderr, "No such file or directory"):
		return SigningProblem{Kind: SigningKeyMissing}, true
	}

	if match := cannotRun.FindStringSubmatch(stderr); match != nil && (wrote || sshKeygen) {
		return SigningProblem{Kind: SigningProgramMissing, Program: match[1]}, true
	}
	if strings.Contains(stderr, "gpg failed to sign the data") || strings.Contains(stderr, "unable to sign the tag") ||
		(wrote && (sshKeygen || strings.Contains(stderr, "signing"))) {
		return SigningProblem{Kind: SigningOther}, true
	}

	return SigningProblem{}, false
}

// SignatureFormat is het soort handtekening op een commit.
type SignatureFormat string

// De soorten handtekeningen, met de namen van gpg.format.
const (
	SignatureSSH     SignatureFormat = "ssh"
	SignatureOpenPGP SignatureFormat = "openpgp"
	SignatureX509    SignatureFormat = "x509"
)

// CommitSignature is de handtekening in een commit-object, zonder hem te controleren.
type CommitSignature struct {
	Format SignatureFormat
	// Armored is de handtekening zoals in het object, met de BEGIN- en END-regels.
	Armored string
}

// maxSignedCommits is het grootste aantal commits waarvan CommitSignatures en VerifySignatures in
// één keer de handtekening lezen.
const maxSignedCommits = 500

// CommitSignatures leest de handtekening uit de objecten van commits hashes (volledige hashes), in
// één git-aanroep en zonder ssh-keygen of gpg te starten. Commits zonder handtekening staan niet in
// het antwoord.
func (r *Runner) CommitSignatures(ctx context.Context, root string, hashes []string) (map[string]CommitSignature, error) {
	result := map[string]CommitSignature{}
	if len(hashes) == 0 {
		return result, nil
	}
	if len(hashes) > maxSignedCommits {
		return nil, fmt.Errorf("git: at most %d commits at once", maxSignedCommits)
	}
	for _, hash := range hashes {
		if !FullHash(hash) {
			return nil, ErrInvalidRevision
		}
	}

	input := strings.Join(hashes, "\n") + "\n"
	out, err := r.RunInput(ctx, root, []byte(input), "cat-file", "--batch")
	if err != nil {
		return nil, err
	}

	reader := bufio.NewReader(bytes.NewReader(out))
	for range hashes {
		header, err := reader.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("git cat-file: %w", err)
		}
		// "<hash> commit <grootte>", of "<hash> missing".
		fields := strings.Fields(header)
		if len(fields) != 3 {
			continue
		}
		size, err := strconv.Atoi(fields[2])
		if err != nil || size < 0 {
			return nil, fmt.Errorf("git cat-file: unexpected header %q", header)
		}
		body := make([]byte, size+1)
		if _, err := io.ReadFull(reader, body); err != nil {
			return nil, fmt.Errorf("git cat-file: %w", err)
		}
		if fields[1] != "commit" {
			continue
		}
		if signature, ok := parseCommitSignature(body[:size]); ok {
			result[fields[0]] = signature
		}
	}

	return result, nil
}

// parseCommitSignature haalt de handtekening uit de kop van een commit-object: het veld gpgsig (of
// gpgsig-sha256 in een SHA-256-repository), met de volgende regels ingesprongen met één spatie.
func parseCommitSignature(object []byte) (CommitSignature, bool) {
	headerEnd := bytes.Index(object, []byte("\n\n"))
	if headerEnd < 0 {
		headerEnd = len(object)
	}

	var lines []string
	inSignature := false
	for _, line := range strings.Split(string(object[:headerEnd]), "\n") {
		switch {
		case inSignature && strings.HasPrefix(line, " "):
			lines = append(lines, line[1:])
		case inSignature:
			inSignature = false
		case strings.HasPrefix(line, "gpgsig ") || strings.HasPrefix(line, "gpgsig-sha256 "):
			if len(lines) > 0 {
				// Een tweede handtekening (de andere hash) voegt niets toe.
				continue
			}
			_, first, _ := strings.Cut(line, " ")
			lines = append(lines, first)
			inSignature = true
		}
	}
	if len(lines) == 0 {
		return CommitSignature{}, false
	}

	armored := strings.Join(lines, "\n")

	return CommitSignature{Format: armoredFormat(armored), Armored: armored}, true
}

// armoredFormat is het soort handtekening, aan de BEGIN-regel te zien.
func armoredFormat(armored string) SignatureFormat {
	switch {
	case strings.HasPrefix(armored, "-----BEGIN SSH SIGNATURE-----"):
		return SignatureSSH
	case strings.HasPrefix(armored, "-----BEGIN SIGNED MESSAGE-----"):
		return SignatureX509
	default:
		return SignatureOpenPGP
	}
}

// SignatureCheck is wat git van een handtekening vindt (de velden %G? en verder van git log).
type SignatureCheck struct {
	// Result is %G?: G goed, B fout, U goed maar onbekende geldigheid, X verlopen handtekening,
	// Y verlopen sleutel, R ingetrokken sleutel, E niet te controleren, N geen of niet gecontroleerd.
	Result string
	// Signer is %GS: wie ondertekende (bij SSH het e-mailadres uit allowed signers).
	Signer string
	// Key is %GK, Fingerprint %GF.
	Key         string
	Fingerprint string
	// Trust is %GT: "undefined", "never", "marginal", "fully" of "ultimate".
	Trust string
}

type signingArgsKey struct{}

// WithSigningArgs geeft een context waarin git handtekeningen controleert met de opties args (-c gpg.program=…), vóór het
// subcommando. Zonder blijft het zoals git het uit de config van de repository leest.
func WithSigningArgs(ctx context.Context, args []string) context.Context {
	return context.WithValue(ctx, signingArgsKey{}, args)
}

// signingArgs zijn de opties uit WithSigningArgs, of geen.
func signingArgs(ctx context.Context) []string {
	args, _ := ctx.Value(signingArgsKey{}).([]string)

	return args
}

// GlobalSigningArgs zijn de -c-opties die de programma's voor het controleren van handtekeningen (gpg, ssh-keygen, gpgsm) uit de
// globale en de systeemconfig nemen, met de standaard als die niet gezet zijn. Een repository die zijn eigen .git meebrengt, kan
// in zijn eigen config een ander programma zetten; git start dat bij elke controle van een handtekening (git log %G?, verify-tag).
func (r *Runner) GlobalSigningArgs(ctx context.Context) []string {
	var args []string
	for _, program := range []struct{ key, fallback string }{
		{"gpg.program", "gpg"}, {"gpg.ssh.program", "ssh-keygen"}, {"gpg.x509.program", "gpgsm"},
	} {
		value, err := r.GlobalConfig(ctx, program.key)
		if err != nil || value == "" {
			value = program.fallback
		}
		args = append(args, "-c", program.key+"="+value)
	}
	// gpg.openpgp.program is de andere naam voor gpg.program; de laatste wint, dus ook die van de repository overschrijven.
	return append(args, "-c", "gpg.openpgp.program="+strings.TrimPrefix(args[1], "gpg.program="))
}

// VerifySignatures laat git de handtekeningen van commits hashes controleren. Dat start per
// ondertekende commit ssh-keygen of gpg, dus alleen voor de commits die het nodig hebben.
func (r *Runner) VerifySignatures(ctx context.Context, root string, hashes []string) (map[string]SignatureCheck, error) {
	result := map[string]SignatureCheck{}
	if len(hashes) == 0 {
		return result, nil
	}
	if len(hashes) > maxSignedCommits {
		return nil, fmt.Errorf("git: at most %d commits at once", maxSignedCommits)
	}
	for _, hash := range hashes {
		if !FullHash(hash) {
			return nil, ErrInvalidRevision
		}
	}

	// --no-walk=unsorted: precies deze commits, in deze volgorde. --no-show-signature: ook met
	// log.showSignature aan alleen het formaat.
	args := append(signingArgs(ctx), []string{
		"log", "--no-walk=unsorted", "--no-show-signature",
		"--format=%H%x00%G?%x00%GS%x00%GK%x00%GF%x00%GT%x1e",
	}...)
	args = append(args, hashes...)
	out, err := r.Read(ctx, root, args...)
	if err != nil {
		return nil, err
	}

	for _, record := range strings.Split(string(out), "\x1e") {
		fields := strings.Split(strings.TrimLeft(record, "\n"), "\x00")
		if len(fields) != 6 || !FullHash(fields[0]) {
			continue
		}
		result[fields[0]] = SignatureCheck{
			Result:      fields[1],
			Signer:      fields[2],
			Key:         fields[3],
			Fingerprint: fields[4],
			Trust:       fields[5],
		}
	}

	return result, nil
}
