package services

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"git-client-mx/internal/desktop"
	"git-client-mx/internal/git"
)

// Een externe diff- en merge-tool (H3). Het programma komt altijd uit de instellingen van de app, nooit uit de config van de
// repository (diff.tool, merge.tool, mergetool.*.cmd): een repository van een ander kan anders een eigen programma laten
// starten. De commandoregel wordt gesplitst (desktop.SplitCommand) en de plaatshouders worden per argument vervangen, zodat een
// bestandsnaam met een spatie of een `&` één argument blijft en nooit een shell te zien krijgt.

// ToolRunner start een tool en wacht tot hij sluit. argv[0] is het programma.
type ToolRunner func(ctx context.Context, argv []string) error

// De plaatshouders in een commandoregel van een tool.
const (
	placeholderBase   = "{base}"
	placeholderLocal  = "{local}"
	placeholderRemote = "{remote}"
	placeholderMerged = "{merged}"
)

// staleToolDirs is hoe lang een map met kopieën voor een diff-tool blijft liggen voordat de volgende aanroep hem opruimt.
const staleToolDirs = 24 * time.Hour

// DiffSide is één kant van een diff: een bestand in een revisie, in de index of in de werkmap.
type DiffSide struct {
	// Rev is de revisie waarin het bestand staat; ":" is de index en leeg is de werkmap.
	Rev string `json:"rev"`
	// Path is het pad in de repository. Leeg is: deze kant heeft het bestand niet (nieuw of verwijderd); de tool krijgt een
	// leeg bestand.
	Path string `json:"path"`
}

// MergeToolResult is wat een merge-tool opleverde. Het bestand in de repository is nog niet veranderd: de gebruiker beslist
// eerst of het resultaat blijft.
type MergeToolResult struct {
	// Changed zegt of de tool het resultaat veranderde ten opzichte van de samenvoeging van git.
	Changed bool `json:"changed"`
	// Text is het resultaat, met "\n" als regeleinde.
	Text string `json:"text"`
	// MarkersLeft zegt dat er nog conflictmarkeringen in Text staan.
	MarkersLeft bool `json:"markersLeft"`
}

// DiffToolService opent bestanden in een externe diff- of merge-tool.
type DiffToolService struct {
	workspace *Workspace
	conflicts *ConflictService
	run       ToolRunner
}

// NewDiffToolService maakt een DiffToolService. run start de tool; nil (de servermodus) laat de functies een
// "unsupported"-fout geven.
func NewDiffToolService(workspace *Workspace, conflicts *ConflictService, run ToolRunner) *DiffToolService {
	return &DiffToolService{workspace: workspace, conflicts: conflicts, run: run}
}

// OpenDiff opent old en new als alleen-lezen kopieën in de diff-tool. tool is de commandoregel uit de instellingen, met de
// plaatshouders {local} (de oude kant) en {remote} (de nieuwe kant). Het wachten op de tool is voor een fout bij het starten;
// een foutcode bij het sluiten telt niet, want veel diff-tools geven daarmee aan dat de bestanden verschillen.
func (s *DiffToolService) OpenDiff(ctx context.Context, root, tool string, old, updated DiffSide) error {
	if err := s.ready(root); err != nil {
		return err
	}
	if !strings.Contains(tool, placeholderLocal) || !strings.Contains(tool, placeholderRemote) {
		return invalidArgument("the diff tool command needs {local} and {remote}")
	}
	parts, err := desktop.SplitCommand(tool)
	if err != nil {
		return invalidArgument("the diff tool command is not valid")
	}

	oldData, err := s.sideData(ctx, root, old)
	if err != nil {
		return err
	}
	newData, err := s.sideData(ctx, root, updated)
	if err != nil {
		return err
	}

	base := filepath.Join(os.TempDir(), "git-client-mx-diff")
	removeStaleDirs(base)
	if err := os.MkdirAll(base, 0o700); err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
	dir, err := os.MkdirTemp(base, "d-")
	if err != nil {
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}

	// De kopieën blijven liggen: sommige tools (een launcher) keren terug voordat ze de bestanden lazen.
	oldFile, err := writeToolFile(dir, "old", sideName(old, updated), oldData, 0o400)
	if err != nil {
		return err
	}
	newFile, err := writeToolFile(dir, "new", sideName(updated, old), newData, 0o400)
	if err != nil {
		return err
	}

	err = s.run(ctx, expandTool(parts, map[string]string{placeholderLocal: oldFile, placeholderRemote: newFile}))
	if exitErr := (*exec.ExitError)(nil); errors.As(err, &exitErr) {
		return nil
	}

	return toolError(err, tool)
}

// OpenMerge lost het conflict in path op met de merge-tool. Eerst een snapshot; dan gaan base, ours en theirs als tijdelijke
// bestanden naar de tool, samen met een bestand voor het resultaat ({merged}, met de samenvoeging van git erin). De functie
// wacht tot de tool sluit en geeft het resultaat terug. Het bestand in de repository verandert hier niet: na een "Use the
// result" van de gebruiker bewaart ConflictService.Save het en stagt het. Eindigt de tool met een foutcode, dan is er niets
// veranderd.
func (s *DiffToolService) OpenMerge(ctx context.Context, root, tool, path string) (MergeToolResult, error) {
	if err := s.ready(root); err != nil {
		return MergeToolResult{}, err
	}
	if !strings.Contains(tool, placeholderMerged) {
		return MergeToolResult{}, invalidArgument("the merge tool command needs {merged}")
	}
	parts, err := desktop.SplitCommand(tool)
	if err != nil {
		return MergeToolResult{}, invalidArgument("the merge tool command is not valid")
	}

	file, err := s.conflicts.File(ctx, root, path)
	if err != nil {
		return MergeToolResult{}, err
	}
	if !file.Editable {
		return MergeToolResult{}, invalidArgument("this conflict cannot be merged as text: " + path)
	}

	s.workspace.safetySnapshot(ctx, root, SnapshotMergeTool)

	dir, err := os.MkdirTemp("", "git-client-mx-merge-")
	if err != nil {
		return MergeToolResult{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}
	defer func() { _ = os.RemoveAll(dir) }()

	name := filepath.Base(filepath.FromSlash(path))
	files := map[string]string{}
	for _, item := range []struct{ placeholder, dir, text string }{
		{placeholderBase, "base", file.Base.Text},
		{placeholderLocal, "local", file.Ours.Text},
		{placeholderRemote, "remote", file.Theirs.Text},
	} {
		if files[item.placeholder], err = writeToolFile(dir, item.dir, name, []byte(item.text), 0o400); err != nil {
			return MergeToolResult{}, err
		}
	}
	if files[placeholderMerged], err = writeToolFile(dir, "merged", name, []byte(file.Merged), 0o600); err != nil {
		return MergeToolResult{}, err
	}

	if err := s.run(ctx, expandTool(parts, files)); err != nil {
		return MergeToolResult{}, toolError(err, tool)
	}

	data, err := os.ReadFile(files[placeholderMerged])
	if err != nil {
		return MergeToolResult{}, &Error{Code: CodeInternal, Detail: err.Error()}
	}

	text := toLF(data)

	return MergeToolResult{Changed: text != file.Merged, Text: text, MarkersLeft: git.HasConflictMarkers(data)}, nil
}

func (s *DiffToolService) ready(root string) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}
	if s.run == nil {
		return &Error{Code: CodeUnsupported, Detail: "an external diff or merge tool is only possible in the desktop app"}
	}

	return nil
}

// sideData is de inhoud van een kant. Een kant zonder pad is leeg.
func (s *DiffToolService) sideData(ctx context.Context, root string, side DiffSide) ([]byte, error) {
	if side.Path == "" {
		return nil, nil
	}
	if err := validPath(side.Path); err != nil {
		return nil, err
	}

	if side.Rev == "" {
		file, err := joinInRoot(root, side.Path)
		if err != nil {
			return nil, err
		}
		info, err := os.Lstat(file)
		switch {
		case errors.Is(err, os.ErrNotExist):
			return nil, nil
		case err != nil:
			return nil, &Error{Code: CodeInternal, Detail: err.Error()}
		case !info.Mode().IsRegular():
			return nil, invalidArgument("not a regular file: " + side.Path)
		case info.Size() > MaxBrowseFileBytes:
			return nil, invalidArgument("the file is too large to open")
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, &Error{Code: CodeInternal, Detail: err.Error()}
		}

		return data, nil
	}

	if strings.HasPrefix(side.Rev, "-") || strings.ContainsAny(side.Rev, "\x00\r\n") {
		return nil, invalidArgument("invalid revision")
	}
	spec := side.Rev + ":" + side.Path
	if side.Rev == ":" {
		spec = ":" + side.Path
	}

	data, err := s.workspace.git.BlobAt(ctx, root, spec, MaxBrowseFileBytes)
	switch {
	case errors.Is(err, git.ErrBlobTooLarge):
		return nil, invalidArgument("the file is too large to open")
	case err != nil:
		return nil, toError(err)
	case data == nil:
		// Het bestand bestaat niet in die revisie (een nieuw of verwijderd bestand): een lege kant.
		return nil, nil
	}

	return data, nil
}

// sideName is de bestandsnaam van een kant: de eigen, of anders die van de andere kant.
func sideName(side, other DiffSide) string {
	path := side.Path
	if path == "" {
		path = other.Path
	}

	return filepath.Base(filepath.FromSlash(path))
}

// writeToolFile schrijft data als dir/sub/name en geeft het pad.
func writeToolFile(dir, sub, name string, data []byte, mode os.FileMode) (string, error) {
	folder := filepath.Join(dir, sub)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return "", &Error{Code: CodeInternal, Detail: err.Error()}
	}

	file := filepath.Join(folder, name)
	if err := os.WriteFile(file, data, mode); err != nil {
		return "", &Error{Code: CodeInternal, Detail: err.Error()}
	}

	return file, nil
}

// expandTool vervangt de plaatshouders in de argumenten (niet in het programma zelf).
func expandTool(parts []string, values map[string]string) []string {
	argv := make([]string, len(parts))
	argv[0] = parts[0]

	for i, part := range parts[1:] {
		for placeholder, value := range values {
			part = strings.ReplaceAll(part, placeholder, value)
		}
		argv[i+1] = part
	}

	return argv
}

// removeStaleDirs ruimt de mappen met kopieën voor een diff-tool op die ouder zijn dan een dag.
func removeStaleDirs(base string) {
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}

	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > staleToolDirs {
			_ = os.RemoveAll(filepath.Join(base, entry.Name()))
		}
	}
}

// toolError vertaalt wat misgaat bij het starten of sluiten van de tool naar een fout voor de frontend.
func toolError(err error, tool string) error {
	if err == nil {
		return nil
	}

	var exitErr *exec.ExitError

	switch {
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, os.ErrNotExist):
		return &Error{Code: CodeToolNotFound, Detail: tool}
	case errors.Is(err, desktop.ErrEditorCommand):
		return invalidArgument("the tool command is not valid")
	case errors.As(err, &exitErr):
		return &Error{Code: CodeToolFailed, Detail: "exit status " + strconv.Itoa(exitErr.ExitCode())}
	case errors.Is(err, errors.ErrUnsupported):
		return &Error{Code: CodeUnsupported, Detail: err.Error()}
	default:
		return &Error{Code: CodeInternal, Detail: err.Error()}
	}
}
