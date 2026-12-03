package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"git-client-mx/internal/git"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
)

// bisectActionRepo is bisectRepo met de groep Bisect aan en een gebruiker die elke vraag goedkeurt.
func bisectActionRepo(t *testing.T) (*repo, *services.BisectService, []string) {
	t.Helper()

	r, service, hashes := bisectRepo(t)
	r.app.actions = settings.MCPActions{Bisect: true}
	r.app.approve = true

	return r, service, hashes
}

// commandedBisect is de echte BisectService met een testcommando dat hij meldt, en een Run die niets uitvoert maar onthoudt dat hij werd aangeroepen: het
// testcommando draait niet in deze tests (de service test dat zelf), alleen wat de tool ervoor en erna doet. Log is te vervangen.
type commandedBisect struct {
	*services.BisectService
	command string
	ran     int
	running bool
	log     string
}

func (c *commandedBisect) State(ctx context.Context, root string) (services.BisectState, error) {
	state, err := c.BisectService.State(ctx, root)
	state.TestCommand = c.command
	if c.running {
		state.Run = &services.BisectRun{Running: true}
	}

	return state, err
}

func (c *commandedBisect) Run(context.Context, string) error {
	c.ran++

	return nil
}

func (c *commandedBisect) Log(ctx context.Context, root string) (string, error) {
	if c.log != "" {
		return c.log, nil
	}

	return c.BisectService.Log(ctx, root)
}

func (r *repo) useBisect(actor BisectReader) {
	r.t.Helper()

	svc := r.tools.services
	svc.Bisect = actor
	r.tools = NewTools(r.app, svc)
}

// newest is de nieuwste commit van bisectRepo: de laatste van de lijst, de oudste eerst.
func newest(hashes []string) string {
	return hashes[len(hashes)-1]
}

// De acties zijn er alleen met een service die ze kan, en get_bisect blijft er ook met een lezer alleen.
func TestBisectActionsNeedAServiceThatCanAct(t *testing.T) {
	t.Parallel()

	r, _, _ := bisectActionRepo(t)
	for _, name := range []string{"get_bisect", "get_bisect_log", "bisect_start", "bisect_mark", "bisect_run", "bisect_stop"} {
		if !r.tools.Has(name) {
			t.Errorf("%s ontbreekt met een BisectService", name)
		}
	}

	r.useBisect(readOnlyBisect{})
	if !r.tools.Has("get_bisect") {
		t.Error("get_bisect hoort er ook met een lezer alleen te zijn")
	}
	for _, name := range []string{"get_bisect_log", "bisect_start", "bisect_mark", "bisect_run", "bisect_stop"} {
		if r.tools.Has(name) {
			t.Errorf("%s hoort er met een lezer alleen niet te zijn", name)
		}
	}
}

type readOnlyBisect struct{}

func (readOnlyBisect) State(context.Context, string) (services.BisectState, error) {
	return services.BisectState{}, nil
}

// De hele gang: starten met een slechte en een goede commit, elk oordeel op de commit die wacht, tot de eerste foute gevonden is, en stoppen.
func TestBisectActionsRunABisectFromStartToStop(t *testing.T) {
	t.Parallel()

	r, _, hashes := bisectActionRepo(t)
	// De eerste foute commit is de derde van de lijst (c3): de twee ervoor zijn goed, de rest fout.
	firstBad := 2

	text := r.ok("bisect_start", fmt.Sprintf(`{"bad":%q,"good":%q}`, newest(hashes), hashes[0]))
	if !strings.Contains(text, "Bisect started.") || !strings.Contains(text, "Phase testing") {
		t.Errorf("bisect_start = %q", text)
	}

	asked := r.app.asked[0]
	details := strings.Join(asked.Details, "\n")
	if asked.Tool != "bisect_start" || asked.Danger || !strings.Contains(asked.Title, "Start a bisect") || !strings.Contains(details, "Add c6.txt") ||
		!strings.Contains(details, "Bad (the problem shows)") || !strings.Contains(details, "Good (it was fine)") ||
		!strings.Contains(details, "checks out other commits") || !strings.Contains(details, "back to main") {
		t.Errorf("de vraag = %+v\n%s", asked, details)
	}

	for steps := 0; ; steps++ {
		if steps > 6 {
			t.Fatal("de bisect houdt niet op")
		}

		state := r.bisect()
		if state.Phase == "found" {
			if state.FirstBad == nil || state.FirstBad.Hash != hashes[firstBad] {
				t.Fatalf("de eerste foute commit = %+v, want %s", state.FirstBad, hashes[firstBad])
			}

			break
		}
		if state.Phase != "testing" || state.Current == nil {
			t.Fatalf("stand = %+v", state)
		}

		// Het oordeel op de commit die wacht: zonder commit.
		verdict := "good"
		for i, hash := range hashes {
			if hash == state.Current.Hash && i >= firstBad {
				verdict = "bad"
			}
		}
		if text := r.ok("bisect_mark", fmt.Sprintf(`{"verdict":%q}`, verdict)); !strings.Contains(text, "Marked "+git.ShortHash(state.Current.Hash)+" as "+verdict) {
			t.Errorf("bisect_mark = %q", text)
		}
	}

	// Klaar: nog een oordeel kan niet, en de vraag ernaar komt niet.
	askedBefore := len(r.app.asked)
	if text, failed := r.call("bisect_mark", `{"verdict":"good","commit":"`+hashes[1]+`"}`); !failed || !strings.Contains(text, "finished") || !strings.Contains(text, "Add c3.txt") {
		t.Errorf("bisect_mark na de vondst = %v, %q", failed, text)
	}
	if len(r.app.asked) != askedBefore {
		t.Error("de gebruiker kreeg een vraag over een bisect die klaar is")
	}

	// Stoppen kan ook als hij klaar is, en brengt de werkmap terug.
	text = r.ok("bisect_stop", `{}`)
	if !strings.Contains(text, "back on main") {
		t.Errorf("bisect_stop = %q", text)
	}
	if got := r.bisect(); got.Active || got.Phase != "none" {
		t.Errorf("na stoppen = %+v", got)
	}
	if head := r.git("rev-parse", "--abbrev-ref", "HEAD"); head != "main" {
		t.Errorf("HEAD = %q, want main", head)
	}

	// Het logboek is bewaard.
	var log bisectLogResult
	if err := json.Unmarshal([]byte(r.ok("get_bisect_log", `{}`)), &log); err != nil || !strings.Contains(log.Log, "git bisect start") || log.Cut {
		t.Errorf("get_bisect_log = %+v, %v", log, err)
	}
}

// Wat niet kan, wordt geweigerd voordat de gebruiker iets gevraagd wordt.
func TestBisectActionsRefuseBeforeAskingTheUser(t *testing.T) {
	t.Parallel()

	r, service, hashes := bisectActionRepo(t)
	good := fmt.Sprintf(`{"bad":%q,"good":%q}`, newest(hashes), hashes[0])

	for name, test := range map[string]struct{ tool, args, want string }{
		"start zonder commits":          {"bisect_start", `{}`, "Give bad"},
		"start met een optie":           {"bisect_start", `{"bad":"--output=x"}`, "unknown_revision"},
		"start met een onbekende naam":  {"bisect_start", `{"good":"bestaat-niet"}`, "unknown_revision"},
		"mark zonder bisect":            {"bisect_mark", `{"verdict":"bad","commit":"` + hashes[2] + `"}`, "No bisect is running"},
		"mark met een onbekend oordeel": {"bisect_mark", `{"verdict":"misschien"}`, "good, bad or skip"},
		"run zonder bisect":             {"bisect_run", `{}`, "No bisect is running"},
		"stop zonder bisect":            {"bisect_stop", `{}`, "No bisect is running"},
		"onbekend veld":                 {"bisect_start", `{"bad":"HEAD","nope":1}`, "Invalid arguments"},
	} {
		if text, failed := r.call(test.tool, test.args); !failed || !strings.Contains(text, test.want) {
			t.Errorf("%s: %s(%s) = %v, %q; want an error with %q", name, test.tool, test.args, failed, text, test.want)
		}
	}

	// Er loopt een bisect: een tweede begint niet, en een oordeel zonder commit kan niet als er niets wacht.
	if err := service.Start(context.Background(), r.dir, "", hashes[0]); err != nil {
		t.Fatal(err)
	}
	if text, failed := r.call("bisect_start", good); !failed || !strings.Contains(text, "already running") {
		t.Errorf("tweede start = %v, %q", failed, text)
	}
	if text, failed := r.call("bisect_mark", `{"verdict":"bad"}`); !failed || !strings.Contains(text, "no commit waits for a verdict") {
		t.Errorf("mark zonder commit terwijl niets wacht = %v, %q", failed, text)
	}
	if err := service.Stop(context.Background(), r.dir); err != nil {
		t.Fatal(err)
	}

	// Ongecommitte wijzigingen in een gevolgd bestand: een bisect wisselt van commit.
	r.write("c3.txt", "verandert\n")
	if text, failed := r.call("bisect_start", good); !failed || !strings.Contains(text, "uncommitted changes") {
		t.Errorf("start met een vieze werkmap = %v, %q", failed, text)
	}
	// Een niet-gevolgd bestand telt niet mee.
	r.git("checkout", "--", "c3.txt")
	r.write("los.txt", "nieuw\n")
	if _, failed := r.call("bisect_start", good); failed {
		t.Error("een niet-gevolgd bestand hoort een bisect niet tegen te houden")
	}

	if len(r.app.asked) != 1 {
		t.Errorf("de gebruiker kreeg %d vragen; alleen de laatste start hoorde er een te zijn", len(r.app.asked))
	}
}

// Zonder de groep, of met een gebruiker die weigert, gebeurt er niets.
func TestBisectActionsNeedTheGroupAndTheAnswerOfTheUser(t *testing.T) {
	t.Parallel()

	r, _, hashes := bisectActionRepo(t)
	args := fmt.Sprintf(`{"bad":%q,"good":%q}`, newest(hashes), hashes[0])

	r.app.actions = settings.MCPActions{}
	if text, failed := r.call("bisect_start", args); !failed || !strings.Contains(text, "turned off") || !strings.Contains(text, "Bisect") {
		t.Errorf("groep uit = %v, %q", failed, text)
	}
	if len(r.app.asked) != 0 {
		t.Error("de gebruiker kreeg een vraag terwijl de groep uit staat")
	}

	r.app.actions = settings.MCPActions{Bisect: true}
	r.app.approve = false
	if text, failed := r.call("bisect_start", args); !failed || !strings.Contains(text, "refused") {
		t.Errorf("geweigerd = %v, %q", failed, text)
	}
	if got := r.bisect(); got.Active {
		t.Errorf("er begon toch een bisect: %+v", got)
	}
	if head := r.git("rev-parse", "HEAD"); head != newest(hashes) {
		t.Errorf("de werkmap is van commit gewisseld: %s", head)
	}
}

// Verschuift er iets terwijl de gebruiker nadenkt, dan gebeurt er niets.
func TestBisectActionsStopWhenTheStateChangesWhileAsking(t *testing.T) {
	t.Parallel()

	t.Run("een branch verschuift voor een start", func(t *testing.T) {
		t.Parallel()

		r, _, hashes := bisectActionRepo(t)
		r.git("branch", "kandidaat", hashes[3])
		r.app.onConfirm = func() { r.git("branch", "-f", "kandidaat", hashes[2]) }

		text, failed := r.call("bisect_start", fmt.Sprintf(`{"bad":"kandidaat","good":%q}`, hashes[0]))
		if !failed || !strings.Contains(text, "changed while the user was being asked") {
			t.Errorf("bisect_start = %v, %q", failed, text)
		}
		if got := r.bisect(); got.Active {
			t.Errorf("er begon toch een bisect: %+v", got)
		}
	})

	t.Run("de gebruiker markeert zelf in de app", func(t *testing.T) {
		t.Parallel()

		r, service, hashes := bisectActionRepo(t)
		if err := service.Start(context.Background(), r.dir, newest(hashes), hashes[0]); err != nil {
			t.Fatal(err)
		}
		current := r.bisect().Current.Hash

		r.app.onConfirm = func() {
			if err := service.Mark(context.Background(), r.dir, services.BisectGood, current); err != nil {
				t.Error(err)
			}
		}
		text, failed := r.call("bisect_mark", `{"verdict":"bad"}`)
		if !failed || !strings.Contains(text, "bisect changed while the user was being asked") {
			t.Errorf("bisect_mark = %v, %q", failed, text)
		}
		if got := r.bisect(); len(got.Good) != 2 || got.Bad != newest(hashes) {
			t.Errorf("het oordeel van de gebruiker is overschreven: %+v", got)
		}
	})

	t.Run("de gebruiker stopt zelf voor bisect_stop", func(t *testing.T) {
		t.Parallel()

		r, service, hashes := bisectActionRepo(t)
		if err := service.Start(context.Background(), r.dir, newest(hashes), hashes[0]); err != nil {
			t.Fatal(err)
		}

		r.app.onConfirm = func() {
			if err := service.Stop(context.Background(), r.dir); err != nil {
				t.Error(err)
			}
		}
		if text, failed := r.call("bisect_stop", `{}`); !failed || !strings.Contains(text, "changed while the user was being asked") {
			t.Errorf("bisect_stop = %v, %q", failed, text)
		}
	})
}

// bisect_run draait code van oude commits: de vraag is gevaarlijk en toont het testcommando aan de gebruiker, het model krijgt het niet terug.
func TestBisectRunAsksAsDangerousAndKeepsTheCommandFromTheModel(t *testing.T) {
	t.Parallel()

	r, service, hashes := bisectActionRepo(t)
	actor := &commandedBisect{BisectService: service, command: testSecretCommand}
	r.useBisect(actor)

	// Nog geen bisect.
	if text, failed := r.call("bisect_run", `{}`); !failed || !strings.Contains(text, "No bisect is running") {
		t.Errorf("zonder bisect = %v, %q", failed, text)
	}

	// Alleen een goede commit: er mist een foute.
	if err := service.Start(context.Background(), r.dir, "", hashes[0]); err != nil {
		t.Fatal(err)
	}
	if text, failed := r.call("bisect_run", `{}`); !failed || !strings.Contains(text, "Mark a bad and a good commit first") {
		t.Errorf("met één kant = %v, %q", failed, text)
	}
	if err := service.Stop(context.Background(), r.dir); err != nil {
		t.Fatal(err)
	}

	if err := service.Start(context.Background(), r.dir, newest(hashes), hashes[0]); err != nil {
		t.Fatal(err)
	}

	text := r.ok("bisect_run", `{}`)
	if actor.ran != 1 || !strings.Contains(text, "runs in the background") || !strings.Contains(text, "get_bisect") {
		t.Errorf("bisect_run = %q (Run %d keer)", text, actor.ran)
	}
	if strings.Contains(text, testCommandSecret) || strings.Contains(text, "make test") {
		t.Errorf("het testcommando staat in het antwoord aan het model: %q", text)
	}

	asked := r.app.asked[len(r.app.asked)-1]
	details := strings.Join(asked.Details, "\n")
	if !asked.Danger || asked.Tool != "bisect_run" || !strings.Contains(details, "Test command: make test") || !strings.Contains(details, "runs on this machine") {
		t.Errorf("de vraag = %+v\n%s", asked, details)
	}
	if last := r.app.audited[len(r.app.audited)-1]; strings.Contains(last.Title+last.Detail, testCommandSecret) || strings.Contains(last.Title, "make test") {
		t.Errorf("het testcommando staat in het auditlog: %+v", last)
	}

	// Loopt hij al, dan begint er geen tweede; en een oordeel met de hand kan dan niet.
	actor.running = true
	askedBefore := len(r.app.asked)
	if text, failed := r.call("bisect_run", `{}`); !failed || !strings.Contains(text, "already running") {
		t.Errorf("tweede run = %v, %q", failed, text)
	}
	if text, failed := r.call("bisect_mark", `{"verdict":"good"}`); !failed || !strings.Contains(text, "automatic bisect is running") {
		t.Errorf("mark tijdens de run = %v, %q", failed, text)
	}
	if len(r.app.asked) != askedBefore || actor.ran != 1 {
		t.Error("er is toch iets gevraagd of gestart terwijl hij al loopt")
	}

	// Een token in het commando komt niet op het scherm: het is wel het commando van de gebruiker, maar een scherm wordt gedeeld en gefotografeerd.
	token := "ghp_" + strings.Repeat("b", 24)
	actor.running, actor.command = false, "deploy --token "+token
	r.ok("bisect_run", `{}`)
	if shown := strings.Join(r.app.asked[len(r.app.asked)-1].Details, "\n"); strings.Contains(shown, token) || !strings.Contains(shown, "Test command: deploy --token") {
		t.Errorf("het token staat in de vraag, of het commando ontbreekt:\n%s", shown)
	}

	// Zonder testcommando kan het niet, en dat staat er met wat er dan wel kan.
	actor.command = ""
	if text, failed := r.call("bisect_run", `{}`); !failed || !strings.Contains(text, "no test command") || !strings.Contains(text, "bisect_mark") {
		t.Errorf("zonder testcommando = %v, %q", failed, text)
	}
}

// Het logboek: het begin met een grens, geheimen eruit, en een foutmelding als er niets is.
func TestGetBisectLogRemovesSecretsAndCuts(t *testing.T) {
	t.Parallel()

	r, service, _ := bisectActionRepo(t)
	if text, failed := r.call("get_bisect_log", `{}`); !failed || !strings.Contains(text, "not_found") {
		t.Errorf("zonder bisect = %v, %q", failed, text)
	}

	secret := "ghp_" + strings.Repeat("a", 24)
	actor := &commandedBisect{BisectService: service, log: "git bisect start # https://u:" + secret + "@h.example/a\n" + strings.Repeat("# regel\n", maxBisectLog)}
	r.useBisect(actor)

	var log bisectLogResult
	if err := json.Unmarshal([]byte(r.ok("get_bisect_log", `{}`)), &log); err != nil {
		t.Fatal(err)
	}
	if !log.Cut || len(log.Log) > maxBisectLog+8 || !strings.HasPrefix(log.Log, "git bisect start") || strings.Contains(log.Log, secret) {
		t.Errorf("het logboek: cut %v, %d tekens, begin %.40q, geheim erin: %v", log.Cut, len(log.Log), log.Log, strings.Contains(log.Log, secret))
	}
}
