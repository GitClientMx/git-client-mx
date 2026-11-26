package services

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func configLine(report ConfigReport, key, scope string) (ConfigLine, bool) {
	for _, line := range report.Lines {
		if line.Key == key && line.Scope == scope {
			return line, true
		}
	}

	return ConfigLine{}, false
}

func TestConfigListShowsScopeAndFileAndMarksOverrides(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.git("config", "--local", "user.name", "Lokaal")
	e.git("config", "--local", "alias.st", "status -sb")
	e.git("config", "--local", "--add", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	e.git("config", "--local", "--add", "remote.origin.fetch", "+refs/tags/*:refs/tags/*")
	service := NewConfigService(e.workspace)

	report, err := service.List(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	name, ok := configLine(report, "user.name", "local")
	if !ok || name.Value != "Lokaal" || !name.HasValue || name.Hidden || name.Risky || name.Overridden {
		t.Fatalf("user.name = %+v", name)
	}
	if filepath.Base(name.File) != "config" || !strings.Contains(filepath.ToSlash(name.File), ".git/") || !strings.HasPrefix(name.Origin, "file:") {
		t.Errorf("file = %q, origin = %q", name.File, name.Origin)
	}

	// De testomgeving zet user.name ook globaal: die waarde wordt overschreven door de lokale.
	if global, ok := configLine(report, "user.name", "global"); ok && !global.Overridden {
		t.Errorf("the global user.name must be overridden: %+v", global)
	}

	// Een alias kan een shellcommando zijn en heet daarom riskant.
	if alias, ok := configLine(report, "alias.st", "local"); !ok || !alias.Risky {
		t.Errorf("alias.st = %+v", alias)
	}

	// Een sleutel die meer waarden mag hebben, wordt nooit overschreven genoemd.
	fetches := 0
	for _, line := range report.Lines {
		if line.Key == "remote.origin.fetch" {
			fetches++
			if line.Overridden {
				t.Errorf("a multi-valued key is never overridden: %+v", line)
			}
		}
	}
	if fetches != 2 {
		t.Errorf("fetch lines = %d", fetches)
	}
}

func TestConfigListHidesSecrets(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	e.git("config", "--local", "remote.origin.url", "https://jan:geheim-wachtwoord@example.com/x.git")
	e.git("config", "--local", "http.extraHeader", "AUTHORIZATION: bearer abcdef0123456789")
	e.git("config", "--local", "sendemail.smtpPassword", "hunter2hunter2")
	e.git("config", "--local", "tool.apitoken", "t0k3n")
	e.git("config", "--local", "remote.origin.pushurl", "ssh://git@example.com/x.git")
	service := NewConfigService(e.workspace)

	report, err := service.List(context.Background(), e.root)
	if err != nil {
		t.Fatal(err)
	}

	for _, line := range report.Lines {
		for _, secret := range []string{"geheim-wachtwoord", "abcdef0123456789", "hunter2hunter2", "t0k3n"} {
			if strings.Contains(line.Value, secret) || strings.Contains(line.Origin, secret) {
				t.Errorf("%s leaks %q: %+v", line.Key, secret, line)
			}
		}
	}

	url, _ := configLine(report, "remote.origin.url", "local")
	if !url.Hidden || !strings.Contains(url.Value, "jan:") || !strings.Contains(url.Value, "@example.com/x.git") {
		t.Errorf("url = %+v", url)
	}
	for _, key := range []string{"http.extraheader", "sendemail.smtppassword", "tool.apitoken"} {
		if line, ok := configLine(report, key, "local"); !ok || !line.Hidden || line.Value != ConfigValueHidden {
			t.Errorf("%s = %+v", key, line)
		}
	}
	// Een gewone URL blijft zoals hij is.
	if push, _ := configLine(report, "remote.origin.pushurl", "local"); push.Hidden || push.Value != "ssh://git@example.com/x.git" {
		t.Errorf("pushurl = %+v", push)
	}
}

func TestConfigListRefusesAClosedRepository(t *testing.T) {
	t.Parallel()

	e := newEnv(t)
	if _, err := NewConfigService(e.workspace).List(context.Background(), e.dir); err == nil {
		t.Error("an unopened repository must be refused")
	}
}
