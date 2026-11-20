package services

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"git-client-mx/internal/git"
)

// Patches uitwisselen (roadmap 49): een wijziging als bestand of tekst delen, zonder remote. Een commit geeft een
// patch zoals `git format-patch` (met auteur en bericht, voor `git am`), een bereik of de gestagede wijzigingen een
// gewone diff (voor `git apply`). Opslaan schrijft de bytes zoals git ze gaf: een patch van een bestand dat geen UTF-8
// is, blijft zo toepasbaar.

// CodePatchTooLarge betekent dat de patch groter is dan MaxPatchBytes.
const CodePatchTooLarge = "patch_too_large"

// MaxPatchBytes is de grootste patch die de app geeft of opslaat.
const MaxPatchBytes = 32 << 20

// PatchKind zegt waar een patch van is.
type PatchKind string

// De bronnen van een patch.
const (
	// PatchCommit is één commit (From), met auteur en bericht.
	PatchCommit PatchKind = "commit"
	// PatchDiff zijn de verschillen tussen From en To (twee commits, branches of tags), als één diff.
	PatchDiff PatchKind = "diff"
	// PatchStaged zijn de gestagede wijzigingen.
	PatchStaged PatchKind = "staged"
)

// PatchSource zegt waar de patch van gemaakt wordt.
type PatchSource struct {
	Kind PatchKind `json:"kind"`
	// From is de commit (PatchCommit) of het begin van het bereik (PatchDiff); To het eind. Een branchnaam of tag mag.
	From string `json:"from"`
	To   string `json:"to"`
}

// Patch is een patch als tekst.
type Patch struct {
	// Text is de patch. Staat er een byte in die geen UTF-8 is (een bestand in een andere codering), dan is die hier
	// vervangen en is Lossy waar: kopieer hem dan niet, maar sla hem op.
	Text  string `json:"text"`
	Lossy bool   `json:"lossy"`
	// Name is een voorstel voor de bestandsnaam, op .patch na zonder vreemde tekens.
	Name string `json:"name"`
	// Empty betekent dat er niets in staat: geen gestagede wijzigingen, of twee gelijke kanten.
	Empty bool `json:"empty"`
}

// PatchService maakt patches van commits, bereiken en gestagede wijzigingen.
type PatchService struct {
	workspace *Workspace
}

// NewPatchService maakt een PatchService.
func NewPatchService(workspace *Workspace) *PatchService {
	return &PatchService{workspace: workspace}
}

// Get geeft de patch van source als tekst, om te kopiëren.
func (s *PatchService) Get(ctx context.Context, root string, source PatchSource) (Patch, error) {
	raw, name, err := s.build(ctx, root, source)
	if err != nil {
		return Patch{}, err
	}

	return Patch{Text: strings.ToValidUTF8(string(raw), "�"), Lossy: !utf8.Valid(raw), Name: name, Empty: len(raw) == 0}, nil
}

// Save schrijft de patch van source naar file, byte voor byte. file komt uit de opslaan-dialoog van het systeem:
// het moet een absoluut pad zijn met de extensie .patch, .diff of .mbox, en niet in een .git-map. Een bestaand
// bestand wordt overschreven (de dialoog vroeg daar al om).
func (s *PatchService) Save(ctx context.Context, root string, source PatchSource, file string) error {
	if err := validPatchFile(file); err != nil {
		return err
	}

	raw, _, err := s.build(ctx, root, source)
	if err != nil {
		return err
	}
	if len(raw) == 0 {
		return invalidArgument("there is nothing to save: the patch is empty")
	}

	return toError(os.WriteFile(file, raw, 0o644)) //nolint:gosec // Een patch is bedoeld om te delen.
}

// validPatchFile controleert het doelbestand van Save.
func validPatchFile(file string) error {
	switch {
	case file == "" || strings.ContainsRune(file, 0) || !filepath.IsAbs(file):
		return invalidArgument("choose an absolute file path")
	case !slicesContainsFold([]string{".patch", ".diff", ".mbox"}, filepath.Ext(file)):
		return invalidArgument("a patch file ends in .patch, .diff or .mbox")
	}

	for _, part := range strings.Split(filepath.ToSlash(filepath.Dir(file)), "/") {
		if strings.EqualFold(part, ".git") {
			return invalidArgument("do not save a patch inside a .git folder")
		}
	}

	return nil
}

func slicesContainsFold(list []string, value string) bool {
	for _, item := range list {
		if strings.EqualFold(item, value) {
			return true
		}
	}

	return false
}

// build maakt de patch en een voorstel voor de naam.
func (s *PatchService) build(ctx context.Context, root string, source PatchSource) ([]byte, string, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, "", err
	}

	runner := s.workspace.git

	switch source.Kind {
	case PatchStaged:
		raw, err := runner.StagedPatch(ctx, root, MaxPatchBytes)

		return raw, "staged-changes.patch", patchError(err)
	case PatchCommit:
		hash, err := runner.ResolveCommit(ctx, root, source.From)
		if err != nil {
			return nil, "", toError(err)
		}
		raw, err := runner.CommitPatch(ctx, root, hash, MaxPatchBytes)
		if err != nil {
			return nil, "", patchError(err)
		}

		return raw, patchName(hash[:7], s.subjectOf(ctx, root, hash)), nil
	case PatchDiff:
		from, err := runner.ResolveCommit(ctx, root, source.From)
		if err != nil {
			return nil, "", toError(err)
		}
		to, err := runner.ResolveCommit(ctx, root, source.To)
		if err != nil {
			return nil, "", toError(err)
		}
		raw, err := runner.DiffPatch(ctx, root, from, to, MaxPatchBytes)
		if err != nil {
			return nil, "", patchError(err)
		}

		return raw, "diff-" + from[:7] + "-" + to[:7] + ".patch", nil
	default:
		return nil, "", invalidArgument("unknown patch kind: " + string(source.Kind))
	}
}

// patchError zet ErrPatchTooLarge om; andere fouten gaan zoals altijd door toError.
func patchError(err error) error {
	if errors.Is(err, git.ErrPatchTooLarge) {
		return &Error{Code: CodePatchTooLarge}
	}

	return toError(err)
}

// subjectOf geeft het onderwerp van commit hash, of leeg als dat niet lukt.
func (s *PatchService) subjectOf(ctx context.Context, root, hash string) string {
	out, err := s.workspace.git.Read(ctx, root, "log", "-1", "--format=%s", hash)
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(out))
}

var nameRuns2 = regexp.MustCompile(`[^A-Za-z0-9]+`)

// patchName maakt een bestandsnaam van een korte hash en het onderwerp: "a1b2c3d-fix-the-login.patch".
func patchName(short, subject string) string {
	slug := strings.Trim(nameRuns2.ReplaceAllString(strings.ToLower(subject), "-"), "-")
	if len(slug) > 50 {
		slug = strings.Trim(slug[:50], "-")
	}
	if slug == "" {
		return short + ".patch"
	}

	return short + "-" + slug + ".patch"
}
