package git

import (
	"context"
	"errors"
	"testing"
)

func TestValidFlowName(t *testing.T) {
	t.Parallel()

	good := []string{"login", "1.2.0", "feat/login-page", "a_b"}
	bad := []string{"", "-x", "--force", "a..b", "a b", "a*", "a?b", "a[1]", "a~1", "a^b", "a:b", "a\\b", "/a", "a//b", "a.lock", "a/", ".hidden", "a\nb"}
	for _, name := range good {
		if !ValidFlowName(name) {
			t.Errorf("ValidFlowName(%q) = false", name)
		}
	}
	for _, name := range bad {
		if ValidFlowName(name) {
			t.Errorf("ValidFlowName(%q) = true", name)
		}
	}
}

func TestValidateGitFlow(t *testing.T) {
	t.Parallel()

	if err := ValidateGitFlow(DefaultGitFlow("main")); err != nil {
		t.Fatalf("default: %v", err)
	}

	broken := map[string]func(c *FlowConfig){
		"master option":      func(c *FlowConfig) { c.Master = "--delete" },
		"develop glob":       func(c *FlowConfig) { c.Develop = "dev*" },
		"same branch":        func(c *FlowConfig) { c.Develop = c.Master },
		"prefix dotdot":      func(c *FlowConfig) { c.Feature = "../x/" },
		"empty prefix":       func(c *FlowConfig) { c.Release = "" },
		"version tag option": func(c *FlowConfig) { c.VersionTag = "-v" },
		"version tag glob":   func(c *FlowConfig) { c.VersionTag = "v*" },
	}
	for name, change := range broken {
		config := DefaultGitFlow("main")
		change(&config)
		if err := ValidateGitFlow(config); !errors.Is(err, ErrInvalidGitFlowConfig) {
			t.Errorf("%s: err = %v", name, err)
		}
	}

	empty := DefaultGitFlow("main")
	empty.VersionTag = ""
	if err := ValidateGitFlow(empty); err != nil {
		t.Errorf("an empty version tag prefix is fine: %v", err)
	}
}

func TestGitFlowReadsAndWritesConfig(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	config, err := runner.GitFlow(ctx, dir)
	if err != nil || config.Configured {
		t.Fatalf("without config = %+v, %v", config, err)
	}

	want := DefaultGitFlow("main")
	want.Feature = "feat/"
	want.VersionTag = "v"
	if err := runner.SetGitFlow(ctx, dir, want); err != nil {
		t.Fatal(err)
	}

	got, err := runner.GitFlow(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	want.Configured = true
	if got != want {
		t.Errorf("GitFlow = %+v, want %+v", got, want)
	}

	// Een lege versietag blijft leeg en is geen ontbrekende sleutel.
	want.VersionTag = ""
	want.Configured = false
	if err := runner.SetGitFlow(ctx, dir, want); err != nil {
		t.Fatal(err)
	}
	if got, err = runner.GitFlow(ctx, dir); err != nil || got.VersionTag != "" || !got.Configured {
		t.Errorf("empty version tag: %+v, %v", got, err)
	}
}

func TestGitFlowRejectsInvalidConfigValues(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	runner := NewRunner()
	ctx := context.Background()

	git(t, dir, "config", "gitflow.branch.master", "main")
	git(t, dir, "config", "gitflow.branch.develop", "develop")
	git(t, dir, "config", "gitflow.prefix.hotfix", "--evil/")

	if _, err := runner.GitFlow(ctx, dir); !errors.Is(err, ErrInvalidGitFlowConfig) {
		t.Errorf("err = %v, want ErrInvalidGitFlowConfig", err)
	}

	// Alleen de ene sleutel mist: dan is het nog geen git-flow-repository.
	git(t, dir, "config", "--unset", "gitflow.branch.develop")
	if config, err := runner.GitFlow(ctx, dir); err != nil || config.Configured {
		t.Errorf("one key = %+v, %v", config, err)
	}
}
