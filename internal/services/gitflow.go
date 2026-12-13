package services

import (
	"context"
	"errors"
	"slices"
	"strings"

	"git-client-mx/internal/git"
)

// GitFlowSettings is de git-flow-configuratie van een repository, zoals de dialoog hem toont en schrijft.
type GitFlowSettings struct {
	// Configured is waar als de repository gitflow.branch.master en gitflow.branch.develop heeft. Anders zijn de
	// waarden een voorstel (Init schrijft ze pas na bevestiging).
	Configured bool   `json:"configured"`
	Master     string `json:"master"`
	Develop    string `json:"develop"`
	Feature    string `json:"feature"`
	Bugfix     string `json:"bugfix"`
	Release    string `json:"release"`
	Hotfix     string `json:"hotfix"`
	Support    string `json:"support"`
	// VersionTag is het voorvoegsel van de tag bij een release of hotfix; mag leeg zijn.
	VersionTag string `json:"versionTag"`
	// DevelopExists: de ontwikkelbranch bestaat al. Zo niet, dan maakt Init hem op de productiebranch.
	DevelopExists bool `json:"developExists"`
}

// GitFlowFinish is wat Finish deed. Bij een conflict staat Conflict aan: de merge loopt nog, de gewone conflictafhandeling
// neemt het over, en Finish opnieuw aanroepen gaat verder waar het ophield.
type GitFlowFinish struct {
	Conflict bool `json:"conflict"`
	// Done noemt de stappen die klaar zijn, in het Engels, voor in een melding.
	Done []string `json:"done"`
	// Remaining noemt de stappen die nog moeten.
	Remaining []string `json:"remaining"`
}

// GitFlowService maakt en rondt branches af volgens de gitflow.*-config. Het programma `git flow` wordt nooit gestart: de
// service gebruikt dezelfde acties als de rest van de app (branch maken, wisselen, mergen, taggen), met hun snapshot en
// hun regel in Ongedaan maken.
type GitFlowService struct {
	workspace  *Workspace
	branches   *BranchService
	operations *OperationService
}

// NewGitFlowService maakt een GitFlowService.
func NewGitFlowService(workspace *Workspace, branches *BranchService, operations *OperationService) *GitFlowService {
	return &GitFlowService{workspace: workspace, branches: branches, operations: operations}
}

// De soorten branches die Start en Finish kennen.
const (
	flowFeature = "feature"
	flowBugfix  = "bugfix"
	flowRelease = "release"
	flowHotfix  = "hotfix"
)

func settingsFrom(config git.FlowConfig) GitFlowSettings {
	return GitFlowSettings{
		Configured: config.Configured, Master: config.Master, Develop: config.Develop, Feature: config.Feature,
		Bugfix: config.Bugfix, Release: config.Release, Hotfix: config.Hotfix, Support: config.Support, VersionTag: config.VersionTag,
	}
}

func configFrom(settings GitFlowSettings) git.FlowConfig {
	return git.FlowConfig{
		Master: settings.Master, Develop: settings.Develop, Feature: settings.Feature, Bugfix: settings.Bugfix,
		Release: settings.Release, Hotfix: settings.Hotfix, Support: settings.Support, VersionTag: settings.VersionTag,
	}
}

func flowError(err error) error {
	if errors.Is(err, git.ErrInvalidGitFlowConfig) {
		return invalidArgument(err.Error())
	}

	return toError(err)
}

// Config geeft de git-flow-configuratie. Staat die er niet, dan is Configured onwaar en zijn de waarden het voorstel voor
// Init: master of main (wat er is) en develop, met de gebruikelijke voorvoegsels.
func (s *GitFlowService) Config(ctx context.Context, root string) (GitFlowSettings, error) {
	if err := s.workspace.require(root); err != nil {
		return GitFlowSettings{}, err
	}

	config, err := s.workspace.git.GitFlow(ctx, root)
	if err != nil {
		return GitFlowSettings{}, flowError(err)
	}

	names, err := s.localBranches(ctx, root)
	if err != nil {
		return GitFlowSettings{}, err
	}
	if !config.Configured {
		master := "master"
		if !slices.Contains(names, "master") && slices.Contains(names, "main") {
			master = "main"
		}
		config = git.DefaultGitFlow(master)
	}

	settings := settingsFrom(config)
	settings.DevelopExists = slices.Contains(names, config.Develop)

	return settings, nil
}

// Init schrijft de gitflow.*-sleutels in de config van de repository, en maakt de ontwikkelbranch op de productiebranch
// als die er nog niet is. Het kan alleen als er nog geen configuratie staat, en als de productiebranch bestaat.
func (s *GitFlowService) Init(ctx context.Context, root string, settings GitFlowSettings) error {
	if err := s.workspace.require(root); err != nil {
		return err
	}

	current, err := s.workspace.git.GitFlow(ctx, root)
	if err != nil {
		return flowError(err)
	}
	if current.Configured {
		return invalidArgument("git flow is already set up in this repository")
	}

	config := configFrom(settings)
	if err := git.ValidateGitFlow(config); err != nil {
		return flowError(err)
	}
	names, err := s.localBranches(ctx, root)
	if err != nil {
		return err
	}
	if !slices.Contains(names, config.Master) {
		return invalidArgument("the branch " + config.Master + " does not exist")
	}

	if err := s.workspace.git.SetGitFlow(ctx, root, config); err != nil {
		return flowError(err)
	}
	if slices.Contains(names, config.Develop) {
		return nil
	}

	return s.branches.Create(ctx, root, config.Develop, config.Master, false)
}

// Start maakt de branch voor kind ("feature", "bugfix", "release" of "hotfix") met de naam name, vanaf de ontwikkelbranch
// (hotfix: de productiebranch), en wisselt ernaartoe. Het resultaat is de naam van de nieuwe branch.
func (s *GitFlowService) Start(ctx context.Context, root, kind, name string) (string, error) {
	config, names, err := s.configured(ctx, root)
	if err != nil {
		return "", err
	}

	prefix, base := "", config.Develop
	switch kind {
	case flowFeature:
		prefix = config.Feature
	case flowBugfix:
		prefix = config.Bugfix
	case flowRelease:
		prefix = config.Release
	case flowHotfix:
		prefix, base = config.Hotfix, config.Master
	default:
		return "", invalidArgument("unknown kind: " + kind)
	}
	if !git.ValidFlowName(name) {
		return "", invalidArgument("the name may only have letters, digits and . _ - /, and no \"..\"")
	}
	branch := prefix + name
	if slices.Contains(names, branch) {
		return "", invalidArgument("the branch " + branch + " already exists")
	}
	if !slices.Contains(names, base) {
		return "", invalidArgument("the branch " + base + " does not exist")
	}

	if err := s.branches.Create(ctx, root, branch, base, true); err != nil {
		return "", err
	}

	return branch, nil
}

// Finish rondt de git-flow-branch af: een feature of bugfix gaat met een merge-commit in de ontwikkelbranch; een release
// of hotfix gaat met een merge-commit in de productiebranch, krijgt daar een geannoteerde tag (versievoorvoegsel plus
// naam) en gaat via die tag terug in de ontwikkelbranch. Met deleteBranch verdwijnt de branch daarna. Alles loopt over de
// gewone acties; de werkmap moet schoon zijn en de doelbranches moeten bestaan, anders gebeurt er niets.
//
// Stopt een merge voor conflicten, dan geeft Finish Conflict terug met wat al klaar is, en zonder verdere stappen. Na het
// oplossen gaat Finish opnieuw verder: een stap die al klaar is, wordt overgeslagen.
func (s *GitFlowService) Finish(ctx context.Context, root, branch string, deleteBranch bool) (GitFlowFinish, error) {
	config, names, err := s.configured(ctx, root)
	if err != nil {
		return GitFlowFinish{}, err
	}

	kind, name := flowKind(config, branch)
	if kind == "" {
		return GitFlowFinish{}, invalidArgument(branch + " is not a git flow branch")
	}
	if !slices.Contains(names, branch) {
		return GitFlowFinish{}, invalidArgument("the branch " + branch + " does not exist")
	}

	tag := ""
	targets := []string{config.Develop}
	if kind == flowRelease || kind == flowHotfix {
		tag = config.VersionTag + name
		targets = []string{config.Master, config.Develop}
	}
	for _, target := range targets {
		if !slices.Contains(names, target) {
			return GitFlowFinish{}, invalidArgument("the branch " + target + " does not exist")
		}
	}
	if err := s.requireReady(ctx, root, tag, branch, config.Master); err != nil {
		return GitFlowFinish{}, err
	}

	result := GitFlowFinish{Remaining: planFinish(branch, tag, config, deleteBranch)}
	step := func(done string) {
		result.Done = append(result.Done, done)
		result.Remaining = result.Remaining[1:]
	}

	if tag == "" {
		outcome, err := s.mergeInto(ctx, root, config.Develop, branch, "refs/heads/"+branch)
		result.Conflict = outcome.conflict
		if err != nil || !outcome.ok {
			return result, err
		}
		step("Merged " + branch + " into " + config.Develop)
	} else if err := s.finishRelease(ctx, root, branch, tag, kind, config, &result, step); err != nil || result.Conflict {
		return result, err
	}

	if deleteBranch {
		if err := s.branches.Delete(ctx, root, branch, false); err != nil {
			return result, err
		}
		step("Deleted " + branch)
	}

	return result, nil
}

// finishRelease doet de stappen van een release of hotfix: in de productiebranch, taggen, terug in de ontwikkelbranch.
func (s *GitFlowService) finishRelease(
	ctx context.Context, root, branch, tag, kind string, config git.FlowConfig, result *GitFlowFinish, step func(string),
) error {
	runner := s.workspace.git

	outcome, err := s.mergeInto(ctx, root, config.Master, branch, "refs/heads/"+branch)
	result.Conflict = outcome.conflict
	if err != nil || !outcome.ok {
		return err
	}
	step("Merged " + branch + " into " + config.Master)

	head, err := runner.Head(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !runner.TagPointsTo(ctx, root, tag, head.Commit) {
		title := "Release "
		if kind == flowHotfix {
			title = "Hotfix "
		}
		request := TagRequest{Name: tag, Hash: head.Commit, Message: title + strings.TrimPrefix(tag, config.VersionTag)}
		if err := s.branches.CreateTag(ctx, root, request); err != nil {
			return err
		}
	}
	step("Tagged " + tag)

	outcome, err = s.mergeInto(ctx, root, config.Develop, tag, "refs/tags/"+tag)
	result.Conflict = outcome.conflict
	if err != nil || !outcome.ok {
		return err
	}
	step("Merged " + tag + " into " + config.Develop)

	return nil
}

type mergeOutcome struct {
	// ok: de merge is klaar of was al klaar.
	ok       bool
	conflict bool
}

// mergeInto wisselt naar target en merget source (met full als volledige ref) erin met een merge-commit; staat source al
// in target, dan gebeurt er niets. Een conflict is geen fout: de merge loopt dan nog en de uitkomst zegt het.
func (s *GitFlowService) mergeInto(ctx context.Context, root, target, source, full string) (mergeOutcome, error) {
	runner := s.workspace.git

	head, err := runner.Head(ctx, root)
	if err != nil {
		return mergeOutcome{}, toError(err)
	}
	if head.Branch != target {
		if err := s.branches.Switch(ctx, root, target); err != nil {
			return mergeOutcome{}, err
		}
	}

	already, err := runner.IsAncestor(ctx, root, full, "refs/heads/"+target)
	if err != nil {
		return mergeOutcome{}, toError(err)
	}
	if already {
		return mergeOutcome{ok: true}, nil
	}

	// Niet Merge: een release of hotfix mag ook leeg terug in develop, om de geschiedenis te verbinden.
	err = s.operations.merge(ctx, root, source, func() error { return s.operations.workspace.git.Merge(ctx, root, source, true) })
	var serviceErr *Error
	switch {
	case err == nil:
		return mergeOutcome{ok: true}, nil
	case errors.As(err, &serviceErr) && serviceErr.Code == CodeConflict:
		return mergeOutcome{conflict: true}, nil
	}

	return mergeOutcome{}, err
}

// requireReady controleert vooraf wat Finish nodig heeft: een schone werkmap, geen lopende bewerking, een geldige tagnaam
// en geen tag die al elders staat.
func (s *GitFlowService) requireReady(ctx context.Context, root, tag, branch, master string) error {
	runner := s.workspace.git

	op, err := s.workspace.operation(ctx, root)
	if err != nil {
		return toError(err)
	}
	if op.Kind != git.OperationNone {
		return &Error{Code: CodeOperationInProgress, Detail: string(op.Kind)}
	}

	status, err := runner.Status(ctx, root)
	if err != nil {
		return toError(err)
	}
	if len(status.Files) > 0 {
		return invalidArgument("the working tree has changes; commit or stash them first")
	}
	if tag == "" {
		return nil
	}

	if err := runner.CheckTagName(ctx, root, tag); err != nil {
		if errors.Is(err, git.ErrInvalidTagName) {
			return &Error{Code: CodeInvalidTagName}
		}

		return toError(err)
	}
	tags, err := runner.Tags(ctx, root)
	if err != nil {
		return toError(err)
	}
	if !slices.ContainsFunc(tags, func(t git.Tag) bool { return t.Name == tag }) {
		return nil
	}

	// De tag staat er al: dan alleen als dit een vervolg is, met de branch al in de productiebranch en de tag op de tip.
	merged, err := runner.IsAncestor(ctx, root, "refs/heads/"+branch, "refs/heads/"+master)
	if err != nil {
		return toError(err)
	}
	tip, err := runner.Read(ctx, root, "rev-parse", "--verify", "refs/heads/"+master)
	if err != nil {
		return toError(err)
	}
	if !merged || !runner.TagPointsTo(ctx, root, tag, strings.TrimSpace(string(tip))) {
		return invalidArgument("the tag " + tag + " already exists")
	}

	return nil
}

// planFinish zegt wat Finish nog gaat doen, voor Remaining.
func planFinish(branch, tag string, config git.FlowConfig, deleteBranch bool) []string {
	plan := []string{"Merge " + branch + " into " + config.Develop}
	if tag != "" {
		plan = []string{"Merge " + branch + " into " + config.Master, "Tag " + tag, "Merge " + tag + " into " + config.Develop}
	}
	if deleteBranch {
		plan = append(plan, "Delete "+branch)
	}

	return plan
}

// configured geeft de configuratie en de lokale branches, en weigert als er geen configuratie staat.
func (s *GitFlowService) configured(ctx context.Context, root string) (git.FlowConfig, []string, error) {
	if err := s.workspace.require(root); err != nil {
		return git.FlowConfig{}, nil, err
	}

	config, err := s.workspace.git.GitFlow(ctx, root)
	if err != nil {
		return git.FlowConfig{}, nil, flowError(err)
	}
	if !config.Configured {
		return git.FlowConfig{}, nil, invalidArgument("git flow is not set up in this repository")
	}

	names, err := s.localBranches(ctx, root)

	return config, names, err
}

func (s *GitFlowService) localBranches(ctx context.Context, root string) ([]string, error) {
	branches, err := s.workspace.git.Branches(ctx, root)
	if err != nil {
		return nil, toError(err)
	}

	var names []string
	for _, b := range branches {
		if !b.Remote {
			names = append(names, b.Name)
		}
	}

	return names, nil
}

// flowKind zegt van welk soort branch een naam is en hoe de rest heet; leeg als het geen git-flow-branch is.
func flowKind(config git.FlowConfig, branch string) (kind, name string) {
	for _, candidate := range []struct{ kind, prefix string }{
		{flowFeature, config.Feature}, {flowBugfix, config.Bugfix}, {flowRelease, config.Release}, {flowHotfix, config.Hotfix},
	} {
		if rest, ok := strings.CutPrefix(branch, candidate.prefix); ok && git.ValidFlowName(rest) {
			return candidate.kind, rest
		}
	}

	return "", ""
}
