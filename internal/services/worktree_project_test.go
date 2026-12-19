package services

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"git-client-mx/internal/agentcli"
	"git-client-mx/internal/settings"
)

func TestComposeProject(t *testing.T) {
	t.Parallel()

	valid := regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)
	base := t.TempDir()
	seen := map[string]string{}
	for _, path := range []string{
		"repo/feat.a", "repo/feat-a", "repo/Feat A", "ander/feat-a", "repo/_.-", "repo/Ünicode", "repo/" + strings.Repeat("lang-", 20),
	} {
		full := filepath.Join(base, filepath.FromSlash(path))
		name := composeProject(full)
		if !valid.MatchString(name) || len(name) > maxProjectSlug+9 {
			t.Errorf("composeProject(%q) = %q, not a compose name", path, name)
		}
		if other, ok := seen[name]; ok {
			t.Errorf("%q and %q both get %q", path, other, name)
		}
		seen[name] = path
		if again := composeProject(full + string(filepath.Separator)); again != name {
			t.Errorf("composeProject(%q) is not stable: %q and %q", path, name, again)
		}
	}
	if got := composeProject(filepath.Join(base, "Login_Form")); !strings.HasPrefix(got, "login_form-") {
		t.Errorf("composeProject = %q, want the folder name in front", got)
	}
}

func TestComposeEnvLeavesAChosenNameAlone(t *testing.T) {
	t.Setenv(composeVariable, "")
	t.Setenv("COMPOSE_FILE", "")

	for name, test := range map[string]struct {
		files   map[string]string
		command string
		chosen  bool
	}{
		"niets":                    {files: map[string]string{".env": "A=1\n", "compose.yaml": "services:\n  db:\n    name: x\n"}},
		"lege waarde":              {files: map[string]string{".env": "COMPOSE_PROJECT_NAME=\n", "compose.yml": "name:\n"}},
		"uitgecommentarieerd":      {files: map[string]string{".env": "# COMPOSE_PROJECT_NAME=x\n", "compose.yml": "# name: x\n"}},
		"in .env":                  {files: map[string]string{".env": "A=1\r\nCOMPOSE_PROJECT_NAME=\"shop\"\r\n"}, chosen: true},
		"name in compose":          {files: map[string]string{"docker-compose.yml": utf8BOM + "name: shop\nservices: {}\n"}, chosen: true},
		"COMPOSE_FILE in .env":     {files: map[string]string{".env": "COMPOSE_FILE=docker/dev.yml\n", "docker/dev.yml": "name: shop\n"}, chosen: true},
		"bestand in het commando":  {files: map[string]string{"docker/dev.yaml": "name: shop\n"}, command: `docker compose -f "docker/dev.yaml" up`, chosen: true},
		"bestand achter =":         {files: map[string]string{"dev.yml": "name: shop\n"}, command: "docker compose --file=./dev.yml up", chosen: true},
		"niet genoemd in commando": {files: map[string]string{"docker/dev.yaml": "name: shop\n"}, command: "docker compose up"},
	} {
		base := t.TempDir()
		main, dir := filepath.Join(base, "main"), filepath.Join(base, "wt")
		for file, content := range test.files {
			path := filepath.Join(dir, filepath.FromSlash(file))
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}

		want := []string{composeVariable + "=" + composeProject(dir)}
		if test.chosen {
			want = nil
		}
		if got := composeEnv(main, dir, test.command); !slices.Equal(got, want) {
			t.Errorf("%s: composeEnv = %v, want %v", name, got, want)
		}
	}

	dir := t.TempDir()
	if got := composeEnv(dir, dir, ""); got != nil {
		t.Errorf("composeEnv in the main folder = %v, want nothing", got)
	}
	t.Setenv(composeVariable, "van-mij")
	if got := composeEnv(t.TempDir(), dir, ""); got != nil {
		t.Errorf("composeEnv with the variable set = %v, want nothing", got)
	}
}

func TestSetupCommandsGetTheProjectOfTheWorktree(t *testing.T) {
	t.Setenv(composeVariable, "")
	t.Setenv("COMPOSE_FILE", "")

	e := newWorktreeEnv(t)
	path := e.create("one")
	consoles := &fakeConsoles{launcher: &fakeLauncher{running: map[int]chan struct{}{}}}
	terminals := NewTerminalService(consoles.start, &fakeNotifier{})
	var envs [][]string
	EnableCommandTerminals(terminals, func(dir, command string, env []string, cols, rows int) (PTY, error) {
		envs = append(envs, env)

		return consoles.start(dir, agentcli.Start{Task: command}, cols, rows)
	})
	e.service.terminals = terminals
	GiveSetupsTo(e.service, shotSetups{settings.WorktreeSetup{Command: "up -p {project}", Run: "run {project}", URL: "http://{project}.localhost/"}})

	prepared, err := e.service.Prepare(context.Background(), e.root, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := terminals.Close(prepared.ID); err != nil {
			t.Error(err)
		}
	}()
	tried, err := e.service.Try(context.Background(), e.root, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := terminals.Close(tried.ID); err != nil {
			t.Error(err)
		}
	}()

	name := composeProject(prepared.Path)
	if prepared.Command != "up -p "+name || tried.Command != "run "+name || tried.URL != "http://"+name+".localhost/" {
		t.Errorf("commands = %q, %q, %q, want project %q", prepared.Command, tried.Command, tried.URL, name)
	}
	want := []string{composeVariable + "=" + name}
	if len(envs) != 2 || !slices.Equal(envs[0], want) || !slices.Equal(envs[1], want) {
		t.Errorf("env = %v, want %v twice", envs, want)
	}
}
