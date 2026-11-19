package services

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

// tagInfo zoekt tag name in de lijst van BranchService.
func (e *signingEnv) tagInfo(name string) TagInfo {
	e.t.Helper()

	list, err := e.branches.List(context.Background(), e.root)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, tag := range list.Tags {
		if tag.Name == name {
			return tag
		}
	}
	e.t.Fatalf("tag %q staat niet in de lijst: %+v", name, list.Tags)

	return TagInfo{}
}

func (e *signingEnv) tagSignatures(names ...string) map[string]Signature {
	e.t.Helper()

	signatures, err := e.signing.TagSignatures(context.Background(), e.root, names)
	if err != nil {
		e.t.Fatal(err)
	}

	return signatures
}

func TestSignedTags(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	head, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	// Alleen de sleutel in de config; commit.gpgsign hoeft voor een tag niet aan.
	e.git("config", "gpg.format", "ssh")
	e.git("config", "user.signingkey", filepath.Join(e.sshDir, "id_test.pub"))

	// Licht, geannoteerd en ondertekend: de lijst zegt wat ze zijn.
	for _, req := range []TagRequest{
		{Name: "licht", Hash: head},
		{Name: "v0", Hash: head, Message: "  zonder handtekening  "},
		{Name: "v1", Hash: head, Message: "release 1", Sign: true},
	} {
		if err := e.branches.CreateTag(ctx, e.root, req); err != nil {
			t.Fatalf("CreateTag(%+v): %v", req, err)
		}
	}
	if got := e.tagInfo("licht"); got.Annotated || got.Signed != "" {
		t.Errorf("licht = %+v", got)
	}
	if got := e.tagInfo("v0"); !got.Annotated || got.Signed != "" || got.Subject != "zonder handtekening" || got.Commit != head {
		t.Errorf("v0 = %+v", got)
	}
	if got := e.tagInfo("v1"); !got.Annotated || got.Signed != "ssh" || got.Subject != "release 1" || got.Commit != head {
		t.Errorf("v1 = %+v", got)
	}

	// Zonder allowed signers: ondertekend, niet geverifieerd, met de eigen sleutel. Alleen een
	// ondertekende tag staat in het antwoord.
	signatures := e.tagSignatures("licht", "v0", "v1", "bestaat-niet")
	if len(signatures) != 1 {
		t.Fatalf("TagSignatures = %+v; alleen v1 is ondertekend", signatures)
	}
	got := signatures["v1"]
	if got.State != SignatureUnverified || got.Reason != ReasonNoAllowedSigners || got.Format != "ssh" || got.Key != e.key.Fingerprint || got.OwnKey != "id_test" {
		t.Errorf("zonder allowed signers = %+v", got)
	}

	// Met allowed signers van de app: geverifieerd, door wie.
	e.apply(SigningRequest{Action: SigningVerify, Scope: SigningLocal})
	got = e.tagSignatures("v1")["v1"]
	if got.State != SignatureVerified || got.Signer != "test@example.invalid" || got.Key != e.key.Fingerprint || got.OwnKey != "id_test" {
		t.Errorf("met allowed signers = %+v", got)
	}

	// Een tag waarvan het bericht na het ondertekenen veranderd is: een foute handtekening, ook als
	// de tag onder een andere naam staat.
	object, err := e.workspace.git.Read(ctx, e.root, "cat-file", "tag", "v1")
	if err != nil {
		t.Fatal(err)
	}
	forged := strings.Replace(string(object), "release 1", "release 2", 1)
	hash, err := e.workspace.git.RunInput(ctx, e.root, []byte(forged), "hash-object", "-t", "tag", "-w", "--literally", "--stdin")
	if err != nil {
		t.Fatal(err)
	}
	e.git("update-ref", "refs/tags/nep", strings.TrimSpace(string(hash)))
	if got := e.tagSignatures("nep")["nep"]; got.State != SignatureBad {
		t.Errorf("tag met veranderd bericht = %+v; want %s", got, SignatureBad)
	}
	// De uitslag van v1 zelf blijft goed: de cache hoort bij het tag-object, niet bij de naam.
	if got := e.tagSignatures("v1", "nep"); got["v1"].State != SignatureVerified || got["nep"].State != SignatureBad {
		t.Errorf("v1 en nep samen = %+v", got)
	}
}

func TestCreateTagRefusals(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	head, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}

	for name, req := range map[string]TagRequest{
		"ondertekend zonder bericht": {Name: "v1", Hash: head, Sign: true},
		"alleen witruimte":           {Name: "v1", Hash: head, Message: " \n ", Sign: true},
		"te lang":                    {Name: "v1", Hash: head, Message: strings.Repeat("x", maxTagMessage+1)},
		"NUL in het bericht":         {Name: "v1", Hash: head, Message: "a\x00b"},
	} {
		if err := e.branches.CreateTag(ctx, e.root, req); errorCode(err) != CodeInvalidArgument {
			t.Errorf("%s: %v; want %s", name, err, CodeInvalidArgument)
		}
	}
	if got := e.rev("refs/tags/v1"); got != "" {
		t.Errorf("een geweigerde tag bestaat toch: %s", got)
	}

	// Ondertekenen zonder sleutel in de config: dezelfde foutcode als bij een commit, en er komt
	// geen tag.
	e.git("config", "gpg.format", "ssh")
	e.git("config", "user.signingkey", filepath.Join(e.sshDir, "bestaat-niet.pub"))
	if err := e.branches.CreateTag(ctx, e.root, TagRequest{Name: "v2", Hash: head, Message: "twee", Sign: true}); errorCode(err) != CodeSigningKeyMissing {
		t.Errorf("CreateTag met een sleutel die weg is = %v; want %s", err, CodeSigningKeyMissing)
	}
	if got := e.rev("refs/tags/v2"); got != "" {
		t.Errorf("een mislukte ondertekening liet toch een tag achter: %s", got)
	}

	// Zonder ondertekenen werkt dezelfde tag wel, ook met die kapotte sleutel in de config.
	if err := e.branches.CreateTag(ctx, e.root, TagRequest{Name: "v2", Hash: head, Message: "twee"}); err != nil {
		t.Errorf("geannoteerde tag zonder ondertekenen: %v", err)
	}
}

func TestSignTagAfterwards(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	head, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	e.git("config", "gpg.format", "ssh")
	e.git("config", "user.signingkey", filepath.Join(e.sshDir, "id_test.pub"))

	for _, req := range []TagRequest{{Name: "licht", Hash: head}, {Name: "v0", Hash: head, Message: "zonder handtekening"}} {
		if err := e.branches.CreateTag(ctx, e.root, req); err != nil {
			t.Fatal(err)
		}
	}
	lightObject, annotatedObject := e.rev("refs/tags/licht"), e.rev("refs/tags/v0")

	// Een lichte tag en een geannoteerde zonder handtekening: na SignTag staan ze er ondertekend,
	// nog steeds op dezelfde commit en onder dezelfde naam.
	for name, message := range map[string]string{"licht": "release licht", "v0": "  release 0  "} {
		if err := e.branches.SignTag(ctx, e.root, name, message); err != nil {
			t.Fatalf("SignTag(%s): %v", name, err)
		}
		if got := e.tagInfo(name); !got.Annotated || got.Signed != "ssh" || got.Commit != head || got.Subject != strings.TrimSpace(message) {
			t.Errorf("%s na ondertekenen = %+v", name, got)
		}
	}
	if left := e.temporaryTags(); left != "" {
		t.Errorf("een tijdelijke tag bleef staan: %q", left)
	}

	// Een tag die al ondertekend is, hoeft niet nog eens.
	if err := e.branches.SignTag(ctx, e.root, "v0", "nogmaals"); errorCode(err) != CodeInvalidArgument {
		t.Errorf("SignTag van een ondertekende tag = %v; want %s", err, CodeInvalidArgument)
	}
	if err := e.branches.SignTag(ctx, e.root, "bestaat-niet", "bericht"); errorCode(err) != CodeNotFound {
		t.Errorf("SignTag van een tag die er niet is = %v; want %s", err, CodeNotFound)
	}
	if err := e.branches.SignTag(ctx, e.root, "v0", " "); errorCode(err) != CodeInvalidArgument {
		t.Errorf("SignTag zonder bericht = %v; want %s", err, CodeInvalidArgument)
	}

	// Ongedaan maken zet de naam terug op het oude object: de lichte tag is weer licht.
	items, err := e.undo.List(ctx, e.root)
	if err != nil || len(items) == 0 || items[0].Kind != UndoSignTag {
		t.Fatalf("undo-lijst = %+v, %v", items, err)
	}
	var lightID string
	for _, item := range items {
		if item.Title == `Signed tag "licht"` {
			lightID = item.ID
		}
	}
	if err := e.undo.Undo(ctx, e.root, lightID); err != nil {
		t.Fatal(err)
	}
	if got := e.rev("refs/tags/licht"); got != lightObject {
		t.Errorf("licht na ongedaan maken = %s; want %s", got, lightObject)
	}
	if got := e.tagInfo("licht"); got.Annotated || got.Signed != "" {
		t.Errorf("licht na ongedaan maken = %+v", got)
	}
	// De andere blijft ondertekend, en kan nog terug.
	if got := e.tagInfo("v0"); got.Signed != "ssh" || e.rev("refs/tags/v0") == annotatedObject {
		t.Errorf("v0 = %+v", got)
	}
}

func TestSignTagThatFailsLeavesTheTagAlone(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	head, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.branches.CreateTag(ctx, e.root, TagRequest{Name: "v1", Hash: head, Message: "eerste"}); err != nil {
		t.Fatal(err)
	}
	before := e.rev("refs/tags/v1")

	// Een sleutel die er niet is: git 2.43 maakt dan toch een tag zonder handtekening.
	e.git("config", "gpg.format", "ssh")
	e.git("config", "user.signingkey", filepath.Join(e.sshDir, "bestaat-niet.pub"))
	if err := e.branches.SignTag(ctx, e.root, "v1", "tweede"); errorCode(err) != CodeSigningKeyMissing {
		t.Errorf("SignTag met een sleutel die weg is = %v; want %s", err, CodeSigningKeyMissing)
	}
	if got := e.rev("refs/tags/v1"); got != before {
		t.Errorf("een mislukte ondertekening veranderde de tag: %s; want %s", got, before)
	}
	if left := e.temporaryTags(); left != "" {
		t.Errorf("een tijdelijke tag bleef staan: %q", left)
	}
	if items, _ := e.undo.List(ctx, e.root); len(items) > 0 && items[0].Kind == UndoSignTag {
		t.Errorf("een mislukte ondertekening hoort niet in de undo-lijst: %+v", items[0])
	}
}

// temporaryTags zijn de tijdelijke tags van SignTag die in de repository staan; leeg als er geen zijn.
func (e *signingEnv) temporaryTags() string {
	e.t.Helper()

	out, err := e.workspace.git.Read(context.Background(), e.root, "tag", "--list", "git-client-mx-signing-*")
	if err != nil {
		e.t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestTagDetails(t *testing.T) {
	t.Parallel()

	e := newSigningEnv(t)
	ctx := context.Background()
	head, err := e.commitFile("a.txt")
	if err != nil {
		t.Fatal(err)
	}
	e.git("config", "gpg.format", "ssh")
	e.git("config", "user.signingkey", filepath.Join(e.sshDir, "id_test.pub"))

	for _, req := range []TagRequest{
		{Name: "licht", Hash: head},
		{Name: "v0", Hash: head, Message: "onderwerp\n\nvolledig bericht\nmet twee regels"},
		{Name: "v1", Hash: head, Message: "release 1", Sign: true},
	} {
		if err := e.branches.CreateTag(ctx, e.root, req); err != nil {
			t.Fatalf("CreateTag(%+v): %v", req, err)
		}
	}

	// Een lichte tag: de commit, geen bericht en geen tagger.
	light, err := e.branches.TagDetails(ctx, e.root, "licht")
	if err != nil {
		t.Fatal(err)
	}
	if light.Commit != head || light.Annotated || light.Message != "" || light.TaggerName != "" || !light.TaggerTime.IsZero() || light.Subject == "" {
		t.Errorf("lichte tag = %+v", light)
	}

	// Geannoteerd: het volledige bericht (ook de body) en de tagger, niet ondertekend.
	annotated, err := e.branches.TagDetails(ctx, e.root, "v0")
	if err != nil {
		t.Fatal(err)
	}
	if !annotated.Annotated || annotated.Signed != "" || annotated.Commit != head ||
		annotated.Message != "onderwerp\n\nvolledig bericht\nmet twee regels" || annotated.TaggerName == "" || annotated.TaggerTime.IsZero() {
		t.Errorf("geannoteerde tag = %+v", annotated)
	}

	// Ondertekend: het bericht bevat de handtekening niet, het formaat staat erbij.
	signed, err := e.branches.TagDetails(ctx, e.root, "v1")
	if err != nil {
		t.Fatal(err)
	}
	if signed.Signed != "ssh" || signed.Message != "release 1" || strings.Contains(signed.Message, "BEGIN") {
		t.Errorf("ondertekende tag = %+v", signed)
	}

	if _, err := e.branches.TagDetails(ctx, e.root, "bestaat-niet"); errorCode(err) != CodeNotFound {
		t.Errorf("onbekende tag = %v; want %s", err, CodeNotFound)
	}
	// Een prefix van een andere tag is geen tag.
	if _, err := e.branches.TagDetails(ctx, e.root, "v"); errorCode(err) != CodeNotFound {
		t.Errorf("prefix van een tag = %v; want %s", err, CodeNotFound)
	}
}
