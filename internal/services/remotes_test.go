package services

import (
	"context"
	"strings"
	"testing"
)

func TestRemoteServiceManagesTheRemotesOfARepository(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewRemoteService(e.workspace)
	ctx := context.Background()

	list, err := service.List(ctx, e.root)
	if err != nil || len(list) != 0 {
		t.Fatalf("List of a fresh repository = %+v, %v", list, err)
	}

	if _, err := service.Add(ctx, e.root, "origin", "https://codeberg.org/me/app.git"); err != nil {
		t.Fatal(err)
	}
	list, err = service.Add(ctx, e.root, "upstream", "https://github.com/org/app.git")
	if err != nil || len(list) != 2 || list[0].Name != "origin" || list[1].Name != "upstream" {
		t.Fatalf("Add = %+v, %v (the new list comes back, on name)", list, err)
	}

	list, err = service.SetURL(ctx, e.root, "upstream", "git@github.com:org/app.git")
	if err != nil || list[1].URL != "git@github.com:org/app.git" {
		t.Fatalf("SetURL = %+v, %v", list, err)
	}
	list, err = service.Rename(ctx, e.root, "upstream", "org")
	if err != nil || list[0].Name != "org" {
		t.Fatalf("Rename = %+v, %v", list, err)
	}
	list, err = service.Remove(ctx, e.root, "org")
	if err != nil || len(list) != 1 || list[0].Name != "origin" {
		t.Fatalf("Remove = %+v, %v", list, err)
	}
}

func TestRemoteServiceRefusesWhatIsNotSafe(t *testing.T) {
	t.Parallel()

	e := openRepo(t)
	service := NewRemoteService(e.workspace)
	ctx := context.Background()

	if _, err := service.Add(ctx, e.root, "origin", "https://codeberg.org/me/app.git"); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name, address string
	}{
		{"--upload-pack=x", "https://example.com/x.git"},
		{"a b", "https://example.com/x.git"},
		{"fork", "ext::sh -c id"},
		{"fork", "-oProxyCommand=x"},
		{"fork", "https://me:secret@example.com/x.git"},
	} {
		_, err := service.Add(ctx, e.root, test.name, test.address)
		assertCode(t, err, CodeInvalidArgument)
	}

	// Een wachtwoord in het adres wordt niet herhaald in de melding.
	_, err := service.Add(ctx, e.root, "fork", "https://me:secret@example.com/x.git")
	if err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("error = %v, must not repeat the password", err)
	}

	_, err = service.Add(ctx, e.root, "origin", "https://example.com/other.git")
	assertCode(t, err, CodeInvalidArgument)
	_, err = service.Remove(ctx, e.root, "gone")
	assertCode(t, err, CodeNotFound)
	_, err = service.SetURL(ctx, e.root, "gone", "https://example.com/x.git")
	assertCode(t, err, CodeNotFound)

	list, err := service.List(ctx, e.root)
	if err != nil || len(list) != 1 || list[0].URL != "https://codeberg.org/me/app.git" {
		t.Errorf("List after the refusals = %+v, %v, want origin untouched", list, err)
	}
}
