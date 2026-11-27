package services

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// De livetest voor het afhandelen van pull requests (H1) tegen een echte forge, met een token van de gebruiker. Hij staat uit
// zonder de variabelen hieronder; het token komt uit de omgeving, staat nooit in de repository en nooit in een log.
//
//	GCMX_LIVE_FORGE=1
//	GCMX_LIVE_FORGE_REMOTE=https://codeberg.org/eigenaar/testrepo.git    een repository waar je mag schrijven
//	GCMX_LIVE_FORGE_BRANCH=feature/x                                      een branch met een OPEN pull request
//	GCMX_LIVE_FORGE_TOKEN=...                                             een token met schrijfrecht op die repository
//
// Standaard leest de test alleen: de stand van de request, hoe de forge laat mergen, wat het token mag en de gesprekken. Met
//
//	GCMX_LIVE_FORGE_WRITE=1       zet de test een reactie onder de request en antwoordt erop (zichtbaar op de forge)
//	GCMX_LIVE_FORGE_REVIEW=1      probeert Approve en Request changes te geven (op je eigen request weigert de forge dat: dat is de
//	                              weigering die de app moet tonen, en de test toont die tekst)
//
// De test merget nooit: dat laat zich niet terugdraaien. Het mergen bewijs je met de hand op een wegwerprequest, met Merge… in de app.
//
//	GCMX_LIVE_FORGE=1 GCMX_LIVE_FORGE_REMOTE=... GCMX_LIVE_FORGE_BRANCH=... GCMX_LIVE_FORGE_TOKEN=... go test ./internal/services -run TestLiveForgeRequestActions -v
func TestLiveForgeRequestActions(t *testing.T) {
	remote, branch, token := os.Getenv("GCMX_LIVE_FORGE_REMOTE"), os.Getenv("GCMX_LIVE_FORGE_BRANCH"), os.Getenv("GCMX_LIVE_FORGE_TOKEN")
	if os.Getenv("GCMX_LIVE_FORGE") != "1" || remote == "" || branch == "" || token == "" {
		t.Skip("zet GCMX_LIVE_FORGE=1, GCMX_LIVE_FORGE_REMOTE, GCMX_LIVE_FORGE_BRANCH en GCMX_LIVE_FORGE_TOKEN voor een echte forge")
	}
	if !strings.HasPrefix(remote, "https://") {
		t.Fatal("GCMX_LIVE_FORGE_REMOTE is een https-adres")
	}

	e, _ := forgeRepo(t, remote)
	service := NewForgeService(e.workspace, ForgeOptions{
		Memory:    &forgeMemory{},
		UserAgent: "git-client-mx-test",
		Token:     func(context.Context, string) (string, error) { return token, nil },
	})

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	abilities, err := service.RequestAbilities(ctx, e.root)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("abilities: supported=%v token=%v merge=%v comment=%v approve=%v changes=%v line=%v limits=%v where=%s",
		abilities.Supported, abilities.HasToken, abilities.Merge, abilities.Comment, abilities.Approve, abilities.RequestChanges, abilities.LineComment, abilities.Limits, abilities.Where)
	if !abilities.Supported || !abilities.HasToken {
		t.Fatalf("de forge is niet herkend of het token komt niet aan: %+v", abilities)
	}

	info, err := service.PullRequestStatus(ctx, e.root, branch)
	if err != nil {
		t.Fatalf("PullRequestStatus: %v", err)
	}
	if !info.Found || info.State != "open" {
		t.Fatalf("geen open request voor %q: %+v", branch, info)
	}
	t.Logf("request #%d %q state=%s mergeable=%q ci=%q tip=%.7s", info.Number, info.Title, info.State, info.Mergeable, info.CI, info.HeadSHA)

	options, err := service.MergeOptions(ctx, e.root)
	if err != nil {
		t.Fatalf("MergeOptions: %v", err)
	}
	var methods []string
	for _, method := range options.Methods {
		methods = append(methods, method.ID)
	}
	t.Logf("merge-manieren die de forge toestaat: %v (voorkeur %q) note=%q", methods, options.Default, options.Note)
	if len(methods) == 0 {
		t.Error("de forge staat geen enkele manier van mergen toe, of de app leest ze niet")
	}

	threads, err := service.requestThreads(ctx, e.root, branch)
	if err != nil {
		t.Fatalf("gesprekken: %v", err)
	}
	t.Logf("gesprekken: %d", len(threads.Threads))

	if os.Getenv("GCMX_LIVE_FORGE_WRITE") == "1" {
		stamp := fmt.Sprintf("git-client-mx livetest %s", time.Now().Format(time.RFC3339))

		comment, err := service.CommentOnRequest(ctx, e.root, info.Number, stamp+": comment")
		if err != nil {
			t.Fatalf("CommentOnRequest: %v (%s)", err, detailOf(err))
		}
		t.Logf("reactie geplaatst: id=%s url=%s", comment.ID, comment.URL)

		// Het antwoord op een gesprek onder de request is een nieuwe reactie; het gesprek heet "c" + id, zoals ReadThreads het geeft.
		reply, err := service.ReplyToThread(ctx, e.root, info.Number, "c"+comment.ID, stamp+": reply")
		if err != nil {
			t.Fatalf("ReplyToThread: %v (%s)", err, detailOf(err))
		}
		t.Logf("antwoord geplaatst: id=%s", reply.ID)
	}

	if os.Getenv("GCMX_LIVE_FORGE_REVIEW") == "1" {
		for _, verdict := range []string{"approve", "changes"} {
			_, err := service.ReviewRequest(ctx, e.root, info.Number, verdict, "git-client-mx livetest", info.HeadSHA)
			// Een weigering is hier een goede uitkomst: de test laat zien wat de gebruiker te lezen krijgt.
			t.Logf("oordeel %s: err=%v detail=%q", verdict, err, detailOf(err))
		}
	}
}
