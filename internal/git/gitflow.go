package git

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// ErrInvalidGitFlowConfig betekent dat een gitflow.*-waarde geen bruikbare branchnaam of geen bruikbaar voorvoegsel is.
var ErrInvalidGitFlowConfig = errors.New("git: invalid gitflow configuration")

// De sleutels van git-flow in de config. Het zijn gegevens: de app leest en schrijft ze, en start `git flow` nooit.
const (
	gitFlowMaster     = "gitflow.branch.master"
	gitFlowDevelop    = "gitflow.branch.develop"
	gitFlowFeature    = "gitflow.prefix.feature"
	gitFlowBugfix     = "gitflow.prefix.bugfix"
	gitFlowRelease    = "gitflow.prefix.release"
	gitFlowHotfix     = "gitflow.prefix.hotfix"
	gitFlowSupport    = "gitflow.prefix.support"
	gitFlowVersionTag = "gitflow.prefix.versiontag"
)

// FlowConfig is de git-flow-configuratie van een repository.
type FlowConfig struct {
	// Configured is waar als zowel de productiebranch als de ontwikkelbranch er staan.
	Configured bool
	Master     string
	Develop    string
	Feature    string
	Bugfix     string
	Release    string
	Hotfix     string
	Support    string
	// VersionTag is het voorvoegsel van een versietag ("v"); mag leeg zijn.
	VersionTag string
}

// DefaultGitFlow is wat `git flow init -d` zou zetten, met master als productiebranch.
func DefaultGitFlow(master string) FlowConfig {
	if master == "" {
		master = "master"
	}

	return FlowConfig{
		Master: master, Develop: "develop", Feature: "feature/", Bugfix: "bugfix/",
		Release: "release/", Hotfix: "hotfix/", Support: "support/",
	}
}

// Entries zijn de sleutels en waarden zoals ze in de config komen, in vaste volgorde.
func (c FlowConfig) Entries() [][2]string {
	return [][2]string{
		{gitFlowMaster, c.Master}, {gitFlowDevelop, c.Develop},
		{gitFlowFeature, c.Feature}, {gitFlowBugfix, c.Bugfix}, {gitFlowRelease, c.Release},
		{gitFlowHotfix, c.Hotfix}, {gitFlowSupport, c.Support}, {gitFlowVersionTag, c.VersionTag},
	}
}

// ValidateGitFlow controleert alle waarden van c als branchnaam of voorvoegsel.
func ValidateGitFlow(c FlowConfig) error {
	if !validFlowName(c.Master, false, false) || !validFlowName(c.Develop, false, false) || c.Master == c.Develop {
		return fmt.Errorf("%w: branch names", ErrInvalidGitFlowConfig)
	}
	for _, prefix := range []string{c.Feature, c.Bugfix, c.Release, c.Hotfix, c.Support} {
		if !validFlowName(prefix, false, true) {
			return fmt.Errorf("%w: prefix %q", ErrInvalidGitFlowConfig, prefix)
		}
	}
	if !validFlowName(c.VersionTag, true, true) {
		return fmt.Errorf("%w: version tag prefix %q", ErrInvalidGitFlowConfig, c.VersionTag)
	}

	return nil
}

// ValidFlowName zegt of name als onderdeel van een branchnaam of tagnaam deugt: letters, cijfers en . _ - /, geen
// optie, geen glob-teken, geen "..".
func ValidFlowName(name string) bool {
	return validFlowName(name, false, false)
}

// validFlowName is de controle op een waarde uit de config of van de gebruiker. Een voorvoegsel mag op / eindigen, een
// branchnaam niet; leeg mag alleen als allowEmpty.
func validFlowName(value string, allowEmpty, prefix bool) bool {
	if value == "" {
		return allowEmpty
	}
	if len(value) > 100 || strings.HasPrefix(value, "-") || strings.HasPrefix(value, "/") || strings.HasPrefix(value, ".") ||
		strings.Contains(value, "..") || strings.Contains(value, "//") || strings.Contains(value, "/.") ||
		strings.HasSuffix(value, ".lock") || strings.HasSuffix(value, ".") || (!prefix && strings.HasSuffix(value, "/")) {
		return false
	}
	for _, c := range value {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-', c == '/':
		default:
			return false
		}
	}

	return true
}

// GitFlow leest de gitflow.*-sleutels. Ontbreken de twee branchnamen, dan is Configured onwaar en zijn de waarden
// leeg; ontbrekende voorvoegsels krijgen de standaardwaarde. Een waarde die niet deugt, is ErrInvalidGitFlowConfig.
func (r *Runner) GitFlow(ctx context.Context, root string) (FlowConfig, error) {
	entries, err := r.ConfigList(ctx, root)
	if err != nil {
		return FlowConfig{}, err
	}

	values := map[string]string{}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Key, "gitflow.") {
			values[entry.Key] = entry.Value
		}
	}

	master, hasMaster := values[gitFlowMaster]
	develop, hasDevelop := values[gitFlowDevelop]
	if !hasMaster || !hasDevelop {
		return FlowConfig{}, nil
	}

	config := DefaultGitFlow(master)
	config.Develop = develop
	for key, target := range map[string]*string{
		gitFlowFeature: &config.Feature, gitFlowBugfix: &config.Bugfix, gitFlowRelease: &config.Release,
		gitFlowHotfix: &config.Hotfix, gitFlowSupport: &config.Support, gitFlowVersionTag: &config.VersionTag,
	} {
		if value, ok := values[key]; ok {
			*target = value
		}
	}
	if err := ValidateGitFlow(config); err != nil {
		return FlowConfig{}, err
	}
	config.Configured = true

	return config, nil
}

// SetGitFlow schrijft de gitflow.*-sleutels in de config van de repository, na controle van alle waarden.
func (r *Runner) SetGitFlow(ctx context.Context, root string, config FlowConfig) error {
	if err := ValidateGitFlow(config); err != nil {
		return err
	}

	for _, entry := range config.Entries() {
		// Na "--" is een waarde die met een streepje begint geen optie; een lege waarde (versietag) blijft staan.
		if _, err := r.Run(ctx, root, "config", "--local", "--replace-all", "--", entry[0], entry[1]); err != nil {
			return err
		}
	}

	return nil
}
