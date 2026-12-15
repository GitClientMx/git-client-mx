package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestParseProgress(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in   string
		want Progress
	}{
		{"Receiving objects:  45% (450/1000), 1.20 MiB | 2.00 MiB/s", Progress{Phase: "Receiving objects", Percent: 45, Text: "Receiving objects:  45% (450/1000), 1.20 MiB | 2.00 MiB/s"}},
		{"remote: Counting objects: 100% (12/12), done.", Progress{Phase: "Counting objects", Percent: 100, Text: "Counting objects: 100% (12/12), done."}},
		{"From ../remote", Progress{Percent: -1, Text: "From ../remote"}},
	}
	for _, tt := range tests {
		if got := ParseProgress(tt.in); got != tt.want {
			t.Errorf("ParseProgress(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
}

func TestScanLinesOrCarriageReturns(t *testing.T) {
	t.Parallel()

	data := []byte("a: 1%\ra: 50%\ra: 100%, done.\nklaar")
	var lines []string
	for len(data) > 0 {
		advance, token, _ := scanLinesOrCarriageReturns(data, true)
		lines = append(lines, string(token))
		data = data[advance:]
	}
	if len(lines) != 4 || lines[1] != "a: 50%" || lines[3] != "klaar" {
		t.Errorf("regels = %q", lines)
	}
}

func TestStripCredentials(t *testing.T) {
	t.Parallel()

	tests := []struct{ in, want string }{
		{"https://github.com/team/repo.git", "https://github.com/team/repo.git"},
		{"https://jan:geheim@github.com/team/repo.git", "https://github.com/team/repo.git"},
		{"https://ghp_token@github.com/team/repo.git", "https://github.com/team/repo.git"},
		{"ssh://git@github.com/team/repo.git", "ssh://git@github.com/team/repo.git"},
		{"ssh://git:geheim@github.com/team/repo.git", "ssh://git@github.com/team/repo.git"},
		{"git@github.com:team/repo.git", "git@github.com:team/repo.git"},
		{"../remote.git", "../remote.git"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := StripCredentials(tt.in); got != tt.want {
			t.Errorf("StripCredentials(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestRemoteURL(t *testing.T) {
	t.Parallel()

	work, _ := remoteSetup(t)
	r := NewRunner()
	ctx := context.Background()

	// De upstream van main is origin.
	got, err := r.RemoteURL(ctx, work)
	if err != nil || got == "" {
		t.Fatalf("RemoteURL() = %q, %v", got, err)
	}

	// Een token in het adres komt er niet uit.
	git(t, work, "remote", "set-url", "origin", "https://jan:geheim@example.invalid/team/repo.git")
	got, err = r.RemoteURL(ctx, work)
	if err != nil || got != "https://example.invalid/team/repo.git" {
		t.Errorf("RemoteURL() met token = %q, %v", got, err)
	}

	// Zonder remotes is er niets te tonen, en dat is geen fout.
	git(t, work, "remote", "remove", "origin")
	got, err = r.RemoteURL(ctx, work)
	if err != nil || got != "" {
		t.Errorf("RemoteURL() zonder remote = %q, %v", got, err)
	}
}

func TestFetchAndAheadBehind(t *testing.T) {
	t.Parallel()

	work, other := remoteSetup(t)
	r := NewRunner()
	ctx := context.Background()
	commit(t, other, "b.txt", "b\n")
	git(t, other, "push", "--quiet")

	var progress []Progress
	if err := r.Fetch(ctx, work, func(p Progress) { progress = append(progress, p) }); err != nil {
		t.Fatal(err)
	}

	upstream, remote, err := r.Upstream(ctx, work)
	if err != nil || upstream != "origin/main" || remote != "origin" {
		t.Fatalf("Upstream() = %q, %q, %v", upstream, remote, err)
	}
	ahead, behind, err := r.AheadBehind(ctx, work, upstream)
	if err != nil || ahead != 0 || behind != 1 {
		t.Errorf("AheadBehind() = %d, %d, %v", ahead, behind, err)
	}

	if err := r.FastForward(ctx, work, upstream); err != nil {
		t.Fatal(err)
	}
	if ahead, behind, _ := r.AheadBehind(ctx, work, upstream); ahead != 0 || behind != 0 {
		t.Errorf("na fast-forward: %d, %d", ahead, behind)
	}
}

func TestMergeAndRebaseDivergedBranch(t *testing.T) {
	t.Parallel()

	for _, rebase := range []bool{false, true} {
		work, other := remoteSetup(t)
		r := NewRunner()
		ctx := context.Background()
		commit(t, other, "b.txt", "b\n")
		git(t, other, "push", "--quiet")
		commit(t, work, "c.txt", "c\n")
		if err := r.FetchRemote(ctx, work, "origin", nil); err != nil {
			t.Fatal(err)
		}

		if rebase {
			err := r.Rebase(ctx, work, "origin/main")
			if err != nil {
				t.Fatal(err)
			}
		} else if err := r.Merge(ctx, work, "origin/main", false); err != nil {
			t.Fatal(err)
		}

		ahead, behind, _ := r.AheadBehind(ctx, work, "origin/main")
		// Na rebase staat c bovenop b (1 voor); na merge c plus de merge-commit (2 voor).
		want := 2
		if rebase {
			want = 1
		}
		if ahead != want || behind != 0 {
			t.Errorf("rebase=%v: ahead %d, behind %d", rebase, ahead, behind)
		}
	}
}

func TestPushRejectedAndSetUpstream(t *testing.T) {
	t.Parallel()

	work, other := remoteSetup(t)
	r := NewRunner()
	ctx := context.Background()

	commit(t, other, "b.txt", "b\n")
	git(t, other, "push", "--quiet")
	commit(t, work, "c.txt", "c\n")

	if err := r.Push(ctx, work, "", false, nil); !errors.Is(err, ErrPushRejected) {
		t.Errorf("Push() = %v, want ErrPushRejected", err)
	}

	git(t, work, "switch", "--quiet", "--create", "nieuw")
	if _, _, err := r.Upstream(ctx, work); !errors.Is(err, ErrNoUpstream) {
		t.Errorf("Upstream() zonder upstream = %v", err)
	}
	if err := r.Push(ctx, work, "origin", true, nil); err != nil {
		t.Fatal(err)
	}
	if upstream, _, err := r.Upstream(ctx, work); err != nil || upstream != "origin/nieuw" {
		t.Errorf("Upstream() na push = %q, %v", upstream, err)
	}
}

func TestPullRebaseConfig(t *testing.T) {
	dir := newRepo(t)
	r := NewRunner()
	ctx := context.Background()

	if value, err := r.PullRebase(ctx, dir); err != nil || value != "" {
		t.Errorf("niet ingesteld: %q, %v", value, err)
	}

	// De standaard van de Git for Windows-installer in de systeemconfig telt niet als keuze.
	system := filepath.Join(t.TempDir(), "system-gitconfig")
	if err := os.WriteFile(system, []byte("[pull]\n\trebase = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_NOSYSTEM", "")
	t.Setenv("GIT_CONFIG_SYSTEM", system)
	if value, err := r.PullRebase(ctx, dir); err != nil || value != "" {
		t.Errorf("alleen systeemconfig: %q, %v", value, err)
	}
	if err := r.SetPullRebase(ctx, dir, true); err != nil {
		t.Fatal(err)
	}
	if value, _ := r.PullRebase(ctx, dir); value != "true" {
		t.Errorf("na instellen: %q", value)
	}
}

func TestRemotes(t *testing.T) {
	t.Parallel()

	work, _ := remoteSetup(t)

	remotes, err := NewRunner().Remotes(context.Background(), work)
	if err != nil || len(remotes) != 1 || remotes[0] != "origin" {
		t.Errorf("Remotes() = %v, %v", remotes, err)
	}
}

func TestExtraEnvReachesGit(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()
	r.SetExtraEnv([]string{"GIT_AUTHOR_NAME=Uit De Omgeving"})

	write(t, dir, "a.txt", "a\n")
	if err := r.Stage(context.Background(), dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Commit(context.Background(), dir, "x", false); err != nil {
		t.Fatal(err)
	}
	if author := trim(git(t, dir, "log", "-1", "--format=%an")); author != "Uit De Omgeving" {
		t.Errorf("auteur = %q", author)
	}
}

// Een remote.<x>.push of push.followTags in de config van de repository mag een gewone push niet laten versturen wat de gebruiker
// niet zag: alleen de huidige branch gaat naar zijn upstream.
func TestPushSendsOnlyTheCurrentBranchWhateverTheConfigSays(t *testing.T) {
	t.Parallel()

	work, _ := remoteSetup(t)
	r := NewRunner()
	ctx := context.Background()

	git(t, work, "branch", "ander")
	git(t, work, "tag", "etiket")
	git(t, work, "config", "remote.origin.push", "+refs/heads/*:refs/heads/*")
	git(t, work, "config", "push.followTags", "true")
	commit(t, work, "c.txt", "c\n")

	if err := r.Push(ctx, work, "", false, nil); err != nil {
		t.Fatal(err)
	}

	remote := trim(git(t, work, "config", "remote.origin.url"))
	if heads := string(git(t, remote, "for-each-ref", "refs/heads/ander", "refs/tags/etiket")); strings.TrimSpace(heads) != "" {
		t.Errorf("de push stuurde meer dan de huidige branch: %q", heads)
	}
	if got := trim(git(t, remote, "rev-parse", "main")); got != trim(git(t, work, "rev-parse", "main")) {
		t.Errorf("main op de remote = %s, de push kwam niet aan", got)
	}
}

func TestChangedFilesNamesBothSidesOfARename(t *testing.T) {
	t.Parallel()

	dir := newRepo(t)
	r := NewRunner()
	base := commit(t, dir, "a.txt", "een\ntwee\ndrie\nvier\n")
	git(t, dir, "mv", "a.txt", "b.txt")
	git(t, dir, "commit", "--quiet", "--no-gpg-sign", "-m", "hernoem")

	files, err := r.ChangedFiles(context.Background(), dir, base, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(files, "a.txt") || !slices.Contains(files, "b.txt") {
		t.Errorf("ChangedFiles = %v, want a.txt and b.txt", files)
	}
}
