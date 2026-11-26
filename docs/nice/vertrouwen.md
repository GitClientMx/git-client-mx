# Vertrouwen: herkomst, wat Claude ziet, en geheimen

AI in een git-tool stuit op één vraag: *wat gaat er naar buiten, en wat komt er binnen?* Deze ideeën
geven daar een antwoord dat de gebruiker kan nalopen.

## 71. Herkomst van elke commit

**Probleem.** Blame met de vraag achter een regel (18) bestaat, maar alleen als de agent
`record_intent` aanriep. Je weet niet hoeveel van een module door een agent is geschreven, en niet
welk deel daarna door een mens is herschreven.

**Idee.** De app voegt aan elke commit die in een agent-worktree ontstaat een **herkomst** toe:
agent, model, sessie en opdracht. Twee plekken zijn mogelijk, en het is aan de gebruiker welke:
een trailer in het bericht (`Agent: …`, volgt het bericht overal) of een git note (rommelt het
bericht niet vol, maar reist niet mee bij een push tenzij je dat kiest, zoals bij 18). Daarop
bouwt een overzicht per map of bestand: *aandeel van agents*, en *hoeveel van hun regels nog zo
staan* (via blame, 34). Bij een regel zie je wie schreef, en of een mens het later aanpaste.

**Sluit aan op.** `git.IntentNotes` en de bestaande keuze om notes pas bij Release… mee te pushen
(18); de hooks (`agent_hooks.go`) die de sessie kennen; Slimmere Blame (34).

**Eerste stap.** Een herkenningsregel: commits uit een agent-worktree krijgen een badge in Historie.
Het aandeel per map komt daarna.

**Risico.** Privacy: een opdracht kan gevoelig zijn. Standaard bewaart de app alleen agent, model en
tijd; de opdracht erbij is een keuze, en wordt door `redact` gehaald.

**Status (21 nov. 2026).** Eerste stap en het aandeel per map gebouwd. Gekozen voor een **note** en niet voor een
trailer: een trailer verandert bericht en hash, reist overal mee en is niet achteraf toe te voegen; een note laat het bericht met
rust en blijft lokaal. De herkomst staat in een eigen ref, `refs/notes/agents-origin` (`git.ProvenanceNotes`), naast de
intent-notes: zo botst ze niet met het lezen van de vraag (`IntentNotes` toont de hele note) en gaat ze nooit mee bij Release...
(dat gedrag is niet gewijzigd). Een note bevat `Agent`, `Model` (alleen als de hook SessionStart het meldde, dus alleen bij een
Claude Code die de app startte) en `Time` (de commit-tijd); de opdracht (`Request`) alleen als de gebruiker dat aanzet (per
repository, in het venster Agents in Historie), en dan door `internal/redact`. Afleiden: bij elke `WorktreeService.List` krijgt
elke commit in een agent-worktree die nog niet in HEAD van de hoofdwerkmap zit een note (`services/provenance.go`), dus ook commits die
Claude Code zelf maakte. Zichtbaar als icoon in Historie, en in de tab Details. Het aandeel per map (`ProvenanceService.Share`) telt
de regels van agent-commits die blame nog toont, tegenover wat agents ooit toevoegden (numstat). Nog niet: de herkomst per regel in Blame zelf, een
mens-aanpassing per regel tonen, andere agents dan Claude Code, en commits die samengevoegd werden voordat de cockpit ze zag (die missen een
herkomst). Een commit van een mens in een agent-worktree telt als agent; de opdracht is de laatste die de app zag, niet per se die van
deze commit.

**Status (26 nov. 2026, vervolg).** De herkomst per regel in Blame: `BlameCommit.Origin` (services/blame.go, via `originsOf`) en in de UI een icoon van `origin-mark.ts` naast de hash van een blok, een zin in *Who wrote this file* (per agent hoeveel regels) en een blok *Origin* bij een gekozen commit. Een regel die een mens later herschreef, hoort bij een commit zonder herkomst en toont dus niets: zo zie je wat van het werk van een agent nog staat. Nog niet: een aparte markering voor een mens die een agent-regel aanpaste (alleen af te leiden uit het ontbreken van het icoon), en andere agents dan Claude Code.

## 72. Preview van wat naar Claude gaat

**Probleem.** Een AI-functie stuurt een diff, een log of een bestand naar een externe dienst.
Gebruikers die op een werklaptop met klantcode werken, willen vooraf zien welke tekst dat is. Nu
maskeert `internal/redact` bekende geheimen, maar de gebruiker ziet het resultaat niet.

**Idee.** Elke AI-functie (commitbericht 4, merge-editor 5, review 6, vragen 61) krijgt een
**Show what is sent**-rij: de exacte tekst, na redactie, met de plekken waar `<redacted>` staat
gemarkeerd. De gebruiker kan regels of bestanden doorstrepen. Een instelling per repository
bepaalt of de preview eerst moet worden bevestigd (voor gevoelige repositories) of alleen op
verzoek. Wat daadwerkelijk is verstuurd, komt in het commandolog (57), zodat het achteraf
nagelezen kan worden.

**Sluit aan op.** Alle aanroepen gaan al via `internal/assistant` (`prompt.go`, `service.go`) en
`internal/redact`; het commandolog (57) bestaat. Een preview is één plek in die keten.

**Eerste stap.** Eén functie (commitbericht) en een venster met de tekst. Daarna één voor één de
andere functies, omdat ze allemaal door dezelfde bouwer van de prompt gaan.

**Risico.** Een preview die niet precies is wat er wordt verstuurd. Daarom bouwt de app de tekst één
keer, laat die zien, en verstuurt hetzelfde object; er is geen tweede route.

**Status (21 nov. 2026).** Eerste stap gebouwd voor het commitbericht. internal/assistant/preview.go heeft de gedeelde bouwer: een Prompt met stukken (PromptPart) die al door internal/redact zijn; Prompt.Complete verstuurt precies dat object en schrijft de verstuurde tekst als regel met Kind: "claude" en Sent in het commandolog. Het commitbericht gaat via BuildCommitMessagePrompt (een stuk per bestand, die de gebruiker kan doorstrepen) en Service.PreviewCommitMessage / SendCommitMessage; de instelling per repository (ConfirmBeforeSending) maakt SuggestCommitMessage tot een fout (assistant_confirm_required), zodat de preview dan niet te omzeilen is. In de UI: de knop Show what is sent in het commitpaneel en het venster sent-dialog.ts. Nog niet: doorstrepen van losse regels, de andere functies (merge-editor, review, vragen 61, merge-bericht) zijn nog niet gemigreerd (zij bouwen hun tekst nog zelf; ze sluiten aan met een eigen bouwer die een Prompt teruggeeft), de instelling staat alleen in het venster zelf, en de instelling geldt per pad van de worktree waarin je zit, niet per hoofdrepository.

**Status (22 nov. 2026, vervolg).** Inventaris van alle plekken waar de app tekst naar Claude stuurt, en wat ervan via de Prompt-bouwer gaat. Via de bouwer, met preview, doorstrepen, de instelling per repository en een regel in het commandolog: commitbericht (4), het verhaal van een bestand of branch (78), de zin per bestand (70), de review van de gestagede wijzigingen (6, BuildReviewPrompt), het conflictvoorstel van de merge-editor (5, BuildResolutionPrompt) en Suggest rules (62, BuildRulesPrompt); elk met een Preview- en een Send-methode op de service, en in de UI het venster Show what is sent via sendGated (core/state/prompt-gate.ts) en sentGate. Via de bouwer en het commandolog, met de bevestiging afgedwongen maar zonder venster, omdat ze zonder gebruiker aan het scherm lopen of buiten dit scherm staan: de review van een branch voor de merge-wachtrij, het merge-bericht (wachtrij en Merge into; met bevestiging aan geldt het sjabloon) en de scope-check in het dossier (65: dat gebied bleef onaangeroerd). Deze drie weigeren met assistant_confirm_required zolang ConfirmBeforeSending aan staat. Bewust niet via de bouwer: de vragen aan de geschiedenis (61) en het gesprek met de assistent. Daar leest Claude zelf, met git-commando's, in een lus; wat hij ziet bestaat pas tijdens het gesprek en is vooraf niet te tonen. Ze weigeren met bevestiging aan (AskHistory met assistant_confirm_required; de lus van het gesprek voor elke ronde, met probleemsoort confirm, ook als de instelling halverwege aan gaat), en krijgen dus ook geen regel in het commandolog. Geen Claude-aanroep: de herstelpunten (restore.go, alleen git) en het testen van de sleutel (geen repository-tekst). Geen route omzeilt de instelling meer; een test loopt alle routes langs. Gevolg voor het conflictvoorstel: de tekst gaat nu door redact, en een voorstel dat de plaatsvervanger van een weggepoetst geheim bevat wordt geweigerd (ErrRedactedAnswer), anders zou het geheim uit het bestand verdwijnen. Review en scope-check zien geen diffstat meer (alleen de diff per bestand), zodat een doorgestreept bestand ook zijn naam niet lekt. Nog niet: doorstrepen van losse regels; een venster voor de scope-check, het merge-bericht en de branch-review; het gesprek en de geschiedenis met een preview per ronde.

**Status (26 nov. 2026, vervolg).** De vijf routes zonder venster hebben nu een preview. De backend wacht: `Service.approve` (approval.go) zet de Prompt als event `approval` naar de frontend en wacht op `ResolveApproval`, tot het besluit, het einde van de context of 15 minuten; dan is de fout `assistant_declined`, of `approvalEnd` laat het venster sluiten. Dat geldt voor de review van de wachtrij (ReviewBranch), het merge-bericht (WriteMergeMessage), de scope-check (CheckScope), en per ronde voor het gesprek (Manager.Options.Approve) en AskHistory. Een ronde is een `round` (rounds.go): de vraag met wat de app weet, of de uitkomsten van de tools, elk een stuk dat de gebruiker kan doorstrepen; wat doorgestreept is, gaat als "(left out by the user)" mee. Elke ronde krijgt een regel in het commandolog. Zonder Emit (geen frontend) blijft de oude weigering (`assistant_confirm_required`). Losse regels doorstrepen: een onderdeel is `stuk` of `stuk#regel` (`LineMark`, `parseStruck`), de dialoog toont onder een stuk "Strike single lines". Frontend: ApprovalPrompter (app-shell) en SentData.gone. Nog niet: de instelling zelf wijzigen vanuit het venster van een achtergrondroute.

## 73. Geheimen vóór de commit

**Probleem.** Een sleutel in een commit is er één te veel; opruimen na een push is pijnlijk.

**Idee.** Changes scant de gestagede diff op sleutels, tokens, privésleutels en `.env`-inhoud,
met dezelfde patronen als `redact` (die herkent al URL-wachtwoorden, Authorization-headers en
config-sleutels) plus bekende voorvoegsels (`ghp_`, `glpat-`, `sk-`, `AKIA…`) en entropie. Een
vondst blokkeert niets, maar vraagt: *toch committen / uit de index halen / aan .gitignore
toevoegen* (48). Staat het geheim al in de geschiedenis (ontdekt via de scan van een branch of
`git log -S`, 33), dan loopt een **wizard** de gebruiker langs de stappen: eerst **roteren** (het
geheim is gelekt), dan uit de historie halen met `git filter-repo` als dat geïnstalleerd is, en wat
er daarna met anderen moet (force-push, clones). De wizard doet nooit iets zonder snapshot (30).

**Sluit aan op.** `internal/redact` heeft de patronen; Changes en de pre-commit-controle (hooks 48);
de pickaxe (33) om oude vondsten te zoeken.

**Eerste stap.** Een waarschuwing in Changes bij een gestagede regel met een herkenbaar geheim. De
wizard voor de historie is een tweede stap.

**Risico.** Valse meldingen (een voorbeeldsleutel in de documentatie). Daarom is de melding per
regel af te zetten, met een commentaar in `.gcmx-ignore` of vergelijkbaar, en nooit een harde
blokkade.

**Status (21 nov. 2026).** Eerste stap gebouwd, plus van de tweede alleen het zoeken. internal/secretscan scant de toegevoegde regels van de gestagede diff: privésleutel-koppen, ghp_, github_pat_, glpat-, xox, sk-ant-, sk-, AKIA, AIza, Stripe en npm-tokens, de patronen van internal/redact (wachtwoord in een URL, Authorization-header, config-sleutel), een toewijzing als password = "..." met voldoende entropie, en een .env-bestand als geheel (niet .env.example of .env.sample). Voorbeeldwaarden (EXAMPLE, changeme, een reeks van hetzelfde teken, abcdefghijklmnop) worden overgeslagen; in documentatie, tests en voorbeeldmappen krijgt een vondst lage zekerheid ("probably an example") en een losse toewijzing telt er niet. services.SecretService (Scan, Dismiss, RestoreDismissed, FindInHistory) en de component secret-warning boven het commitpaneel tonen per vondst bestand, regel, soort en een gemaskeerd begin; de waarde verlaat de backend niet. Acties: Unstage file, Add to .gitignore (alleen voor een nieuw bestand, met Ignore en StopTracking van item 48), Not a secret (een hash van pad en regelinhoud, bewaard per repository in de instellingenstore, terug te zetten) en Search history (git log -S over alle branches, remotes en tags, met de uitleg dat je eerst roteert). Een vondst blokkeert niets. Nog niet: de wizard met stappen, filter-repo (bewust niet uitgevoerd), een scan in de pre-commit-controle van de hooks (48), een scan van een hele branch, en een gebruikersbestand als .gcmx-ignore. Bekend: de waarde van Search history staat als argument van git log in het commandolog (alleen lokaal, in het geheugen).

**Status (22 nov. 2026, tweede stap).** Drie dingen erbij. (1) Een smell "possible secret" in de merge-wachtrij (SmellSecret in queue_smells.go): de toegevoegde regels van base..merge gaan door secretscan, elke zekere vondst wordt een smell met bestand, regel, soort (Pattern) en gemaskeerd begin (Text); de waarde zit er nooit in, ook niet in de herstelopdracht aan de agent (queue_feedback.go noemt alleen soort en plaats) en niet in het MCP-dossier. Een vondst met lage zekerheid geeft geen smell. De smell volgt verder de andere smells: een waarschuwing op de kaart en in het dossier, geen blokkade. clipSmell haalt voortaan ook geheimen (redact.Secrets) uit de regeltekst van de andere smells. (2) De knop "Scan this branch for secrets" in het dossier (component branch-secrets; SecretService.ScanBranch en FindBranchInHistory): de toegevoegde regels van base...head, gemaskeerd, met Search history; geen enkele actie die iets wijzigt, en de afgezette meldingen van Changes tellen hier niet mee. (3) Een checklist bij een waarde die al in de historie staat: eerst roteren, dan uit de historie halen, dan anderen waarschuwen, met het commando git filter-repo als tekst om te kopiëren (voor het hele bestand, of --replace-text met een bestand dat de gebruiker zelf maakt, zodat de waarde nergens in de app of het commando staat) en de opmerking dat filter-repo niet standaard bij git zit. De app voert niets uit. Bewust niet: de pre-commit-hook van 48 (de app heeft geen eigen commandoregel-scanner om in een hook te zetten), een wizard die de historie herschrijft, en het afzetten van een smell in de wachtrij.

**Status (26 nov. 2026, derde stap).** De smell "possible secret" is af te zetten, per repository: in het menu Checks van de wachtrij staat *Flag possible secrets* (aan of uit, standaard aan). Opslag: `settings.SecretSmellOff` (alleen de repositories die hem uitzetten), `MergeQueueList.SecretSmell`, `MergeQueue.SetSecretSmell` (services/queue_secret_smell.go). Uit slaat de scan in `findSmells` over; een smell die al op een kaart stond verdwijnt meteen (de lijst filtert hem), weer aanzetten werkt vanaf de volgende proef-merge. Alleen de smell gaat uit: de knop Scan this branch for secrets in het dossier en de waarschuwing in Changes blijven.

**Ontwerp, nog niet gebouwd (eerst vragen).** (1) Een scan in de pre-commit-controle: de app heeft geen eigen commandoregel-scanner, dus er zijn twee wegen: een klein subcommando `git-client-mx scan-staged` dat `internal/secretscan` op `git diff --cached` draait en een hook die het aanroept (de hook installeert de gebruiker zelf via de hooks van 48, nooit stil), of de scan alleen in de app bij het commitpaneel laten, zoals nu. Risico: de hook stopt een commit buiten de app, en een valse melding blokkeert dan; daarom een waarschuwing met een omweg (`--no-verify` blijft mogelijk) en dezelfde afgezette meldingen als Changes. (2) Een wizard die de geschiedenis herschrijft: stappen roteren, snapshot (30), `git filter-repo --replace-text` met een bestand dat de gebruiker zelf maakt, controleren dat de waarde weg is, force-push en wat anderen moeten doen. Nu geeft de app de checklist en het commando als tekst; uitvoeren verandert alle hashes en vraagt een expliciete ja per stap.

## 74. Een lokaal model voor de kleine dingen

**Probleem.** Voor een commitbericht of een samenvatting hoeft code niet de deur uit. Sommige
gebruikers willen dat ook niet.

**Idee.** `internal/assistant` krijgt een tweede provider naast Claude: een lokaal model via een
lokaal HTTP-eindpunt (zoals dat van Ollama of llama.cpp). Per functie kiest de gebruiker welke
provider: *kleine dingen* (commitbericht, titel van een branch, label van een taak) lokaal; *zware
dingen* (conflicten oplossen, review, 61) bij Claude. Zonder instelling blijft het zoals nu.

**Sluit aan op.** De interface rond `assistant.Manager` en `models.go`; de preview (72) laat per
functie zien welke provider de tekst krijgt.

**Eerste stap.** Eén functie (commitbericht) en één eindpunt-type, met een duidelijke melding dat
de kwaliteit lager kan zijn.

**Risico.** Onderhoud van een tweede provider, en gebruikers die denken dat lokaal even goed is.
Daarom staat bij elke functie welke provider hem deed.

$1
**Status (26 nov. 2026, vervolg).** De andere kleine functies, een instelling per functie, streaming en een sleutel. small_functions.go: de titel van een branch (BuildBranchTitle: de gestagede of anders alle wijzigingen aan getrackte bestanden en de laatste onderwerpen; antwoord als titel en branchnaam) en het label van een taak (de tekst van de taak), elk met Preview-, Send- en Suggest-methode die de Prompt van 72 gebruiken, dus preview, doorstrepen en redactie. Settings.Assistant.SmallFunctions geeft per functie "claude" of "local"; een functie zonder keuze volgt SmallProvider (Status.SmallThings.Functions). Het lokale antwoord streamt (`stream: true`, server-sent events) en komt als event `smallText` (repository, functie, stuk) naar de frontend; <think>-blokken worden eruit gehouden; een server die niet streamt geeft het antwoord in één stuk. Een sleutel per eindpunt (Service.SaveLocalKey) staat versleuteld in assistant-secrets.dat onder "local:<eindpunt>", gaat alleen als Bearer naar dat adres, vervalt bij een ander adres, en staat niet in het commandolog of een foutmelding. Afwijking van de opdracht: dit is de kluis van de assistent en niet internal/credstore, dat alleen logins van git-helpers leest en verwijdert. UI: Instellingen, Small things, en de knoppen Suggest a name from my changes (New branch…) en Suggest a title from the task (Queue a task). Nog niet: een knop in het palet, en het splitsen van het gestreamde commitbericht tijdens het schrijven.
