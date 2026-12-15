package services

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"git-client-mx/internal/git"
)

// ConflictVersion is één kant van een conflict.
type ConflictVersion struct {
	// Exists is false als die kant het bestand verwijderd heeft (of, voor de basis, als het aan
	// beide kanten nieuw is).
	Exists bool `json:"exists"`
	// Text is de inhoud met "\n" als regeleinde; leeg als het bestand niet als tekst te bewerken is.
	Text string `json:"text"`
}

// ConflictFile is alles wat de merge-editor nodig heeft voor één bestand met een conflict.
type ConflictFile struct {
	Path   string          `json:"path"`
	Kind   ConflictKind    `json:"kind"`
	Base   ConflictVersion `json:"base"`
	Ours   ConflictVersion `json:"ours"`
	Theirs ConflictVersion `json:"theirs"`
	// OursLabel en TheirsLabel zijn de namen van de kanten, zoals "main" en "feature".
	OursLabel   string `json:"oursLabel"`
	TheirsLabel string `json:"theirsLabel"`
	Binary      bool   `json:"binary"`
	TooLarge    bool   `json:"tooLarge"`
	// Editable zegt of het resultaat als tekst te maken is: beide kanten bestaan, het is tekst in
	// UTF-8, niet te groot en geen symbolische link. Anders kan alleen een hele kant gekozen worden.
	Editable bool `json:"editable"`
	// Merged is de samenvoeging van git, met conflictmarkeringen (ook voor de basis). Leeg als
	// Editable false is.
	Merged string `json:"merged"`
	// Conflicts is het aantal conflicten in Merged.
	Conflicts int `json:"conflicts"`
	// CRLF zegt of de versies CRLF gebruiken; bij opslaan krijgt het resultaat dat ook weer.
	CRLF bool `json:"crlf"`
	// Remembered betekent dat git (rerere) dit conflict eerder zag en de oplossing van toen in de werkmap zette;
	// RememberedText is die oplossing, met "\n" als regeleinde. Het bestand is nog een conflict in de index: de
	// gebruiker kiest of de oplossing van toen blijft (Save) of dat hij hem vergeet (Forget).
	Remembered     bool   `json:"remembered"`
	RememberedText string `json:"rememberedText"`
}

// ConflictResolution is een oplossing voor een heel bestand.
type ConflictResolution string

// De oplossingen voor een heel bestand.
const (
	// ResolveOurs neemt de versie van "ons"; bestaat die niet, dan verdwijnt het bestand.
	ResolveOurs ConflictResolution = "ours"
	// ResolveTheirs neemt de versie van "hun"; bestaat die niet, dan verdwijnt het bestand.
	ResolveTheirs ConflictResolution = "theirs"
	// ResolveDelete verwijdert het bestand.
	ResolveDelete ConflictResolution = "delete"
)

// ConflictService toont en lost conflicten op. Wat er in de werkmap stond, gaat eerst als kopie
// naar de prullenbak.
type ConflictService struct {
	workspace *Workspace
	trash     func(paths []string) error
	// groups zijn de agent-groepen voor de opdracht boven een conflict (zie KeepConflictGroupsIn); nil zonder.
	groups AgentGroups
	// prompts is de promptbibliotheek voor de opdracht van een losse agent (zie KeepConflictPromptsIn); nil zonder.
	prompts PromptRecordLookup
}

// NewConflictService maakt een ConflictService.
func NewConflictService(workspace *Workspace, trash func(paths []string) error) *ConflictService {
	return &ConflictService{workspace: workspace, trash: trash}
}

// File geeft de versies van path en de samenvoeging van git, voor de merge-editor.
func (s *ConflictService) File(ctx context.Context, root, path string) (ConflictFile, error) {
	stages, err := s.stages(ctx, root, path)
	if err != nil {
		return ConflictFile{}, err
	}

	runner := s.workspace.git
	file := ConflictFile{Path: path, Kind: conflictKindOf(stages)}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return ConflictFile{}, toError(err)
	}
	state, err := s.workspace.operationState(ctx, root, head)
	if err != nil {
		return ConflictFile{}, toError(err)
	}
	file.OursLabel, file.TheirsLabel = state.Ours, state.Theirs
	if state.Kind == OperationNone {
		// Bijvoorbeeld na `git stash pop`: geen bewerking om de namen uit te halen.
		file.OursLabel, file.TheirsLabel = headLabel(head), "incoming"
	}

	contents := make([][]byte, 3)
	text := true
	for i, entry := range []git.IndexEntry{stages.Base, stages.Ours, stages.Theirs} {
		if !entry.Exists() {
			continue
		}
		if contents[i], err = runner.Blob(ctx, root, entry.Object); err != nil {
			return ConflictFile{}, toError(err)
		}
		switch {
		case len(contents[i]) > git.MaxDiffBytes:
			file.TooLarge = true
		case isBinary(contents[i]):
			file.Binary = true
		case !utf8.Valid(contents[i]) || entry.Mode == "120000":
			text = false
		}
	}

	file.Base.Exists, file.Ours.Exists, file.Theirs.Exists = stages.Base.Exists(), stages.Ours.Exists(), stages.Theirs.Exists()
	file.Editable = text && !file.Binary && !file.TooLarge && file.Ours.Exists && file.Theirs.Exists
	if !file.Editable {
		return file, nil
	}

	file.CRLF = usesCRLF(contents[1], contents[2])
	file.Base.Text, file.Ours.Text, file.Theirs.Text = toLF(contents[0]), toLF(contents[1]), toLF(contents[2])

	merged, conflicts, err := runner.MergeFile(ctx, root, contents[1], contents[0], contents[2],
		git.MergeLabels{Ours: file.OursLabel, Base: "base", Theirs: file.TheirsLabel})
	if err != nil {
		return ConflictFile{}, toError(err)
	}
	file.Merged, file.Conflicts = toLF(merged), conflicts
	s.addRemembered(ctx, root, &file)

	return file, nil
}

// addRemembered zegt of rerere een eerdere oplossing in de werkmap zette, en zo ja welke: rerere aan, het conflict
// niet in `git rerere remaining`, en in het bestand staan geen conflictmarkeringen meer. Lukt het opvragen niet,
// dan is er niets onthouden: de editor werkt dan zoals zonder rerere.
func (s *ConflictService) addRemembered(ctx context.Context, root string, file *ConflictFile) {
	runner := s.workspace.git

	if on, err := runner.RerereEnabled(ctx, root); err != nil || !on {
		return
	}
	remaining, err := runner.RerereRemaining(ctx, root)
	if err != nil || slices.Contains(remaining, file.Path) {
		return
	}
	full, err := joinReadable(root, file.Path)
	if err != nil {
		return
	}
	content, err := os.ReadFile(full)
	if err != nil || git.HasConflictMarkers(content) || !utf8.Valid(content) {
		return
	}

	file.Remembered, file.RememberedText = true, toLF(content)
}

// RememberResolutions zegt of git onthoudt hoe je conflicten oplost (rerere.enabled).
func (s *ConflictService) RememberResolutions(ctx context.Context, root string) (bool, error) {
	if err := s.workspace.require(root); err != nil {
		return false, err
	}

	on, err := s.workspace.git.RerereEnabled(ctx, root)

	return on, toError(err)
}

// SetRememberResolutions zet rerere.enabled in de config van deze repository aan of uit. Het geldt voor wat daarna
// een conflict geeft; een conflict dat al loopt, is niet met terugwerkende kracht gevolgd.
func (s *ConflictService) SetRememberResolutions(ctx context.Context, root string, enabled bool) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	return toError(s.workspace.git.SetRerere(ctx, root, enabled))
}

// Forget vergeet de oplossing die git voor het conflict in path onthield, en maakt het conflict weer zoals het was,
// met markeringen. Wat er nu in het bestand staat, gaat eerst als kopie naar de prullenbak.
func (s *ConflictService) Forget(ctx context.Context, root, path string) error {
	if _, err := s.stages(ctx, root, path); err != nil {
		return err
	}
	if err := s.saveWorktreeCopy(root, path); err != nil {
		return err
	}

	runner := s.workspace.git
	if err := runner.RerereForget(ctx, root, path); err != nil {
		return toError(err)
	}

	return toError(runner.CheckoutMerge(ctx, root, path))
}

// Resolve lost het conflict in path op met een hele kant, of door het bestand te verwijderen.
func (s *ConflictService) Resolve(ctx context.Context, root, path string, resolution ConflictResolution) error {
	stages, err := s.stages(ctx, root, path)
	if err != nil {
		return err
	}

	var entry git.IndexEntry
	switch resolution {
	case ResolveOurs:
		entry = stages.Ours
	case ResolveTheirs:
		entry = stages.Theirs
	case ResolveDelete:
	default:
		return invalidArgument("unknown resolution: " + string(resolution))
	}

	if err := s.saveWorktreeCopy(root, path); err != nil {
		return err
	}

	runner := s.workspace.git
	if !entry.Exists() {
		// Die kant heeft het bestand verwijderd: weghalen en de verwijdering stagen.
		full, err := joinInRoot(root, path)
		if err != nil {
			return toError(err)
		}
		if err := os.Remove(full); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return toError(err)
		}

		return toError(runner.Stage(ctx, root, []string{path}))
	}

	return toError(runner.ResolveTo(ctx, root, path, entry.Mode, entry.Object))
}

// Save lost het conflict in path op met text, het resultaat uit de merge-editor (met "\n" als
// regeleinde). Conflictmarkeringen in text worden niet gecontroleerd: daar vraagt de editor zelf
// naar.
func (s *ConflictService) Save(ctx context.Context, root, path, text string) error {
	stages, err := s.stages(ctx, root, path)
	if err != nil {
		return err
	}

	entry := stages.Ours
	if !entry.Exists() {
		entry = stages.Theirs
	}
	if entry.Mode == "120000" || !entry.Exists() {
		return invalidArgument("not a text conflict: " + path)
	}

	// Dezelfde regeleinden als de versies; die kennen we alleen door ze opnieuw te lezen.
	runner := s.workspace.git
	content := []byte(strings.ReplaceAll(text, "\r\n", "\n"))
	if crlf, err := s.stagesUseCRLF(ctx, root, stages); err != nil {
		return err
	} else if crlf {
		content = bytes.ReplaceAll(content, []byte("\n"), []byte("\r\n"))
	}

	object, err := runner.WriteBlob(ctx, root, content)
	if err != nil {
		return toError(err)
	}
	if err := s.saveWorktreeCopy(root, path); err != nil {
		return err
	}

	return toError(runner.ResolveTo(ctx, root, path, entry.Mode, object))
}

// MarkResolved markeert path als opgelost zoals het nu in de werkmap staat (of verwijderd, als het
// er niet meer is). Staan er nog conflictmarkeringen in, dan is de fout markers_remaining, tenzij
// force.
func (s *ConflictService) MarkResolved(ctx context.Context, root, path string, force bool) error {
	if _, err := s.stages(ctx, root, path); err != nil {
		return err
	}

	full, err := joinReadable(root, path)
	if err != nil {
		return toError(err)
	}
	content, err := os.ReadFile(full)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return toError(err)
	}
	if !force && git.HasConflictMarkers(content) {
		return &Error{Code: CodeMarkersRemaining}
	}

	return toError(s.workspace.git.Stage(ctx, root, []string{path}))
}

func (s *ConflictService) stages(ctx context.Context, root, path string) (git.ConflictStages, error) {
	if err := s.workspace.require(root); err != nil {
		return git.ConflictStages{}, err
	}
	if err := validPath(path); err != nil {
		return git.ConflictStages{}, err
	}

	stages, err := s.workspace.git.ConflictStages(ctx, root, path)

	return stages, toError(err)
}

func (s *ConflictService) stagesUseCRLF(ctx context.Context, root string, stages git.ConflictStages) (bool, error) {
	var contents [][]byte
	for _, entry := range []git.IndexEntry{stages.Ours, stages.Theirs} {
		if !entry.Exists() {
			continue
		}
		content, err := s.workspace.git.Blob(ctx, root, entry.Object)
		if err != nil {
			return false, toError(err)
		}
		contents = append(contents, content)
	}

	return usesCRLF(contents...), nil
}

// saveWorktreeCopy legt een kopie van het bestand in de werkmap in de prullenbak, als het er is.
func (s *ConflictService) saveWorktreeCopy(root, path string) error {
	abs, err := joinInRoot(root, path)
	if err != nil {
		return toError(err)
	}
	info, err := os.Lstat(abs)
	if errors.Is(err, fs.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return nil
	}
	if err != nil {
		return toError(err)
	}

	return toError(trashCopy(s.trash, abs))
}

// conflictKindOf leidt het soort conflict af uit welke versies er zijn, zoals git status dat doet.
func conflictKindOf(stages git.ConflictStages) ConflictKind {
	base, ours, theirs := stages.Base.Exists(), stages.Ours.Exists(), stages.Theirs.Exists()

	switch {
	case ours && theirs && base:
		return ConflictBothModified
	case ours && theirs:
		return ConflictBothAdded
	case ours && base:
		return ConflictDeletedByThem
	case theirs && base:
		return ConflictDeletedByUs
	case ours:
		return ConflictAddedByUs
	case theirs:
		return ConflictAddedByThem
	default:
		return ConflictBothDeleted
	}
}

// isBinary doet wat git doet: een NUL-byte in het begin betekent binair.
func isBinary(content []byte) bool {
	const sniff = 8000

	return bytes.IndexByte(content[:min(len(content), sniff)], 0) >= 0
}

// usesCRLF zegt of de meeste regels in contents op CRLF eindigen.
func usesCRLF(contents ...[]byte) bool {
	crlf, lf := 0, 0
	for _, content := range contents {
		crlf += bytes.Count(content, []byte("\r\n"))
		lf += bytes.Count(content, []byte("\n"))
	}

	return crlf > 0 && crlf*2 >= lf
}

func toLF(content []byte) string {
	return strings.ReplaceAll(string(content), "\r\n", "\n")
}
