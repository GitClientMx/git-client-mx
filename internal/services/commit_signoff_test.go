package services

import (
	"context"
	"strings"
	"testing"
)

func TestCommitSignedOff(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	ctx := context.Background()
	service := NewCommitService(e.workspace)
	e.write("a.txt", "een\n")
	e.git("add", "a.txt")

	if _, err := service.CommitSignedOff(ctx, e.root, "Eerste", false, false, []CoAuthor{{Name: "Mede", Email: "mede@example.com"}}); err != nil {
		t.Fatal(err)
	}

	message := func() string {
		t.Helper()

		out, err := e.workspace.git.Read(ctx, e.root, "log", "-1", "--format=%B%x00%cn <%ce>")
		if err != nil {
			t.Fatal(err)
		}
		body, committer, _ := strings.Cut(strings.TrimSpace(string(out)), "\x00")
		if want := "Signed-off-by: " + committer; strings.Count(body, want) != 1 {
			t.Errorf("bericht = %q, want one line %q", body, want)
		}

		return body
	}
	if body := message(); !strings.Contains(body, "Co-authored-by: Mede <mede@example.com>") {
		t.Errorf("de mede-auteur ontbreekt: %q", body)
	}

	// Opnieuw bij een amend: dezelfde regel komt er niet dubbel bij.
	if _, err := service.CommitSignedOff(ctx, e.root, message(), true, false, nil); err != nil {
		t.Fatal(err)
	}
	message()
}
