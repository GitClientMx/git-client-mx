package services

import (
	"context"
	"errors"
	"strings"

	"git-client-mx/internal/git"
)

// CommitService maakt commits.
type CommitService struct {
	workspace *Workspace
}

// NewCommitService maakt een CommitService.
func NewCommitService(workspace *Workspace) *CommitService {
	return &CommitService{workspace: workspace}
}

// Commit maakt een commit van wat gestaged is, of past met amend de laatste commit aan. Het
// resultaat is de nieuwe HEAD.
func (s *CommitService) Commit(ctx context.Context, root, message string, amend bool) (Head, error) {
	return s.commit(ctx, root, message, amend, false, false, nil)
}

// CoAuthor is iemand die mee aan een commit werkte, voor de trailer Co-authored-by.
type CoAuthor struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	// Commits is bij een suggestie het aantal commits van deze persoon in de recente geschiedenis.
	Commits int `json:"commits"`
}

// CommitWithCoAuthors is Commit (met skipHooks: zonder hooks) waarbij elke mede-auteur als trailer
// "Co-authored-by: Naam <e-mail>" onder het bericht komt.
func (s *CommitService) CommitWithCoAuthors(ctx context.Context, root, message string, amend, skipHooks bool, coAuthors []CoAuthor) (Head, error) {
	return s.commit(ctx, root, message, amend, skipHooks, false, gitCoAuthors(coAuthors))
}

// CommitSignedOff is CommitWithCoAuthors met onder het bericht de regel Signed-off-by van de
// gebruiker (git commit --signoff).
func (s *CommitService) CommitSignedOff(ctx context.Context, root, message string, amend, skipHooks bool, coAuthors []CoAuthor) (Head, error) {
	return s.commit(ctx, root, message, amend, skipHooks, true, gitCoAuthors(coAuthors))
}

func gitCoAuthors(coAuthors []CoAuthor) []git.CoAuthor {
	converted := make([]git.CoAuthor, 0, len(coAuthors))

	for _, coAuthor := range coAuthors {
		converted = append(converted, git.CoAuthor{Name: coAuthor.Name, Email: coAuthor.Email})
	}

	return converted
}

// recentCoAuthorHistory is hoeveel commits terug de suggesties voor mede-auteurs kijken.
const recentCoAuthorHistory = 500

// CoAuthorSuggestions geeft de auteurs uit de recente geschiedenis (git shortlog -sne), de meeste
// commits eerst, zonder de gebruiker zelf.
func (s *CommitService) CoAuthorSuggestions(ctx context.Context, root string) ([]CoAuthor, error) {
	if err := s.workspace.require(root); err != nil {
		return nil, err
	}

	found, err := s.workspace.git.CoAuthorSuggestions(ctx, root, recentCoAuthorHistory)
	if err != nil {
		return nil, toError(err)
	}

	self, _ := s.workspace.git.IdentityKey(ctx, root, "user.email")
	result := make([]CoAuthor, 0, len(found))

	for _, author := range found {
		if self.Value != "" && strings.EqualFold(author.Email, self.Value) {
			continue
		}

		result = append(result, CoAuthor{Name: author.Name, Email: author.Email, Commits: author.Commits})
	}

	return result, nil
}

// Template geeft het commitsjabloon (commit.template) om een leeg bericht mee te vullen; leeg als er
// geen is of het bestand niet bruikbaar is (geen gewoon bestand, of groter dan 64 KiB). De regels met
// het commentteken blijven staan: ze gaan er bij het committen af, zoals git dat doet.
func (s *CommitService) Template(ctx context.Context, root string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}

	template, err := s.workspace.git.CommitTemplate(ctx, root)

	return template, toError(err)
}

// CommitSkippingHooks is Commit zonder de hooks pre-commit en commit-msg (git commit --no-verify): voor
// een commit die een hook tegenhield en die de gebruiker toch wil maken, na een bevestiging van de gebruiker.
func (s *CommitService) CommitSkippingHooks(ctx context.Context, root, message string, amend bool) (Head, error) {
	return s.commit(ctx, root, message, amend, true, false, nil)
}

func (s *CommitService) commit(ctx context.Context, root, message string, amend, skipHooks, signoff bool, coAuthors []git.CoAuthor) (Head, error) {
	if err := s.workspace.require(root); err != nil {
		return Head{}, err
	}

	// Regels met het commentteken (core.commentChar) horen niet in een nieuwe commit of merge, zoals bij git
	// zelf (cleanup=strip). Bij een amend niet: dat bericht is al eerder gecommit en staat zo in het veld; een
	// regel die met # begint (een kop, een issuenummer) is daar bedoelde tekst en zou stil verdwijnen.
	if !amend {
		message = git.StripComments(message, s.workspace.git.CommentPrefix(ctx, root))
	}
	if strings.TrimSpace(message) == "" {
		return Head{}, invalidArgument("empty commit message")
	}

	// Om ongedaan te kunnen maken: HEAD ervoor, en of dit een merge afrondt.
	before, _ := s.workspace.git.Head(ctx, root)
	op, _ := s.workspace.operation(ctx, root)

	create := s.workspace.git.CommitWithCoAuthors
	if signoff {
		create = s.workspace.git.CommitSignedOff
	}
	if err := create(ctx, root, message, amend, skipHooks, coAuthors); err != nil {
		return Head{}, s.hookFailure(ctx, root, toError(err))
	}

	head, err := s.workspace.git.Head(ctx, root)
	if err != nil {
		return Head{}, toError(err)
	}

	switch {
	case op.Kind != git.OperationNone:
		// Deze commit rondt een merge (of een stap van een rebase) af: die komt als geheel in de lijst.
		s.workspace.finishPending(ctx, root)
	case amend:
		s.workspace.recordHeadChange(ctx, root, UndoAmend, "Amended last commit: \""+subject(message)+"\"", before)
	default:
		s.workspace.recordHeadChange(ctx, root, UndoCommit, "Commit \""+subject(message)+"\"", before)
	}

	return toHead(head), nil
}

// hookFailure maakt van een mislukte commit een CodeCommitHookFailed als een hook de oorzaak kan zijn: de
// fout is dan een gewone mislukking van git (geen identiteit, handtekening of lege commit) en er is een
// hook die een commit kan tegenhouden. Detail blijft wat de hook schreef.
func (s *CommitService) hookFailure(ctx context.Context, root string, err error) error {
	var serviceErr *Error
	if !errors.As(err, &serviceErr) || serviceErr.Code != CodeGitFailed {
		return err
	}

	hooks, hooksErr := s.workspace.git.ActiveCommitHooks(ctx, root)
	if hooksErr != nil || len(hooks) == 0 {
		return err
	}

	return &Error{Code: CodeCommitHookFailed, Detail: serviceErr.Detail, Remote: strings.Join(hooks, ", ")}
}

// CleanCommitMessage geeft message zoals Commit hem vastlegt: zonder de regels met het commentteken. Een functie en geen methode,
// zodat Wails er geen binding van maakt; wie vooraf toont wat er gecommit wordt (MCP), gebruikt hem.
func CleanCommitMessage(ctx context.Context, s *CommitService, root, message string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}

	return git.StripComments(message, s.workspace.git.CommentPrefix(ctx, root)), nil
}

// LastMessage geeft het bericht van de laatste commit, om bij amend mee te beginnen. Leeg op
// een branch zonder commits.
func (s *CommitService) LastMessage(ctx context.Context, root string) (string, error) {
	if err := s.workspace.require(root); err != nil {
		return "", err
	}

	message, err := s.workspace.git.LastCommitMessage(ctx, root)

	return message, toError(err)
}
