package services

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"git-client-mx/internal/git"
	"git-client-mx/internal/releasenotes"
)

// Release… (roadmap 26, fase 3): de volgende versie kiezen, de release-notes vooraf zien, merken of
// CI op die commit groen is, en dan de geannoteerde (of ondertekende) tag maken en pushen. Wat een
// tag op de forge doet (een workflow die de release bouwt) is aan de repository; de app volgt
// alleen de CI-status van de commit, zoals Historie dat doet.

// ReleaseBump is hoe de versie omhoog gaat.
type ReleaseBump string

// De opties van Plan.
const (
	BumpPatch ReleaseBump = "patch"
	BumpMinor ReleaseBump = "minor"
	BumpMajor ReleaseBump = "major"
)

// releaseTimeout is hoe lang een tag maken, pushen en de notes samen mogen duren.
const releaseTimeout = 5 * time.Minute

var releaseTag = regexp.MustCompile(`^(v?)(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// ReleaseOption is een volgende versie die de gebruiker kan kiezen.
type ReleaseOption struct {
	Bump ReleaseBump `json:"bump"`
	// Tag is de naam van de tag, met dezelfde "v" (of niet) als de vorige.
	Tag string `json:"tag"`
}

// ReleasePlan is wat Release… toont.
type ReleasePlan struct {
	// Branch is de branch van de tab, Commit de commit waar de tag op komt (HEAD).
	Branch string `json:"branch"`
	Commit string `json:"commit"`
	// Previous is de hoogste versietag (vX.Y.Z of X.Y.Z) die vanaf HEAD te bereiken is; leeg bij de
	// eerste release. Since telt de commits sindsdien.
	Previous string `json:"previous"`
	Since    int    `json:"since"`
	// Options zijn de volgende versies: patch, minor en major.
	Options []ReleaseOption `json:"options"`
	// Notes zijn de release-notes van Previous tot HEAD (zie internal/releasenotes).
	Notes string `json:"notes"`
	// NotesWithQuestions zijn dezelfde notes met onder elk item de vragen van agents uit
	// refs/notes/agents (Why: …); gelijk aan Notes als er geen zijn. Questions telt de vragen.
	NotesWithQuestions string `json:"notesWithQuestions"`
	Questions          int    `json:"questions"`
	// ShareNotes is wat de gebruiker voor deze repository koos: de notes meepushen en de vragen in de
	// release-notes zetten. Standaard uit, want een vraag kan gevoelig zijn.
	ShareNotes bool `json:"shareNotes"`
	// Published: de commit staat al op een remote. Zo niet, dan komt hij met de tag mee.
	Published bool `json:"published"`
	// CI is de CI-status van de commit volgens de forge: "passed", "failed", "running", of leeg
	// zonder forge, zonder CI of voor een commit die nog niet gepubliceerd is.
	CI string `json:"ci"`
	// Dirty: er zijn ongecommitte wijzigingen; die komen niet in de release.
	Dirty bool `json:"dirty"`
	// Remote is de remote waarnaar de tag gaat; leeg als er geen is.
	Remote string `json:"remote"`
}

// ReleaseRequest is de tag die de gebruiker wil maken.
type ReleaseRequest struct {
	Tag     string `json:"tag"`
	Message string `json:"message"`
	// Sign ondertekent de tag (zie SigningService); zoals bij CreateTag is een bericht dan verplicht.
	Sign bool `json:"sign"`
	// ShareNotes pusht de notes van agents (refs/notes/agents) vóór de tag naar de remote, zodat de
	// release-workflow de vragen in de release-notes kan zetten. De keuze blijft voor deze repository
	// bewaard; uit haalt hem weg, maar haalt wat al gepusht is niet van de remote.
	ShareNotes bool `json:"shareNotes"`
}

// ReleaseResult zegt wat er gemaakt is.
type ReleaseResult struct {
	Tag    string `json:"tag"`
	Commit string `json:"commit"`
	Remote string `json:"remote"`
	// Warnings zijn wat niet gelukt is zonder dat de release zelf mislukte, zoals de notes die de
	// remote niet aannam.
	Warnings []string `json:"warnings"`
}

// ShareNotesStore bewaart per repository of de notes van agents bij een release meegaan.
type ShareNotesStore interface {
	ShareAgentNotes(repository string) (bool, error)
	SetShareAgentNotes(repository string, share bool) error
}

// ReleaseService plant en maakt releases.
type ReleaseService struct {
	workspace *Workspace
	forge     *ForgeService
	sharing   ShareNotesStore
}

// NewReleaseService maakt een ReleaseService; forge mag nil zijn (dan is er geen CI-status) en sharing
// ook (dan kunnen de notes van agents niet mee).
func NewReleaseService(workspace *Workspace, forge *ForgeService, sharing ShareNotesStore) *ReleaseService {
	return &ReleaseService{workspace: workspace, forge: forge, sharing: sharing}
}

// mainRoot is de hoofdwerkmap van de repository van root: daar hoort de keuze bij, zoals het
// testcommando.
func (s *ReleaseService) mainRoot(ctx context.Context, root string) string {
	if worktrees, err := s.workspace.git.Worktrees(ctx, root); err == nil && len(worktrees) > 0 {
		return worktrees[0].Path
	}

	return root
}

// shareNotes is de keuze van de gebruiker voor deze repository; uit als hij niet te lezen is.
func (s *ReleaseService) shareNotes(ctx context.Context, root string) bool {
	if s.sharing == nil {
		return false
	}
	share, err := s.sharing.ShareAgentNotes(s.mainRoot(ctx, root))

	return err == nil && share
}

// Plan zegt wat er bij Release… te kiezen valt voor de branch van de tab: de volgende versies, de
// notes, en of het veilig lijkt. Een detached HEAD heeft geen release.
func (s *ReleaseService) Plan(ctx context.Context, root string) (ReleasePlan, error) {
	if err := s.workspace.require(root); err != nil {
		return ReleasePlan{}, err
	}

	runner := s.workspace.git
	head, err := runner.Head(ctx, root)
	if err != nil {
		return ReleasePlan{}, toError(err)
	}
	if head.Detached || head.Unborn || head.Branch == "" {
		return ReleasePlan{}, &Error{Code: CodeDetached, Detail: "a release needs a branch"}
	}

	plan := ReleasePlan{Branch: head.Branch, Commit: head.Commit}

	names, err := runner.TagsMerged(ctx, root)
	if err != nil {
		return ReleasePlan{}, toError(err)
	}
	version, prefix, found := latestVersion(names)
	if found {
		plan.Previous = prefix + version.String()
		if plan.Since, err = runner.CountSince(ctx, root, plan.Previous); err != nil {
			return ReleasePlan{}, toError(err)
		}
	} else {
		prefix = "v"
	}
	plan.Options = nextVersions(version, prefix, found)

	notesCtx, cancel := context.WithTimeout(ctx, releaseTimeout)
	defer cancel()
	if plan.Notes, err = releasenotes.Build(notesCtx, runner, root, plan.Previous, "HEAD"); err != nil {
		return ReleasePlan{}, toError(err)
	}
	plan.NotesWithQuestions = plan.Notes
	if s.sharing != nil {
		plan.ShareNotes = s.shareNotes(ctx, root)

		withQuestions, err := releasenotes.BuildWith(notesCtx, runner, root, plan.Previous, "HEAD", releasenotes.Options{AgentNotes: true})
		if err != nil {
			return ReleasePlan{}, toError(err)
		}
		plan.NotesWithQuestions = withQuestions
		plan.Questions = strings.Count(withQuestions, "\n  Why: ")
	}

	if remote, err := runner.RemoteName(ctx, root); err == nil {
		plan.Remote = remote
	}
	if unpublished, err := runner.Unpublished(ctx, root, []string{head.Commit}); err == nil {
		plan.Published = !unpublished[head.Commit]
	}
	if dirty, err := s.workspace.hasTrackedChanges(ctx, root); err == nil {
		plan.Dirty = dirty
	}
	if plan.Published && s.forge != nil {
		if states, err := s.forge.CIStatuses(ctx, root, []string{head.Commit}); err == nil {
			plan.CI = string(states[head.Commit])
		}
	}

	return plan, nil
}

// Create maakt de tag op HEAD (geannoteerd, of ondertekend met req.Sign) en pusht hem naar de remote,
// zonder te forceren. Lukt het pushen niet, dan haalt de app de tag weer weg: een release die half
// gemaakt is, hoort er niet te zijn. Er is geen ongedaan maken: een gepushte tag is van anderen.
func (s *ReleaseService) Create(ctx context.Context, root string, req ReleaseRequest) (ReleaseResult, error) {
	if err := s.workspace.require(root); err != nil {
		return ReleaseResult{}, err
	}

	message := strings.TrimSpace(req.Message)
	switch {
	case message == "":
		return ReleaseResult{}, invalidArgument("a release needs a message")
	case len(message) > maxTagMessage:
		return ReleaseResult{}, invalidArgument("the tag message is too long")
	case strings.ContainsRune(message, 0):
		return ReleaseResult{}, invalidArgument("the tag message contains a NUL character")
	}

	runner := s.workspace.git
	if err := runner.CheckTagName(ctx, root, req.Tag); err != nil {
		if errors.Is(err, git.ErrInvalidTagName) {
			return ReleaseResult{}, &Error{Code: CodeInvalidTagName}
		}

		return ReleaseResult{}, toError(err)
	}

	head, err := runner.Head(ctx, root)
	if err != nil {
		return ReleaseResult{}, toError(err)
	}
	if head.Detached || head.Unborn || head.Branch == "" {
		return ReleaseResult{}, &Error{Code: CodeDetached, Detail: "a release needs a branch"}
	}
	existing, err := runner.TagObject(ctx, root, req.Tag)
	switch {
	case err != nil:
		return ReleaseResult{}, toError(err)
	case existing != "":
		return ReleaseResult{}, invalidArgument("a tag named " + req.Tag + " already exists")
	}

	remote, err := runner.RemoteName(ctx, root)
	if err != nil {
		return ReleaseResult{}, toError(err)
	}
	if remote == "" {
		return ReleaseResult{}, &Error{Code: CodeNoRemote}
	}

	ctx, cancel := context.WithTimeout(ctx, releaseTimeout)
	defer cancel()

	// De notes gaan voor de tag: de release-workflow die de tag opmerkt, haalt ze dan al op. Dat gebeurt
	// alleen als de gebruiker het vroeg, en een remote die ze niet aanneemt houdt de release niet tegen.
	result := ReleaseResult{Tag: req.Tag, Commit: head.Commit, Remote: remote, Warnings: []string{}}
	if req.ShareNotes && s.sharing != nil {
		if err := s.sharing.SetShareAgentNotes(s.mainRoot(ctx, root), true); err != nil {
			result.Warnings = append(result.Warnings, "The choice to share agent notes could not be saved.")
		}
		if err := runner.PushNotes(ctx, root, remote, git.IntentNotes); err != nil {
			result.Warnings = append(result.Warnings, notesWarning(err))
		}
	} else if s.sharing != nil && !req.ShareNotes {
		_ = s.sharing.SetShareAgentNotes(s.mainRoot(ctx, root), false) //nolint:errcheck // Een keuze die niet bleef staan, is uit.
	}

	if err := runner.CreateTag(ctx, root, req.Tag, head.Commit, git.TagOptions{Message: message, Sign: req.Sign}); err != nil {
		return ReleaseResult{}, toError(err)
	}
	if err := runner.PushTag(ctx, root, remote, req.Tag, nil); err != nil {
		// Ook als de aanroeper annuleerde: de tag die wij maakten, laten we niet liggen.
		_ = runner.DeleteTag(context.WithoutCancel(ctx), root, req.Tag) //nolint:errcheck // Het pushen mislukte al; dat is de fout.

		return ReleaseResult{}, toError(err)
	}

	return result, nil
}

// notesWarning is de zin voor de gebruiker als de notes van agents niet naar de remote gingen.
func notesWarning(err error) string {
	if errors.Is(err, git.ErrPushRejected) {
		return "The remote has agent notes this repository does not: fetch refs/notes/agents first. The release goes on without them."
	}

	return "The agent notes could not be pushed, so the release notes on the forge may lack the questions."
}

// semver is een versie X.Y.Z.
type semver struct{ major, minor, patch int }

func (v semver) String() string { return fmt.Sprintf("%d.%d.%d", v.major, v.minor, v.patch) }

func (v semver) less(other semver) bool {
	if v.major != other.major {
		return v.major < other.major
	}
	if v.minor != other.minor {
		return v.minor < other.minor
	}

	return v.patch < other.patch
}

// latestVersion geeft de hoogste versietag uit names, en of hij een "v" heeft. Andere namen
// (v1.2, nightly, 1.2.3-rc1) tellen niet mee.
func latestVersion(names []string) (best semver, prefix string, found bool) {
	for _, name := range names {
		match := releaseTag.FindStringSubmatch(name)
		if match == nil {
			continue
		}
		major, _ := strconv.Atoi(match[2]) //nolint:errcheck // Het patroon laat alleen cijfers toe.
		minor, _ := strconv.Atoi(match[3]) //nolint:errcheck // Zie boven.
		patch, _ := strconv.Atoi(match[4]) //nolint:errcheck // Zie boven.
		version := semver{major, minor, patch}
		if !found || best.less(version) {
			best, prefix, found = version, match[1], true
		}
	}

	return best, prefix, found
}

// nextVersions zijn de keuzes na version. Zonder vorige release begint het bij 0.1.0 (minor) of
// 1.0.0 (major); patch heeft dan geen betekenis, en komt als 0.0.1 toch mee.
func nextVersions(version semver, prefix string, found bool) []ReleaseOption {
	patch := semver{version.major, version.minor, version.patch + 1}
	minor := semver{version.major, version.minor + 1, 0}
	major := semver{version.major + 1, 0, 0}
	if !found {
		minor, major = semver{0, 1, 0}, semver{1, 0, 0}
	}

	return []ReleaseOption{
		{Bump: BumpPatch, Tag: prefix + patch.String()},
		{Bump: BumpMinor, Tag: prefix + minor.String()},
		{Bump: BumpMajor, Tag: prefix + major.String()},
	}
}
