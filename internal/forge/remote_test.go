package forge

import "testing"

func TestParseRemote(t *testing.T) {
	tests := []struct {
		raw  string
		want Remote
	}{
		{"https://github.com/iemand/app.git", Remote{Scheme: "https", Host: "github.com", Path: "iemand/app"}},
		{"https://github.com/iemand/app", Remote{Scheme: "https", Host: "github.com", Path: "iemand/app"}},
		{"https://github.com/iemand/app/", Remote{Scheme: "https", Host: "github.com", Path: "iemand/app"}},
		{"HTTPS://GitHub.com/Iemand/App.git", Remote{Scheme: "https", Host: "github.com", Path: "Iemand/App"}},
		{"https://github.com:443/iemand/app.git", Remote{Scheme: "https", Host: "github.com", Path: "iemand/app"}},
		{"http://192.168.1.33:3000/team/app.git", Remote{Scheme: "http", Host: "192.168.1.33", Port: "3000", Path: "team/app"}},
		{"https://git.example.com:8443/team/app", Remote{Scheme: "https", Host: "git.example.com", Port: "8443", Path: "team/app"}},
		{"ssh://git@github.com/iemand/app.git", Remote{Scheme: "ssh", Host: "github.com", Path: "iemand/app"}},
		// De poort van ssh is niet die van de web-API.
		{"ssh://git@git.example.com:2222/team/app.git", Remote{Scheme: "ssh", Host: "git.example.com", Path: "team/app"}},
		{"git@github.com:iemand/app.git", Remote{Scheme: "ssh", Host: "github.com", Path: "iemand/app"}},
		{"github.com:iemand/app", Remote{Scheme: "ssh", Host: "github.com", Path: "iemand/app"}},
		{"git@codeberg.org:/iemand/app.git", Remote{Scheme: "ssh", Host: "codeberg.org", Path: "iemand/app"}},
		{"git://git.example.com/team/app.git", Remote{Scheme: "ssh", Host: "git.example.com", Path: "team/app"}},
		// GitLab-subgroepen.
		{"https://gitlab.com/groep/sub/app.git", Remote{Scheme: "https", Host: "gitlab.com", Path: "groep/sub/app"}},
		{"git@gitlab.com:groep/sub/dieper/app.git", Remote{Scheme: "ssh", Host: "gitlab.com", Path: "groep/sub/dieper/app"}},
		{"https://dev.azure.com/org/project/_git/app", Remote{Scheme: "https", Host: "dev.azure.com", Path: "org/project/_git/app"}},
		{"  https://bitbucket.org/team/app.git\n", Remote{Scheme: "https", Host: "bitbucket.org", Path: "team/app"}},
	}
	for _, tt := range tests {
		got, ok := ParseRemote(tt.raw)
		if !ok || got != tt.want {
			t.Errorf("ParseRemote(%q) = %+v, %v; want %+v", tt.raw, got, ok, tt.want)
		}
	}
}

func TestParseRemoteRefusesLocalAndIncomplete(t *testing.T) {
	for _, raw := range []string{
		"",
		`C:\projects\app`,
		"C:/projects/app",
		"/srv/git/app.git",
		"../app.git",
		"file:///srv/git/app.git",
		"https://github.com",
		"https://github.com/iemand",
		"git@github.com:app.git",
		"https://github.com/iemand/../app",
		"https://github.com/iemand//app",
		"ftp://example.com/team/app",
		"[::1]:team/app",
	} {
		if got, ok := ParseRemote(raw); ok {
			t.Errorf("ParseRemote(%q) = %+v, want geen remote", raw, got)
		}
	}
}

func TestRemoteWebURLAndParts(t *testing.T) {
	tests := []struct {
		raw, web, host, owner, name string
	}{
		{"git@github.com:iemand/app.git", "https://github.com", "github.com", "iemand", "app"},
		{"http://192.168.1.33:3000/team/app.git", "http://192.168.1.33:3000", "192.168.1.33:3000", "team", "app"},
		{"ssh://git@git.example.com:2222/groep/sub/app.git", "https://git.example.com", "git.example.com", "groep", "app"},
	}
	for _, tt := range tests {
		remote, ok := ParseRemote(tt.raw)
		if !ok {
			t.Fatalf("ParseRemote(%q) faalde", tt.raw)
		}
		if remote.WebURL() != tt.web || remote.WebHost() != tt.host || remote.Owner() != tt.owner || remote.Name() != tt.name {
			t.Errorf("%q: WebURL %q, WebHost %q, Owner %q, Name %q", tt.raw, remote.WebURL(), remote.WebHost(), remote.Owner(), remote.Name())
		}
	}
}

func TestKnownKind(t *testing.T) {
	tests := map[string]Kind{
		"github.com":            GitHub,
		"GitHub.com":            GitHub,
		"ssh.github.com":        GitHub,
		"ssh.bitbucket.org":     Bitbucket,
		"altssh.bitbucket.org":  Bitbucket,
		"gitlab.com":            GitLab,
		"codeberg.org":          Forgejo,
		"bitbucket.org":         Bitbucket,
		"dev.azure.com":         Azure,
		"ssh.dev.azure.com":     Azure,
		"team.visualstudio.com": Azure,
		"git.example.com":       Unknown,
		"github.com.evil.test":  Unknown,
	}
	for host, want := range tests {
		if got := KnownKind(host); got != want {
			t.Errorf("KnownKind(%q) = %q, want %q", host, got, want)
		}
	}
}

func TestCommitURL(t *testing.T) {
	t.Parallel()

	sha := "0123456789abcdef0123456789abcdef01234567"
	for name, tc := range map[string]struct {
		kind Kind
		url  string
		want string
	}{
		"GitHub":             {GitHub, "git@github.com:o/r.git", "https://github.com/o/r/commit/" + sha + "/checks"},
		"GitLab met groepen": {GitLab, "https://gitlab.com/g/s/r.git", "https://gitlab.com/g/s/r/-/commit/" + sha + "/pipelines"},
		"Forgejo":            {Forgejo, "https://codeberg.org/o/r", "https://codeberg.org/o/r/commit/" + sha},
		"Bitbucket":          {Bitbucket, "git@ssh.bitbucket.org:o/r.git", "https://bitbucket.org/o/r/commits/" + sha},
		"Azure DevOps":       {Azure, "https://dev.azure.com/o/p/_git/r", "https://dev.azure.com/o/p/_git/r/commit/" + sha},
		"onbekend":           {None, "https://git.example.com/o/r", ""},
	} {
		remote, ok := ParseRemote(tc.url)
		if !ok {
			t.Fatalf("%s: ParseRemote(%q) mislukt", name, tc.url)
		}
		if got := CommitURL(tc.kind, remote, sha); got != tc.want {
			t.Errorf("%s: CommitURL = %q; want %q", name, got, tc.want)
		}
	}
}

func TestParseRemoteReplacesSSHAliases(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]string{
		"git@ssh.bitbucket.org:team/app.git":              "bitbucket.org",
		"ssh://git@altssh.bitbucket.org:443/team/app.git": "bitbucket.org",
		"ssh://git@SSH.GitHub.com:443/o/r.git":            "github.com",
		"ssh://git@altssh.gitlab.com:443/g/r.git":         "gitlab.com",
		"git@ssh.example.com:o/r.git":                     "ssh.example.com",
	} {
		remote, ok := ParseRemote(raw)
		if !ok || remote.Host != want || remote.WebURL() != "https://"+want {
			t.Errorf("ParseRemote(%q) = %+v, %v; want host %q", raw, remote, ok, want)
		}
	}
}
