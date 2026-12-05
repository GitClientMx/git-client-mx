package services

import (
	"context"
	"errors"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// SubmoduleRequest is wat Add toevoegt.
type SubmoduleRequest struct {
	URL string `json:"url"`
	// Path is de nieuwe map, vanaf de root, met "/".
	Path string `json:"path"`
	// Branch is de branch om uit te checken; leeg is die van de remote.
	Branch string `json:"branch"`
}

// Add voegt een submodule toe en zet .gitmodules en de submodule klaar om te committen. Het adres
// gaat door dezelfde controle als bij Update. Voortgang komt zoals bij Update.
func (s *SubmoduleService) Add(ctx context.Context, root string, req SubmoduleRequest) error {
	url, branch := strings.TrimSpace(req.URL), strings.TrimSpace(req.Branch)
	path := strings.Trim(strings.ReplaceAll(strings.TrimSpace(req.Path), `\`, "/"), "/")
	if err := validCloneURL(url); err != nil {
		return err
	}
	if err := git.CheckSubmoduleURL(url); err != nil {
		return &Error{Code: CodeUnsafeURL, Detail: unsafeReason(err)}
	}
	if !git.ValidSubmodulePath(path) {
		return invalidArgument("the folder must be a relative path inside the repository")
	}

	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	if branch != "" {
		if _, err := s.workspace.git.CheckBranchName(ctx, root, branch); err != nil {
			return toError(err)
		}
	}
	if err := s.requireCleanGitmodules(ctx, root); err != nil {
		return err
	}

	switch err := s.workspace.git.AddSubmodule(ctx, root, url, path, branch, s.progress(root)); {
	case errors.Is(err, git.ErrPathExists):
		return refusedSubmodule("the folder " + path + " already exists")
	case errors.Is(err, git.ErrModuleDirExists):
		return refusedSubmodule("an earlier submodule at " + path + " from another address left its repository in .git/modules/" + path +
			"; choose another folder, or delete that one if you need nothing from it")
	default:
		return toError(err)
	}
}

// Remove haalt de submodule op path weg en zet dat klaar om te committen. Alleen op het eerste
// niveau (een geneste hoort bij de repository erboven), en niet met niet-gecommit werk erin
// (submodule_refused). Zijn repository blijft in .git/modules staan.
func (s *SubmoduleService) Remove(ctx context.Context, root, path string) error {
	if err := validPath(path); err != nil {
		return err
	}
	release, err := s.workspace.acquire(root)
	if err != nil {
		return err
	}
	defer release()

	list, err := s.workspace.git.Submodules(ctx, root)
	if err != nil {
		return toError(err)
	}
	at := slices.IndexFunc(list, func(m git.Submodule) bool { return m.Path == path })
	if at < 0 {
		return &Error{Code: CodeNotFound, Detail: path + " is not a submodule of this repository"}
	}
	switch m := list[at]; {
	case m.State == git.SubmoduleConflict:
		return &Error{Code: CodeConflict}
	case m.State == git.SubmoduleMissing:
		return refusedSubmodule(path + " is only listed in .gitmodules; remove its section there")
	case m.Modified || m.Untracked:
		return refusedSubmodule(path + " has uncommitted work; commit or discard it in the submodule first")
	}
	if err := s.requireCleanGitmodules(ctx, root); err != nil {
		return err
	}

	return toError(s.workspace.git.RemoveSubmodule(ctx, root, path))
}

func refusedSubmodule(why string) error {
	return &Error{Code: CodeSubmoduleRefused, Detail: why}
}

// requireCleanGitmodules weigert met ongestagede wijzigingen in .gitmodules: toevoegen en
// verwijderen stagen het hele bestand.
func (s *SubmoduleService) requireCleanGitmodules(ctx context.Context, root string) error {
	status, err := s.workspace.git.Status(ctx, root)
	if err != nil {
		return toError(err)
	}
	for _, f := range status.Files {
		if f.Path == ".gitmodules" && (f.Conflict != git.ConflictNone || f.Unstaged != git.ChangeNone) {
			return refusedSubmodule(".gitmodules has changes that are not staged; stage or discard them first")
		}
	}

	return nil
}
