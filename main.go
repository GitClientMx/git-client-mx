// Command git-client-mx is een desktop-GUI voor git: een Angular-frontend in een Wails-venster,
// met een Go-backend die de geïnstalleerde git aanstuurt.
//
// Dezelfde binary is ook de askpass-helper: start git hem met de variabelen uit askpass.Env, dan
// vraagt hij het antwoord aan de draaiende app en stopt meteen weer. En hij is de editor van een
// interactieve rebase (rebaseedit.Env): dan schrijft hij de todo-lijst of een bericht.
package main

import (
	"context"
	"embed"
	"errors"
	"io"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"

	"git-client-mx/internal/askpass"
	"git-client-mx/internal/assistant"
	"git-client-mx/internal/chatlog"
	"git-client-mx/internal/credstore"
	"git-client-mx/internal/desktop"
	"git-client-mx/internal/git"
	"git-client-mx/internal/mcp"
	"git-client-mx/internal/rebaseedit"
	"git-client-mx/internal/repo"
	"git-client-mx/internal/services"
	"git-client-mx/internal/settings"
	"git-client-mx/internal/sshkeys"
	"git-client-mx/internal/trash"
	"git-client-mx/internal/voice"
)

// Het icoon van de app in de tray, hetzelfde als dat van de exe.
//
//go:embed build/windows/icon.ico
var trayIcon []byte

// De gebouwde Angular-app. `ng build` schrijft hem naar frontend/dist (zie angular.json).
//
//go:embed all:frontend/dist
var assets embed.FS

// mcpTokenEnv geeft in de servermodus het token van het MCP-endpoint, voor tests: daar is geen
// klembord om de configuratie met het token op te zetten.
const mcpTokenEnv = "GIT_CLIENT_MX_MCP_TOKEN"

// EventRepositoryChanged meldt dat de git-metadata van een geopende repository veranderd is.
// De data is de root van die repository.
const EventRepositoryChanged = "repo:changed"

func init() {
	// Geregistreerd, zodat de bindings er getypeerde events voor maken.
	application.RegisterEvent[string](EventRepositoryChanged)
	application.RegisterEvent[services.SyncProgress](services.EventSyncProgress)
	application.RegisterEvent[services.ForgeChanged](services.EventForgeChanged)
	application.RegisterEvent[services.GroupFetchProgress](services.EventGroupFetch)
	application.RegisterEvent[services.AskpassRequest](services.EventAskpass)
	application.RegisterEvent[mcp.ConfirmRequest](mcp.EventConfirm)
	application.RegisterEvent[string](mcp.EventConfirmClosed)
	application.RegisterEvent[mcp.ShowRequest](mcp.EventShow)
	application.RegisterEvent[mcp.LastCall](mcp.EventActivity)
	application.RegisterEvent[assistant.Event](assistant.EventAssistant)
	application.RegisterEvent[string](services.EventWorktreeStatus)
	application.RegisterEvent[services.TerminalOutput](services.EventTerminalOutput)
	application.RegisterEvent[services.TerminalExit](services.EventTerminalExited)
	application.RegisterEvent[services.TerminalPrompt](services.EventTerminalPrompt)
	application.RegisterEvent[string](services.EventMergeQueue)
	application.RegisterEvent[string](services.EventSemanticConflicts)
	application.RegisterEvent[string](services.EventAttentionOpen)
	application.RegisterEvent[string](services.EventTrayAction)
	application.RegisterEvent[services.ScheduleRecord](services.EventScheduleStarted)
	application.RegisterEvent[string](services.EventLaunchOpen)
	application.RegisterEvent[services.BisectRunEvent](services.EventBisectRun)
	application.RegisterEvent[string](services.EventBisectRepro)
	application.RegisterEvent[string](services.EventMutationCheck)
	application.RegisterEvent[services.FileChanged](services.EventFileChanged)
	application.RegisterEvent[string](services.EventNotesSuggested)
}

// eventNotifier stuurt events van de services via Wails naar de frontend.
type eventNotifier struct {
	app *application.App
	// tap hoort elk event dat de services versturen, naast de frontend: het MCP-endpoint maakt er meldingen voor zijn abonnees van. Hij wordt gezet
	// in main, vóór er events zijn; nil daarvoor.
	tap func(name string)
}

func (n *eventNotifier) Emit(name string, data any) {
	if n.tap != nil {
		n.tap(name)
	}
	if n.app != nil {
		n.app.Event.Emit(name, data)
	}
}

// terminal start Claude Code voor de cockpit van worktrees (services.Launcher) met package desktop:
// in een terminal, of als sessie in Claude Desktop.
type terminal struct{}

func (terminal) Launch(dir, task string) (services.LaunchedAgent, error) {
	claude, err := desktop.OpenTerminal(dir, task)
	if err != nil {
		return services.LaunchedAgent{}, claudeError(err)
	}

	return services.LaunchedAgent{PID: claude.PID, Started: claude.Started, Wait: claude.Wait}, nil
}

func (terminal) Running(pid int, started time.Time) bool {
	return desktop.Running(pid, started)
}

func (terminal) OpenDesktop(dir string) error {
	return desktop.OpenClaudeDesktop(dir)
}

// startPseudoConsole start Claude Code voor het terminalpaneel van de app (services.PTYStarter).
func startPseudoConsole(dir, task, settings string, cols, rows int) (services.PTY, error) {
	console, err := desktop.StartClaudeInPseudoConsole(dir, task, settings, cols, rows)
	if err != nil {
		return nil, claudeError(err)
	}

	return console, nil
}

// startCommandConsole draait een setup- of startcommando in het terminalpaneel (services.CommandStarter).
func startCommandConsole(dir, command string, env []string, cols, rows int) (services.PTY, error) {
	console, err := desktop.StartCommandInPseudoConsole(dir, command, env, cols, rows)
	if err != nil {
		return nil, err
	}

	return console, nil
}

// claudeError maakt van desktop.ErrClaudeScript de foutcode voor de frontend; de rest blijft zoals
// hij is (services.launchError kijkt er verder naar).
func claudeError(err error) error {
	if errors.Is(err, desktop.ErrClaudeScript) {
		return &services.Error{Code: services.CodeClaudeScript, Detail: err.Error()}
	}

	return err
}

func main() {
	// Als editor van een interactieve rebase gestart door git: de todo-lijst of het bericht
	// schrijven. Vóór askpass, want de variabelen van askpass staan ook in deze omgeving.
	if rebaseedit.HelperMode(os.Args[1:]) {
		os.Exit(rebaseedit.Run(os.Args[1:], os.Stderr))
	}
	// Als askpass-helper gestart door git: geen venster, alleen de vraag doorgeven.
	if askpass.ClientMode() {
		os.Exit(askpass.RunClient(os.Args[1:], os.Stdout, os.Stderr))
	}

	settingsPath, err := settings.DefaultPath()
	if err != nil {
		log.Fatal(err)
	}

	// Een los token als `x` is raadbaar; alleen de vorm van mcp.NewToken is goed genoeg. Vóór de eerste defer,
	// zodat log.Fatalf niets overslaat.
	if token := os.Getenv(mcpTokenEnv); serverMode && token != "" && !mcp.ValidToken(token) {
		log.Fatalf("%s must be a token as made by the app (43 characters of A-Z, a-z, 0-9, - and _)", mcpTokenEnv)
	}

	notifier := &eventNotifier{}
	// De map uit de commandoregel (git-client-mx .): bij een koude start staat hij hier klaar voor de weergave; een
	// tweede start geeft hem door via de instantie die al draait.
	launches := services.NewLaunchQueue(notifier)
	if !serverMode {
		workingDir, _ := os.Getwd() //nolint:errcheck // Zonder werkmap is een relatief pad niet te lezen en blijft het weg.
		launches.Offer(desktop.RepositoryArgument(os.Args[1:], workingDir))
	}
	runner := git.NewRunner()
	workspace := services.NewWorkspace(runner)
	broker := services.NewAskpassBroker(notifier)

	// Zonder askpass werkt alles nog, alleen niet als git om een wachtwoord of passphrase vraagt.
	if server, err := askpass.Start(broker.Prompt); err != nil {
		slog.Warn("askpass server", "error", err)
	} else if executable, err := os.Executable(); err != nil {
		slog.Warn("askpass executable", "error", err)
	} else {
		runner.SetExtraEnv(server.Env(executable))
		defer server.Close() //nolint:errcheck // Bij afsluiten valt er niets meer te doen.
	}
	// Zonder pad naar de binary kan alles nog, behalve een interactieve rebase.
	if executable, err := os.Executable(); err == nil {
		workspace.SetHelper(executable)
	}

	// De watcher meldt pas iets na Open, en dan draait de app al.
	watcher := repo.NewWatcher(func(root string) {
		notifier.Emit(EventRepositoryChanged, root)
	}, repo.DefaultDebounce)
	defer watcher.StopAll()

	store := settings.NewStore(settingsPath)
	workspace.SetConfigTrustStore(store)
	// Wat agents via MCP melden (report_status), voor de cockpit van worktrees.
	statuses := services.NewAgentStatuses(notifier)
	// De cockpit voor worktrees, ook voor list_worktrees van het MCP-endpoint. In de servermodus opent de app geen terminals: daar draaien de
	// end-to-end-tests.
	var launcher services.Launcher
	var pseudoConsoles services.PTYStarter
	var commandConsoles services.CommandStarter
	if !serverMode {
		launcher = terminal{}
		pseudoConsoles = startPseudoConsole
		commandConsoles = startCommandConsole
	}

	// De terminals onderin het venster, met een Claude Code die de app zelf draait.
	terminals := services.NewTerminalService(pseudoConsoles, notifier)
	services.EnableCommandTerminals(terminals, commandConsoles)
	if !serverMode {
		// Claude Code meldt met hooks wat hij doet (aan zijn prompt, aan het werk, wachtend op de
		// gebruiker): beter dan raden uit wat er op het scherm verschijnt.
		defer services.EnableAgentHooks(terminals, filepath.Join(filepath.Dir(settingsPath), "hooks"))()
		// Elke opdracht aan een agent begint met een snapshot van zijn worktree: de tijdlijn om naar terug te spoelen.
		services.RecordPrompts(terminals, workspace)
	}
	// De herkomst van commits uit een agent-worktree (git note): model en opdracht komen uit de terminals.
	services.EnableOrigins(terminals, workspace, store)
	worktrees := services.NewWorktreeService(workspace, trash.Move, launcher, terminals, statuses)
	// De hotspots worden gedeeld met de Repository tour, zodat de telling één keer per HEAD loopt.
	hotspots := services.NewHotspotService(workspace)
	// De groepen pogingen van Best-of-N staan in de instellingen, per repository.
	services.KeepGroupsIn(worktrees, store)
	// Setup- en startcommando's per repository, uit de instellingen.
	services.GiveSetupsTo(worktrees, store)
	// Schermbewijs voor en na (99): een onzichtbare Edge of Chrome fotografeert de gestarte app.
	if !serverMode {
		services.EnableScreenshots(worktrees, desktop.Screenshot, desktop.ScreenshotSteps)
	}
	// De grenzen voor agents per repository, uit de instellingen: voor de cockpit en who_edits.
	boundaries := services.NewBoundaryService(workspace, store, worktrees)

	// Dezelfde services voor de GUI en het MCP-endpoint: dezelfde validatie, en de log-sessies en
	// het slot per repository gedeeld.
	toolServices := mcp.Services{
		Changes:    services.NewChangesService(workspace, trash.Move),
		Commits:    services.NewCommitService(workspace),
		History:    services.NewHistoryService(workspace),
		Branches:   services.NewBranchService(workspace),
		Sync:       services.NewSyncService(workspace, notifier),
		Conflicts:  services.NewConflictService(workspace, trash.Move),
		Agents:     services.NewAgentReporter(workspace, statuses),
		Worktrees:  worktrees,
		Stashes:    services.NewStashService(workspace),
		Operations: services.NewOperationService(workspace),
		Undo:       services.NewUndoService(workspace),
		Snapshots:  services.NewSnapshotService(workspace, store),
	}
	// Het gedeelde notitieblok van agents (82): de gebruiker leest en bewerkt het, agents gebruiken remember en recall.
	notes := services.NewNotesService(workspace)
	toolServices.Notes = services.NewAgentNotes(notes)
	// Of een nieuwe agent de onderwerpen van het notitieblok in zijn eerste prompt krijgt, staat per repository in de instellingen.
	services.KeepNotesSharingIn(notes, store)
	services.AnnounceNoteSuggestions(notes, notifier)
	// Welke branches Historie verbergt en vastpint, staat per repository in de instellingen.
	services.KeepGraphViewIn(toolServices.History, store)
	services.GiveNotesTopicsTo(worktrees, notes)
	// Eén LocalReviewService voor de GUI en de tool reply_to_comment: ze delen het slot op de bestanden van de gesprekken.
	localReviews := services.NewLocalReviewService(workspace, worktrees)
	toolServices.Reviews = localReviews
	// De opdracht van een agent-groep staat boven de conflicten van zijn branch (roadmap 88).
	services.KeepConflictGroupsIn(toolServices.Conflicts, store)
	// De opdracht van een losse agent komt uit de promptbibliotheek, die de opdracht per branch bewaart.
	services.KeepConflictPromptsIn(toolServices.Conflicts, store)

	// attention haalt het venster naar voren als het endpoint de gebruiker iets vraagt of toont.
	var attention func()
	options := mcp.Options{
		Settings:   store,
		Dir:        filepath.Dir(settingsPath),
		Services:   toolServices,
		Notifier:   notifier,
		Clipboard:  desktop.SecureClipboard{},
		Attention:  func() { attention() },
		Version:    appVersion,
		ServerMode: serverMode,
	}
	if serverMode {
		options.Token = os.Getenv(mcpTokenEnv)
		options.Clipboard = nil
	}

	// De leerlus: afwijzingen en herstelrondes per repository (zie services.LessonService); die krijgt
	// pas straks zijn wachtrij, daarom hier een variabele.
	var lessons *services.LessonService
	// De samenvatting van een overdracht leest de notitie van de HandoverService, die op het dossier bouwt.
	var handovers *services.HandoverService
	// De samenvatting van de Repository tour leest de kaart van de TourService, die op de hotspots bouwt.
	tours := services.NewTourService(workspace, hotspots)

	// De leestools van het MCP-endpoint, voor de assistent; het endpoint bestaat pas verderop.
	var toolEndpoint *mcp.Endpoint

	// De assistent werkt met dezelfde runner, alleen in een repository die open is.
	helper := assistant.NewService(assistant.ServiceOptions{
		Toolbox: endpointToolbox{
			endpoint: func() *mcp.Endpoint { return toolEndpoint },
			actions: func() settings.MCPActions {
				actions, err := store.AssistantActions()
				if err != nil {
					return settings.MCPActions{}
				}

				return actions
			},
		},
		Settings: store,
		Dir:      filepath.Dir(settingsPath),
		Runner:   runner,
		IsOpen:   workspace.IsOpen,
		// Wat elke kant van een conflict wilde, voor het voorstel van Claude.
		Intents: toolServices.Conflicts.Intents,
		Lessons: func(ctx context.Context, root string) ([]settings.LessonEvent, error) {
			return lessons.Events(ctx, root)
		},
		Tour: func(ctx context.Context, root string) (services.Tour, error) {
			return tours.Tour(ctx, root, services.TourQuery{})
		},
		Handover: func(ctx context.Context, root, path string) (services.Handover, error) {
			return handovers.Note(ctx, root, path)
		},
		Emit: func(event assistant.Event) { notifier.Emit(assistant.EventAssistant, event) },
	})

	// De merge-wachtrij van de cockpit: proef-merges met het testcommando per repository uit de
	// instellingen, en de review van de assistent. In de desktop-app draait het testcommando in een
	// Job object, zodat afbreken ook stopt wat het startte; in de servermodus met de gewone shell.
	var runShell services.CommandRunner
	if !serverMode {
		runShell = func(ctx context.Context, dir, command string, out io.Writer) (int, error) {
			return desktop.RunShell(ctx, dir, command, services.ShellEnv(), out)
		}
	}
	queue := services.NewMergeQueue(workspace, worktrees, statuses, store, runShell, helper, notifier)
	// Agents in de terminals van de app horen van elkaar als ze hetzelfde bestand raken of als een branch landt die hun werk
	// raakt, en een grens wordt voorgelegd.
	if !serverMode {
		services.CoordinateAgents(terminals, worktrees, queue)
	}
	// De assistent mag een agent-branch in de wachtrij zetten (queue_branch); landen blijft aan de gebruiker.
	options.Services.QueueOps = queue
	// Op Windows kan het testcommando per repository in WSL draaien, waar git-processen veel
	// goedkoper zijn; in de servermodus niet.
	if !serverMode && runtime.GOOS == "windows" {
		services.UseWSL(queue, desktop.RunWSL)
	}
	// Paren open agent-branches die schoon mergen maar samen niet bouwen (81), met een snel
	// controlecommando per repository uit de instellingen.
	semantic := services.NewSemanticService(workspace, worktrees, store, runShell, notifier)
	lessons = services.NewLessonService(workspace, store, queue)
	services.RecordReviewLessons(localReviews, lessons)
	// get_lessons en scan_secrets lezen dezelfde gebeurtenissen en dezelfde afgezette meldingen als de GUI.
	options.Services.Lessons = lessons
	secrets := services.NewSecretService(workspace, store)
	options.Services.Secrets = secrets
	// De promptbibliotheek: opdracht, model en uitkomst van elke agent-branch, lokaal per repository.
	prompts := services.NewPromptService(workspace, store, worktrees, queue)
	services.RecordModels(terminals, prompts)
	// Proef-worktrees van een eerder proces dat tijdens een test stopte; op de achtergrond, want
	// git kan er even over doen en de app hoeft er niet op te wachten.
	go services.RemoveStaleTrials(runner)
	// Het vangnet: op het ingestelde interval (standaard tien minuten) een snapshot van het
	// ongecommitte werk in elke open repository en zijn andere worktrees, als er iets veranderde,
	// en opruimen na de ingestelde bewaartijd (standaard een week).
	go services.KeepSnapshots(context.Background(), workspace, store)

	// Uittreksels uit de transcripten van Claude Code bij commits (roadmap 106); doet niets tot de gebruiker het aanzet.
	transcripts := services.NewTranscriptService(workspace, store, filepath.Join(filepath.Dir(settingsPath), "transcripts"), chatlog.ProjectsDir())
	services.KeepCopyingTranscripts(context.Background(), transcripts, 5*time.Minute)
	// Het merge-dossier per agent-branch; de wachtrij maakt er ook het bericht van zijn proef-merges
	// mee, van Claude als er een API-sleutel is.
	// De controle kan ook de tests van de wachtrij draaien (81).
	semantic.SetTestCommands(store)
	dossiers := services.NewDossierService(workspace, worktrees, statuses, queue, helper)
	handovers = services.NewHandoverService(workspace, worktrees, dossiers, services.NewSnapshotService(workspace, store))
	// Op verzoek legt Claude de opdracht naast de diff (scope drift, 67).
	dossiers.SetScopeChecker(helper)
	// En de hotspots onder de bestanden van de merge (75).
	dossiers.SetHotspots(hotspots)
	// Bisect met knoppen; automatisch met het testcommando van de wachtrij.
	bisect := services.NewBisectService(workspace, queue, notifier)
	// Een agent die helpt bij het zoeken leest de stand via get_bisect; starten en markeren blijft bij de gebruiker.
	options.Services.Bisect = bisect
	// En met een script van de gebruiker, in een wegwerp-worktree (77).
	bisectRepro := services.NewBisectReproService(workspace, queue, notifier)
	// Agents lezen via get_queue_feedback wat de wachtrij over hun branch vond.
	options.Services.Queue = services.NewAgentQueue(queue)
	// En via get_merge_dossier het dossier van hun eigen branch, zoals de gebruiker het ziet.
	options.Services.Dossier = services.NewAgentDossier(dossiers)
	// De CI-status in Historie, van de forge achter de remote. Het token komt stil uit de
	// credential helpers van git, alleen voor een HTTPS-remote; zonder token werkt een publieke
	// repository ook. Hier al, want create_issue en close_issue van het MCP-endpoint sluit issues met het token uit
	// dezelfde kluis als de knop in de tab Repository: de agent hoeft er zelf geen te hebben.
	forges := services.NewForgeService(workspace, services.ForgeOptions{
		Memory:    store,
		Token:     runner.StoredCredential,
		Vault:     settings.OpenVault(filepath.Join(filepath.Dir(settingsPath), "forge-tokens.dat")),
		SSHDir:    sshkeys.Dir,
		UserAgent: "git-client-mx/" + appVersion,
		Notifier:  notifier,
		// Een onbekende host met een privé- of loopbackadres vraagt de app niet zelf: de soort forge
		// kan de gebruiker voor die host vastleggen. Zo stuurt een vijandige kloon de app niet het
		// eigen netwerk in.
		AllowPrivate: func(string) bool { return false },
	})
	options.Services.Issues = forges
	options.Services.Requests = forges
	// Dezelfde forge, alleen lezen: de request van een branch, de gesprekken erop en de falende CI (get_pull_request,
	// get_review_threads, get_ci_failure).
	options.Services.PullRequests = forges
	options.Services.Threads = services.NewReviewFeedbackService(workspace, forges, worktrees)
	options.Services.CI = services.NewCIFeedbackService(workspace, forges, worktrees)
	// De kleine lijsten (list_remotes, list_submodules, get_merge_queue): dezelfde instanties als de GUI.
	remotes := services.NewRemoteService(workspace)
	submodules := services.NewSubmoduleService(workspace, notifier)
	options.Services.Remotes = remotes
	options.Services.Submodules = submodules
	options.Services.MergeQueue = queue
	// De zoekpagina en search_files delen de service; de tool zoekt nooit buiten de open repository.
	search := services.NewSearchService(workspace, store)
	options.Services.Search = search
	// Dezelfde hotspots (met hun cache per HEAD) en dezelfde controle als de GUI: get_hotspots en get_health.
	health := services.NewHealthService(workspace)
	options.Services.Hotspots = hotspots
	options.Services.Health = health
	// Wat er open staat op de forge: één issue lezen, en de lijsten met open issues en requests met een eigen aantal. Dezelfde forge, dus
	// dezelfde bescherming tegen een rate limit als de tab Repository.
	issues := services.NewIssueService(workspace, forges, store)
	options.Services.IssueLookup = issues
	options.Services.OpenWork = forges
	// Een agent die op een andere agent voortbouwt, mag pas gemerged worden als die andere er is.
	services.GuardMerges(toolServices.Operations, worktrees)
	endpoint := mcp.NewEndpoint(options)
	toolEndpoint = endpoint
	// Wat de watcher en de agents melden, hoort ook een MCP-client die op gitmx://status of gitmx://worktrees abonneerde.
	notifier.tap = func(name string) {
		switch name {
		case EventRepositoryChanged:
			endpoint.RepositoryChanged()
		case services.EventWorktreeStatus:
			endpoint.WorktreesChanged()
		}
	}

	releases := services.NewReleaseService(workspace, forges, store)

	// Meldingen van het besturingssysteem als een agent op je wacht of een wachtrij-item klaar is.
	// Niet in de servermodus: daar is geen venster en geen gebruiker bij de machine.
	var window *application.WebviewWindow
	var toasts *notifications.NotificationService
	noticeOptions := services.AttentionOptions{Settings: store}
	if !serverMode {
		toasts = notifications.New()
		noticeOptions.Focused = func() bool { return window != nil && window.IsFocused() }
		noticeOptions.Send = func(notice services.Notice) {
			err := toasts.SendNotification(notifications.NotificationOptions{
				ID:    strconv.FormatInt(time.Now().UnixNano(), 36),
				Title: notice.Title,
				Body:  notice.Body,
				Data:  map[string]any{"path": notice.Path},
			})
			if err != nil {
				slog.Warn("melding", "error", err)
			}
		}
	}
	var toastServices []application.Service
	if toasts != nil {
		toastServices = append(toastServices, application.NewService(toasts))
	}
	notices := services.NewAgentAttention(noticeOptions)
	notices.Watch(terminals, statuses, queue)
	notices.WatchSemantic(semantic)
	// Een agent die in een kringetje loopt of niets meer opschiet, komt in de cockpit onder Needs you en geeft een melding.
	if !serverMode {
		defer services.WatchStuckAgents(terminals, worktrees, notices.Stuck)()
	}

	// Routines (80): een routine die zichzelf pauzeert, meldt dat.
	routines := services.NewRoutineService(workspace, store, store, store, worktrees, statuses, notices.Routine)

	// De scheduler (111): start routines op hun ritme, ook terwijl het venster in de tray verborgen is. Alleen in de
	// desktop-app: de servermodus heeft geen terminals om agents in te starten.
	repositories := services.NewRepositoryService(workspace, store, watcher)
	taskQueue := services.NewTaskQueueService(workspace, store, worktrees)
	var scheduler *services.ScheduleService
	if !serverMode {
		limits := services.LimitsFrom(store)
		routineSchedule := services.NewRoutineSchedule(routines, worktrees, limits)
		testRound := services.NewTestRoundSchedule(queue, routines, routineSchedule, store, limits, notices.Scheduled)
		scheduler = newScheduler(store, limits, repositories, terminals, notices, notifier, queue, routineSchedule, services.NewTaskSchedule(taskQueue, worktrees, limits), testRound)
		testRound.SetReporter(scheduler.Record)
		// De geschiedenis volgt hoe een gestarte run afloopt: de meldingen van zijn agents en de merge-wachtrij.
		scheduler.Watch(statuses, queue)
	}

	// Een tegenspeler die op verzoek probeert een agent-branch te breken (68).
	adversary := services.NewAdversaryService(workspace, worktrees, statuses, store, queue, runShell)

	// De herhaalset: afgeronde taken die de app opnieuw door wegwerp-agents laat doen, met Claude als tweede oordeel naast de mechanische controles.
	golden := services.NewGoldenService(workspace, worktrees, statuses, queue, prompts, store, helper)

	// Een agent die de reproductie voor een bisect schrijft (77); het script bevestigt de gebruiker zelf.
	reproWriter := services.NewReproWriterService(workspace, worktrees, statuses, queue, bisectRepro)

	// De installer van een update kan de bestanden pas vervangen als de app dicht is.
	var app *application.App
	autostart := newAutostartService()
	if err := autostart.Refresh(); err != nil {
		slog.Warn("autostart", "error", err)
	}
	updates := newUpdateService(store, func() { app.Quit() })
	// Op Windows verbergt het kruisje het venster in de tray; afsluiten gaat dan met een eigen knop.
	tray := desktop.HidesToTray(runtime.GOOS, serverMode)
	var quit func()
	if tray {
		quit = func() { app.Quit() }
	}
	dictation := newVoiceService(filepath.Dir(settingsPath))

	// Het bestand dat in Browse files open staat, wordt op schijf gevolgd.
	browse := services.NewBrowseService(workspace, desktop.OpenFile, services.WithPlaces(services.DesktopPlaces(trash.Move, terminals)))
	services.WatchFilesWith(browse, notifier)

	app = application.New(application.Options{
		Name:        "Git Client MX",
		Description: "Desktop GUI for Git",
		Services: append([]application.Service{
			application.NewService(services.NewSystemService(runner)),
			application.NewService(repositories),
			application.NewService(services.NewCloneService(runner, notifier)),
			application.NewService(toolServices.Changes),
			application.NewService(toolServices.Commits),
			application.NewService(toolServices.History),
			application.NewService(toolServices.Branches),
			application.NewService(toolServices.Sync),
			application.NewService(toolServices.Operations),
			application.NewService(services.NewGitFlowService(workspace, toolServices.Branches, toolServices.Operations)),
			application.NewService(toolServices.Stashes),
			application.NewService(toolServices.Undo),
			application.NewService(services.NewSnapshotService(workspace, store)),
			application.NewService(toolServices.Conflicts),
			application.NewService(services.NewAskpassService(broker)),
			application.NewService(services.NewCredentialService(runner, credstore.Store{})),
			application.NewService(services.NewSSHKeyService(sshkeys.Dir, trash.Move)),
			application.NewService(services.NewIdentityService(workspace)),
			application.NewService(services.NewSigningService(workspace, sshkeys.Dir, filepath.Dir(settingsPath))),
			application.NewService(health),
			application.NewService(hotspots),
			application.NewService(tours),
			application.NewService(services.NewTwinService(workspace)),
			application.NewService(services.NewBackportServiceWithTests(workspace, queue)),
			application.NewService(services.NewStructureService(workspace)),
			application.NewService(submodules),
			application.NewService(services.NewLFSService(workspace)),
			application.NewService(worktrees),
			application.NewService(services.NewProvenanceService(workspace, store)),
			application.NewService(taskQueue),
			application.NewService(services.NewScheduleSettingsService(store)),
			application.NewService(services.NewScheduleOverviewService(scheduler)),
			application.NewService(services.NewPatchService(workspace)),
			application.NewService(services.NewConfigService(workspace)),
			application.NewService(search),
			application.NewService(browse),
			application.NewService(services.NewDiffToolService(workspace, toolServices.Conflicts, desktop.RunTool)),
			application.NewService(issues),
			application.NewService(remotes),
			application.NewService(services.NewLaunchService(launches)),
			application.NewService(services.NewDiagnosticsService(workspace, store, appVersion)),
			application.NewService(boundaries),
			application.NewService(routines),
			application.NewService(adversary),
			application.NewService(golden),
			application.NewService(terminals),
			application.NewService(queue),
			application.NewService(semantic),
			application.NewService(lessons),
			application.NewService(prompts),
			application.NewService(bisect),
			application.NewService(bisectRepro),
			application.NewService(reproWriter),
			// De mutatiecheck van het dossier (69): op verzoek, geen poort.
			application.NewService(services.NewMutationService(workspace, dossiers, queue, notifier)),
			application.NewService(dossiers),
			application.NewService(handovers),
			application.NewService(forges),
			application.NewService(services.NewGroupService(workspace, store, toolServices.Sync, notifier)),
			application.NewService(services.NewAcrossService(workspace, forges, store)),
			application.NewService(releases),
			application.NewService(services.NewCIFeedbackService(workspace, forges, worktrees)),
			application.NewService(services.NewStackService(workspace, forges, worktrees)),
			application.NewService(services.NewReviewFeedbackService(workspace, forges, worktrees)),
			application.NewService(localReviews),
			application.NewService(notes),
			application.NewService(services.NewReadOrderService(workspace)),
			application.NewService(services.NewKeptOutService(workspace)),
			application.NewService(services.NewConflictHandBackService(workspace, worktrees)),
			application.NewService(secrets),
			application.NewService(mcp.NewEndpointService(endpoint)),
			application.NewService(helper),
			application.NewService(transcripts),
			application.NewService(updates),
			application.NewService(dictation),
			application.NewService(autostart),
			application.NewService(services.NewQuitService(quit)),
			application.NewService(services.NewNoticeService(notices)),
			application.NewService(&desktop.DialogService{}),
		}, toastServices...),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
		// Eén venster: een tweede start (ook die van Windows terwijl de app al geminimaliseerd
		// draait) haalt het bestaande venster naar voren en sluit zichzelf. In de servermodus
		// draaien de tests meerdere instanties naast elkaar.
		SingleInstance: singleInstance(func() {
			if attention != nil {
				attention()
			}
		}, launches.Offer),
	})
	notifier.app = app

	start := desktop.StartShown
	if !serverMode {
		start = desktop.StartFor(os.Args[1:], tray)
	}
	startState := application.WindowStateNormal
	if start == desktop.StartInTaskbar {
		startState = application.WindowStateMinimised
	}

	window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:      "Git Client MX",
		StartState: startState,
		// Verborgen achter het splash screen of in de tray; geminimaliseerd en in de servermodus niet.
		Hidden:    start != desktop.StartInTaskbar && !serverMode,
		Width:     desktop.DefaultWindowWidth,
		Height:    desktop.DefaultWindowHeight,
		MinWidth:  desktop.MinWindowWidth,
		MinHeight: desktop.MinWindowHeight,
		// Gelijk aan --color-bg van het donkere thema, zodat er bij het openen geen witte flits is.
		BackgroundColour: application.NewRGB(24, 25, 28),
		URL:              "/",
		// Plakken uit het eigen contextmenu leest het klembord; zonder dit vraagt WebView2 elke
		// keer toestemming, alsof de app een vreemde website is.
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionClipboardRead: application.PermissionAllow,
			// Dicteren neemt je stem op in de webview; de opname gaat alleen naar whisper op deze computer.
			application.PermissionMicrophone: application.PermissionAllow,
		},
	})
	attention = func() {
		// In de servermodus is er geen venster; de vraag staat dan in de browser.
		if serverMode {
			return
		}
		if window.IsMinimised() {
			window.UnMinimise()
		}
		window.Show()
		window.Focus()
	}

	// In de servermodus is er geen venster om te tonen of te onthouden.
	if !serverMode {
		desktop.PresentWindow(app, window, store, start)
	}
	// Na PresentWindow: die bewaart bij het sluiten eerst de venstermaat.
	if tray {
		// Het menu vernieuwt zich zelf elke paar seconden en na elke klik; wat een agent meldt staat er dan binnen enkele seconden in.
		desktop.KeepInTray(app, window, trayIcon, desktop.TrayHooks{
			Open: attention,
			State: func() desktop.TrayState {
				return trayState(store, statuses, notices, autostart, scheduler)
			},
			Do: func(id string) {
				doTrayAction(id, filepath.Dir(settingsPath), app, notices, autostart, func(id string) {
					// Wat het venster uitvoert: eerst naar voren, dan de actie.
					attention()
					notifier.Emit(services.EventTrayAction, id)
				})
			},
		})
	}

	// Een klik op een melding haalt het venster naar voren en opent de cockpit bij die agent.
	if toasts != nil {
		toasts.OnNotificationResponse(func(result notifications.NotificationResult) {
			if result.Error != nil {
				return
			}
			path, _ := result.Response.UserInfo["path"].(string)
			attention()
			notifier.Emit(services.EventAttentionOpen, path)
		})
	}

	endpoint.Start()
	defer endpoint.Stop()

	if scheduler != nil {
		schedulerContext, stopScheduler := context.WithCancel(context.Background())
		defer stopScheduler()
		go scheduler.Run(schedulerContext)
	}

	if err := app.Run(); err != nil {
		log.Fatal(err) //nolint:gocritic // De defers hierboven doen bij een crash niets wat telt.
	}
}

// singleInstance geeft de opties voor één instantie van de app, of nil in de servermodus.
func singleInstance(onSecond func(), onLaunch func(path string)) *application.SingleInstanceOptions {
	if serverMode {
		return nil
	}

	return &application.SingleInstanceOptions{
		UniqueID: "git-client-mx",
		OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
			// Een map uit de commandoregel (git-client-mx .) opent als tab in deze instantie.
			if path := desktop.RepositoryArgument(data.Args, data.WorkingDir); path != "" {
				onLaunch(path)
			}
			// Windows' eigen autostart mag een draaiend venster niet naar voren halen.
			if !desktop.StartMinimised(data.Args) {
				onSecond()
			}
		},
	}
}

// newAutostartService maakt de service voor starten met Windows. Alleen de desktop-app op Windows
// kan dat; elders (en in de servermodus) meldt hij dat het niet beschikbaar is.
func newAutostartService() *services.AutostartService {
	if serverMode || runtime.GOOS != "windows" {
		return services.NewAutostartService(nil, "", nil)
	}

	executable, err := os.Executable()
	if err != nil {
		slog.Warn("autostart executable", "error", err)

		return services.NewAutostartService(nil, "", nil)
	}
	// Een build van `go run` verdwijnt weer: die laat de Run-sleutel met rust.
	if desktop.Temporary(executable) {
		return services.NewAutostartService(nil, "", nil)
	}

	return services.NewAutostartService(desktop.DefaultRunKey, desktop.AutostartCommand(executable), desktop.AutostartReplaceable)
}

// newVoiceService maakt de VoiceService voor dicteren. Het programma en het model komen na een
// bevestiging van de gebruiker in de map "voice" naast de instellingen. Zonder venster (de
// servermodus) of buiten Windows x64 is dicteren er niet.
func newVoiceService(configDir string) *services.VoiceService {
	if serverMode {
		return services.NewVoiceService(nil)
	}

	engine, ok := voice.New(filepath.Join(configDir, "voice"))
	if !ok {
		return services.NewVoiceService(nil)
	}

	return services.NewVoiceService(engine)
}
