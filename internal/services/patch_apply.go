package services

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"git-client-mx/internal/git"
)

// Een patch toepassen (Apply patch…): het spiegelbeeld van Get en Save. De patch komt uit een bestand of uit tekst die de
// gebruiker plakte. Eerst een voorbeeld (git apply --check, met de bestanden en regels die veranderen), pas daarna de
// echte toepassing. Git zelf weigert een pad buiten de repository en een pad in .git; dat vertrouwen we, en de tests
// leggen het vast. Een patch van een ander start geen programma: git am draait zonder hooks.

// CodePatchDoesNotApply betekent dat git de patch niet kan toepassen; Detail is wat git zei.
const CodePatchDoesNotApply = "patch_does_not_apply"

// PatchInput is waar de patch vandaan komt: tekst die de gebruiker plakte, of een bestand dat hij koos. Precies één van de twee.
type PatchInput struct {
	Text string `json:"text"`
	// File is een absoluut pad uit de open-dialoog van het systeem.
	File string `json:"file"`
}

// PatchFile is een bestand dat de patch aanraakt.
type PatchFile struct {
	Path string `json:"path"`
	// OldPath is gevuld als de patch het bestand hernoemt.
	OldPath string `json:"oldPath"`
	Added   int    `json:"added"`
	Deleted int    `json:"deleted"`
	Binary  bool   `json:"binary"`
}

// ApplyPreview is wat er zou gebeuren, zonder dat er iets verandert.
type ApplyPreview struct {
	Files   []PatchFile `json:"files"`
	Added   int         `json:"added"`
	Deleted int         `json:"deleted"`
	// Mailbox: de patch heeft een mailkop (`git format-patch`), dus hij kan als commit met auteur en bericht (git am).
	Mailbox bool   `json:"mailbox"`
	Subject string `json:"subject"`
	Author  string `json:"author"`
	// Applies: de patch past schoon (met de gekozen instelling voor ThreeWay).
	Applies bool `json:"applies"`
	// CanThreeWay: de patch past niet schoon, maar met een driewegsamenvoeging wel (of met conflicten die je kunt oplossen).
	CanThreeWay bool `json:"canThreeWay"`
	// Problem is wat git zei als de patch niet past; leeg als hij past.
	Problem string `json:"problem"`
}

// ApplyOptions kiest hoe de patch wordt toegepast.
type ApplyOptions struct {
	// ThreeWay laat git bij een botsing een driewegsamenvoeging proberen; wat niet gaat komt als conflict in het bestand.
	// De wijzigingen worden daarbij niet gestaged.
	ThreeWay bool `json:"threeWay"`
	// Commit past een patch met mailkop toe als commit (git am), met auteur en bericht van de patch.
	Commit bool `json:"commit"`
}

// ApplyResult is wat het toepassen deed.
type ApplyResult struct {
	Files []PatchFile `json:"files"`
	// Committed is waar als de patch als commit is toegepast.
	Committed bool `json:"committed"`
	// Conflicts zijn de bestanden met conflicten na een driewegsamenvoeging; los ze op in Changes.
	Conflicts []string `json:"conflicts"`
}

// Preview zegt wat Apply zou doen, zonder iets te veranderen.
func (s *PatchService) Preview(ctx context.Context, root string, input PatchInput, threeWay bool) (ApplyPreview, error) {
	if err := s.workspace.require(root); err != nil {
		return ApplyPreview{}, err
	}

	raw, err := readPatchInput(input)
	if err != nil {
		return ApplyPreview{}, err
	}

	return s.preview(ctx, root, raw, threeWay)
}

func (s *PatchService) preview(ctx context.Context, root string, raw []byte, threeWay bool) (ApplyPreview, error) {
	runner := s.workspace.git
	preview := ApplyPreview{Files: []PatchFile{}}
	preview.Mailbox, preview.Subject, preview.Author = mailboxHeader(raw)

	files, err := runner.ApplyNumstat(ctx, root, raw)
	if err != nil {
		// Geen geldige patch (of een pad dat git weigert): dat is een uitkomst, geen storing.
		preview.Problem = gitMessage(err)

		return preview, nil
	}

	for _, file := range files {
		preview.Files = append(preview.Files, PatchFile{Path: file.Path, OldPath: file.OldPath, Added: file.Added, Deleted: file.Deleted, Binary: file.Binary})
		preview.Added += file.Added
		preview.Deleted += file.Deleted
	}
	if len(files) == 0 {
		preview.Problem = "There is no change in this patch."

		return preview, nil
	}

	checkErr := runner.ApplyCheck(ctx, root, raw, threeWay)
	if checkErr == nil {
		preview.Applies = true

		return preview, nil
	}
	preview.Problem = gitMessage(checkErr)
	if !threeWay {
		preview.CanThreeWay = runner.ApplyCheck(ctx, root, raw, true) == nil
	}

	return preview, nil
}

// Apply past de patch toe. Vooraf komt er een snapshot van de werkmap; bij een patch zonder commit ook een regel in
// Ongedaan maken met de bestanden zoals ze waren, bij een commit een met de oude HEAD.
func (s *PatchService) Apply(ctx context.Context, root string, input PatchInput, options ApplyOptions) (ApplyResult, error) {
	if err := s.workspace.require(root); err != nil {
		return ApplyResult{}, err
	}

	raw, err := readPatchInput(input)
	if err != nil {
		return ApplyResult{}, err
	}

	preview, err := s.preview(ctx, root, raw, options.ThreeWay)
	if err != nil {
		return ApplyResult{}, err
	}
	if len(preview.Files) == 0 || !preview.Applies {
		if preview.Problem == "" {
			preview.Problem = "The patch does not apply."
		}

		return ApplyResult{}, &Error{Code: CodePatchDoesNotApply, Detail: preview.Problem}
	}
	if options.Commit && !preview.Mailbox {
		return ApplyResult{}, invalidArgument("only a patch with a mail header (git format-patch) can be applied as a commit")
	}

	runner := s.workspace.git
	result := ApplyResult{Files: preview.Files, Conflicts: []string{}}

	// Het vangnet: de werkmap staat erin, ook als git halverwege stopt.
	s.workspace.safetySnapshot(ctx, root, SnapshotApply)

	if options.Commit {
		return s.applyCommit(ctx, root, raw, options, preview, result)
	}

	paths := patchPaths(preview.Files)
	files, undoErr := s.workspace.snapshot(ctx, root, paths)

	applyErr := runner.Apply(ctx, root, raw, options.ThreeWay)
	if applyErr != nil {
		result.Conflicts = conflictedPaths(applyErr)
		if len(result.Conflicts) == 0 {
			return ApplyResult{}, &Error{Code: CodePatchDoesNotApply, Detail: gitMessage(applyErr)}
		}
	} else if options.ThreeWay {
		// --3way zet de wijzigingen ook in de index. Een gewone toepassing doet dat niet, en Ongedaan maken zet alleen
		// de bestanden terug: haal ze dus weer uit de index. Lukt dat niet (een branch zonder commits), dan is dat niet erg.
		_, _ = runner.Run(ctx, root, append([]string{"reset", "-q", "--"}, paths...)...)
	}

	if undoErr == nil && len(result.Conflicts) == 0 {
		s.workspace.afterSnapshot(ctx, root, files)
		s.workspace.record(ctx, root, undoRecord{Kind: UndoRestoreSnapshot, Title: patchTitle(preview), Files: files})
	}

	return result, nil
}

// applyCommit past een patch in mailboxvorm toe met git am.
func (s *PatchService) applyCommit(ctx context.Context, root string, raw []byte, options ApplyOptions, preview ApplyPreview, result ApplyResult) (ApplyResult, error) {
	runner := s.workspace.git

	before, err := runner.Head(ctx, root)
	if err != nil {
		return ApplyResult{}, toError(err)
	}

	if err := runner.Am(ctx, root, raw, options.ThreeWay); err != nil {
		// git am laat een halve toepassing staan; zet alles terug zoals het was.
		_ = runner.AmAbort(ctx, root)

		return ApplyResult{}, &Error{Code: CodePatchDoesNotApply, Detail: gitMessage(err)}
	}

	result.Committed = true
	s.workspace.recordHeadChange(ctx, root, UndoCherryPick, patchTitle(preview), before)

	return result, nil
}

// patchTitle is de regel in Ongedaan maken.
func patchTitle(preview ApplyPreview) string {
	if preview.Mailbox && preview.Subject != "" {
		return "Applied patch \"" + preview.Subject + "\""
	}
	if len(preview.Files) == 1 {
		return "Applied a patch to \"" + preview.Files[0].Path + "\""
	}

	return fmt.Sprintf("Applied a patch to %d files", len(preview.Files))
}

// patchPaths zijn de paden die een patch kan veranderen: nieuw en oud (bij een hernoeming), zonder dubbele.
func patchPaths(files []PatchFile) []string {
	seen := map[string]bool{}
	paths := []string{}
	for _, file := range files {
		for _, path := range []string{file.Path, file.OldPath} {
			if path != "" && !seen[path] && validPath(path) == nil {
				seen[path] = true
				paths = append(paths, path)
			}
		}
	}

	return paths
}

var conflictLine = regexp.MustCompile(`Applied patch to '(.+)' with conflicts`)

// conflictedPaths zijn de bestanden waar git na --3way conflicten in liet staan. Git sluit dan af met 1, maar de
// bestanden zijn wel geschreven.
func conflictedPaths(err error) []string {
	var gitErr *git.Error
	if !errors.As(err, &gitErr) {
		return nil
	}

	var paths []string
	for _, match := range conflictLine.FindAllStringSubmatch(gitErr.Stderr, -1) {
		paths = append(paths, match[1])
	}

	return paths
}

// gitMessage is wat git zei, zonder de regel met het commando.
func gitMessage(err error) string {
	var gitErr *git.Error
	if errors.As(err, &gitErr) {
		return strings.TrimSpace(gitErr.Stderr)
	}

	return err.Error()
}

// readPatchInput geeft de bytes van de patch. Een bestand moet absoluut zijn en mag niet groter zijn dan MaxPatchBytes.
func readPatchInput(input PatchInput) ([]byte, error) {
	switch {
	case input.File != "" && input.Text != "":
		return nil, invalidArgument("give a file or text, not both")
	case input.File != "":
		if strings.ContainsRune(input.File, 0) || !filepath.IsAbs(input.File) {
			return nil, invalidArgument("choose an absolute file path")
		}
		file, err := os.Open(input.File)
		if err != nil {
			return nil, toError(err)
		}
		defer file.Close()

		raw, err := io.ReadAll(io.LimitReader(file, MaxPatchBytes+1))
		if err != nil {
			return nil, toError(err)
		}
		if len(raw) > MaxPatchBytes {
			return nil, &Error{Code: CodePatchTooLarge}
		}

		return nonEmptyPatch(raw)
	default:
		if len(input.Text) > MaxPatchBytes {
			return nil, &Error{Code: CodePatchTooLarge}
		}

		return nonEmptyPatch([]byte(input.Text))
	}
}

func nonEmptyPatch(raw []byte) ([]byte, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, invalidArgument("the patch is empty")
	}

	return raw, nil
}

var mailFrom = regexp.MustCompile(`^From [0-9a-f]{7,64} `)

// mailboxHeader zegt of raw een mailkop heeft (git format-patch) en geeft dan het onderwerp en de auteur.
func mailboxHeader(raw []byte) (bool, string, string) {
	first, rest, _ := bytes.Cut(raw, []byte("\n"))
	first = bytes.TrimRight(first, "\r")

	body := raw
	switch {
	case mailFrom.Match(first):
		body = rest
	case bytes.HasPrefix(first, []byte("From: ")):
	default:
		return false, "", ""
	}

	message, err := mail.ReadMessage(bytes.NewReader(body))
	if err != nil {
		return false, "", ""
	}

	decoder := new(mime.WordDecoder)
	decode := func(value string) string {
		if decoded, err := decoder.DecodeHeader(value); err == nil {
			return decoded
		}

		return value
	}
	subject := decode(message.Header.Get("Subject"))
	author := decode(message.Header.Get("From"))
	if subject == "" && author == "" {
		return false, "", ""
	}

	// Het voorvoegsel "[PATCH 1/2]" hoort niet bij het onderwerp.
	if strings.HasPrefix(subject, "[") {
		if end := strings.Index(subject, "]"); end > 0 {
			subject = strings.TrimSpace(subject[end+1:])
		}
	}

	return true, subject, author
}
