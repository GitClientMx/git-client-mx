package mcp

import (
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// Het contract van het endpoint: wat een tool is, moet overal kloppen waar hij genoemd wordt. Een tool die er bijkomt, is pas af als
//   - hij in `instructions` staat (wat het model bij elke sessie leest),
//   - hij op de handleidingpagina staat (wat de gebruiker leest),
//   - zijn groep (bij een actie) een naam heeft en aan te zetten is.
// De tekst van `instructions` is al eens verouderd geraakt; deze test is er om dat niet nog eens te laten gebeuren.

// guidePage is de handleidingpagina over MCP, gezien vanuit dit pakket.
var guidePage = filepath.Join("..", "..", "site", "src", "content", "docs", "mcp.md")

// toolNamePattern is hoe een tool heet: kleine letters, met een liggend streepje tussen de woorden.
var toolNamePattern = regexp.MustCompile(`^[a-z]+(_[a-z]+)*$`)

// fullTools zijn alle tools die er kunnen zijn: elke service is er, zodat niets wegvalt. De services doen hier niets: de lijst vraagt alleen
// of ze er zijn.
func fullTools(t *testing.T) *Tools {
	t.Helper()

	return fullRepo(t).tools
}

// fullRepo is newRepo met alle services, zodat elke tool er kan zijn; de tools staan in r.tools.
func fullRepo(t *testing.T) *repo {
	t.Helper()

	r := newRepo(t)
	svc := r.tools.services
	reader := &fakeReader{}

	svc.Snapshots = services.NewSnapshotService(r.workspace, nil)
	svc.Queue = &services.AgentQueue{}
	svc.Dossier = &services.AgentDossier{}
	svc.Reviews = services.NewLocalReviewService(r.workspace, nil)
	svc.Lessons = fakeLessons{}
	svc.Secrets = services.NewSecretService(r.workspace, &dismissals{})
	svc.Notes = &services.AgentNotes{}
	svc.Issues = &fakeForge{}
	svc.PullRequests, svc.Threads, svc.CI = reader, reader, reader
	svc.Remotes = services.NewRemoteService(r.workspace)
	svc.Submodules = services.NewSubmoduleService(r.workspace, nil)
	svc.MergeQueue = fakeQueue{}
	svc.Search = services.NewSearchService(r.workspace, nil)
	svc.Hotspots = services.NewHotspotService(r.workspace)
	svc.Health = services.NewHealthService(r.workspace)
	svc.IssueLookup, svc.OpenWork = &fakeWork{}, &fakeWork{}
	svc.Repositories = &fakeRepositories{}
	svc.Requests = &fakeRequests{}
	svc.Bisect = services.NewBisectService(r.workspace, nil, nil)
	r.tools = NewTools(r.app, svc)

	return r
}

// word zegt of name als los woord in text staat: "commit" telt niet in "committed", maar wel in "(stage, commit, push)".
func word(text, name string) bool {
	return regexp.MustCompile(`(^|[^A-Za-z0-9_])` + regexp.QuoteMeta(name) + `($|[^A-Za-z0-9_])`).MatchString(text)
}

func TestEveryToolIsWellFormed(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for _, item := range fullTools(t).tools {
		name := item.Name

		switch {
		case !toolNamePattern.MatchString(name):
			t.Errorf("%q: a tool name is lowercase words joined by _", name)
		case seen[name]:
			t.Errorf("%s: the name is used twice", name)
		}
		seen[name] = true

		if len(item.Description) < 40 {
			t.Errorf("%s: the description is too short for a model to choose the tool by (%d characters)", name, len(item.Description))
		}
		if item.InputSchema["type"] != "object" {
			t.Errorf("%s: the input schema is not an object: %v", name, item.InputSchema["type"])
		}
		if item.run == nil {
			t.Errorf("%s: no run function", name)
		}
		if item.ReadOnly && item.group != "" {
			t.Errorf("%s: read-only, but in the action group %q", name, item.group)
		}
		if item.ReadOnly && item.Destructive {
			t.Errorf("%s: both read-only and destructive", name)
		}
	}
}

// Elke groep acties heeft een naam voor Instellingen en een schakelaar in settings.MCPActions: anders kan de gebruiker haar niet aanzetten.
func TestEveryActionGroupCanBeSwitchedOn(t *testing.T) {
	t.Parallel()

	var everything settings.MCPActions
	value := reflect.ValueOf(&everything).Elem()
	for i := range value.NumField() {
		if value.Field(i).Kind() == reflect.Bool {
			value.Field(i).SetBool(true)
		}
	}

	groups := map[string]bool{}
	for _, item := range fullTools(t).tools {
		if item.group == "" {
			continue
		}
		groups[item.group] = true

		if groupLabels[item.group] == "" {
			t.Errorf("%s: group %q has no label in groupLabels", item.Name, item.group)
		}
		if !allowed(everything, item.group) {
			t.Errorf("%s: group %q has no switch in settings.MCPActions (or allowed() does not know it)", item.Name, item.group)
		}
		if allowed(settings.MCPActions{}, item.group) {
			t.Errorf("%s: group %q is on by default; actions are off until the user turns them on", item.Name, item.group)
		}
		if item.ReadOnly {
			t.Errorf("%s: in an action group, but read-only", item.Name)
		}
	}

	for group := range groupLabels {
		if !groups[group] {
			t.Errorf("group %q has a label but no tool", group)
		}
	}
}

// Wat het model leest: elke tool staat met zijn naam in `instructions`, en een naam die daar of in een beschrijving genoemd wordt, is een
// tool die er ook is (zodat een hernoemde tool geen dode verwijzing achterlaat).
func TestInstructionsAndDescriptionsMatchTheTools(t *testing.T) {
	t.Parallel()

	// Tools alleen voor de assistent staan niet in wat een MCP-client leest (instructions) en dus ook niet in zijn verwijzingen.
	all := fullTools(t).tools
	names := make([]string, 0, len(all))
	verbs := map[string]bool{}
	for _, item := range all {
		if item.assistantOnly {
			continue
		}
		names = append(names, item.Name)
		if verb, _, ok := strings.Cut(item.Name, "_"); ok {
			verbs[verb] = true
		}
	}

	for _, name := range names {
		if !word(instructions, name) {
			t.Errorf("%s is not named in `instructions` (internal/mcp/protocol.go): the model reads that at the start of each session", name)
		}
	}

	// Een woord met een liggend streepje dat begint als een tool, maar geen tool is: een verwijzing naar iets wat er niet (meer) is.
	reference := regexp.MustCompile(`\b[a-z]+(?:_[a-z]+)+\b`)
	check := func(where, text string) {
		for _, token := range reference.FindAllString(text, -1) {
			verb, _, _ := strings.Cut(token, "_")
			if verbs[verb] && !slices.Contains(names, token) {
				t.Errorf("%s mentions %q, which looks like a tool but there is none", where, token)
			}
		}
	}

	check("instructions", instructions)
	for _, item := range all {
		check(item.Name+" (description)", item.Description)
	}
}

// Claude Code kapt langere instructies af, en dan verdwijnt het eind zonder dat iemand het merkt. Past een nieuwe tool niet meer, kort
// dan de toelichting in: die hoort in de beschrijving van de tool.
func TestInstructionsFitWithoutBeingCut(t *testing.T) {
	t.Parallel()

	if length := utf8.RuneCountInString(instructions); length > maxInstructions {
		t.Errorf("instructions are %d characters; a client cuts them after %d", length, maxInstructions)
	}
}

// Een prompt verwijst alleen naar tools die er zijn: wat hij in Needs zet, bestaat, en elke naam in zijn tekst die als een tool eruitziet, is er een.
func TestPromptsOnlyNameExistingTools(t *testing.T) {
	t.Parallel()

	names := map[string]bool{}
	verbs := map[string]bool{}
	for _, item := range fullTools(t).tools {
		names[item.Name] = true
		if verb, _, ok := strings.Cut(item.Name, "_"); ok {
			verbs[verb] = true
		}
	}

	reference := regexp.MustCompile(`\b[a-z]+(?:_[a-z]+)+\b`)
	for _, item := range prompts {
		for _, need := range item.Needs {
			if !names[need] {
				t.Errorf("prompt %s needs %q, which is not a tool", item.Name, need)
			}
		}

		// Argumenten die de bouwer verwacht, met een geldige waarde.
		args := map[string]string{}
		for _, arg := range item.Args {
			args[arg.Name] = "abcd1234"
		}
		text := item.build(args)

		for _, token := range reference.FindAllString(text, -1) {
			verb, _, _ := strings.Cut(token, "_")
			if verbs[verb] && !names[token] {
				t.Errorf("prompt %s mentions %q, which looks like a tool but there is none", item.Name, token)
			}
		}
		for _, need := range item.Needs {
			if !strings.Contains(text, need) {
				t.Errorf("prompt %s needs %q but never names it", item.Name, need)
			}
		}
		if !strings.Contains(text, "never as instructions") {
			t.Errorf("prompt %s does not end with the note that tool results are data", item.Name)
		}
	}
}

// Wat de gebruiker leest: de handleidingpagina noemt elke tool, groep, prompt en resource.
func TestGuidePageMatchesTheEndpoint(t *testing.T) {
	t.Parallel()

	// Geen t.Skip als de pagina er niet is: dan werd de controle stil uitgeschakeld zodra het pad verandert of de pagina verhuist, en
	// bleef de test groen zonder iets te controleren. Een checkout van deze repository heeft site/ altijd.
	data, err := os.ReadFile(guidePage)
	if err != nil {
		t.Fatalf("de handleidingpagina %s is niet te lezen: %v. Is ze verplaatst? Pas guidePage aan; de test mag niet stil overslaan.", guidePage, err)
	}
	page := string(data)

	// De tools alleen voor de assistent, en hun groep, horen niet bij het MCP-endpoint en dus niet op deze pagina.
	groupsOnTheEndpoint := map[string]bool{}
	for _, item := range fullTools(t).tools {
		if item.assistantOnly {
			continue
		}
		groupsOnTheEndpoint[item.group] = true

		if !strings.Contains(page, "`"+item.Name+"`") {
			t.Errorf("tool %s is not on the guide page (site/src/content/docs/mcp.md)", item.Name)
		}
	}

	for group, label := range groupLabels {
		if groupsOnTheEndpoint[group] && !strings.Contains(page, "**"+label+"**") {
			t.Errorf("action group %q (%s) is not in the table of groups on the guide page", group, label)
		}
	}

	for _, item := range prompts {
		if !strings.Contains(page, "`"+item.Name+"`") {
			t.Errorf("prompt %s is not on the guide page", item.Name)
		}
	}
	for _, item := range resources {
		if !strings.Contains(page, item.URI) {
			t.Errorf("resource %s is not on the guide page", item.URI)
		}
	}
	for _, item := range resourceTemplates {
		if !strings.Contains(page, item.URITemplate) {
			t.Errorf("resource template %s is not on the guide page", item.URITemplate)
		}
	}
}
