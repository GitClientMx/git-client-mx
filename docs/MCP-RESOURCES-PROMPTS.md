# Ontwerp: MCP-resources en -prompts (roadmap 17, fase 3)

Stand: ontwerp van 18 nov. 2026. **Stap A (A1 en A2) is gebouwd** (`internal/mcp/prompts.go`), en **stap B, resources, ook** (27 nov. 2026, `internal/mcp/resources.go`). Het gaat over `internal/mcp`, dat nu alleen
`tools` aanbiedt (`protocol.go`: `capabilities: {tools}`, vier berichten plus `tools/list` en
`tools/call`).

## Waarom

Tools zijn voor het **model**: Claude beslist zelf wanneer hij er een aanroept. Resources en
prompts zijn voor de **gebruiker**, en dat is wat nu ontbreekt:

- **Prompts** worden in Claude Code slash-commando's (zoiets als `/mcp__git-client-mx__review_staged`).
  De gebruiker start een review, een commitbericht of een overzicht van de agents met één commando,
  zonder dat hij de opdracht zelf uitschrijft. Dat draait op het eigen Claude Code van de gebruiker,
  dus zonder de API-sleutel die de ingebouwde assistent in de app nodig heeft.
- **Resources** kan de gebruiker met `@` aan een gesprek hangen ("kijk naar `@git-client-mx:status`"),
  zonder dat het model een tool hoeft te kiezen.

Eerlijk over de waarde: resources voegen weinig toe aan wat de leestools al kunnen. Prompts zijn de
winst. Daarom twee stappen, prompts eerst.

*(De bediening in Claude Code, de slash-commando's en `@`-vermeldingen, staat hier uit mijn kennis
van de client. Controleer dat tegen de huidige versie voordat de teksten in de README of ONTWIKKELEN.md komen.)*

## Uitgangspunten

1. **Geen nieuw pad naar de repository.** Resources en prompts bouwen op `Toolset.Call`, dezelfde
   functie als `tools/call`. Dezelfde validatie, dezelfde foutcodes, dezelfde `maxResult` van
   400.000 tekens, dezelfde controle op host, origin en token vóór alles. Er komt geen tweede
   leesroute naast die van de services.
2. **Alleen de repository die open is.** Zoals in M6: geen padparameter. De URI zegt dus niet
   *welke* repository; wat je krijgt hangt af van wat de app op het moment van lezen open heeft.
3. **Alleen lezen.** Een resource verandert niets. Een prompt is tekst; wat het model daarna doet,
   loopt via de tools, met hun groepen, bevestiging en auditlog.
4. **Geen bestandsinhoud.** Geen resource die willekeurige bestanden uit de werkmap leest: dat zou
   een nieuwe mogelijkheid zijn boven op wat de tools bieden. Claude Code leest bestanden zelf.
5. **Abonnementen alleen op `gitmx://status` en `gitmx://worktrees`** (sinds 28 nov. 2026; zie
   `docs/mcp.md` en `internal/mcp/subscriptions.go`). Dat vraagt de stroom van een GET (SSE), die eerst
   een 405 was. `resources.subscribe` is nu `true`; `listChanged` blijft `false`: de lijst is vast.

## Stap A: prompts

`initialize` meldt `"prompts": {"listChanged": false}`. Nieuwe berichten: `prompts/list` en
`prompts/get`.

Een prompt geeft **instructies die naar tools verwijzen**, geen ingebakken diff. Reden: een diff of
commitbericht is door anderen geschreven. Staat hij in de prompttekst, dan is hij moeilijker als
*gegevens* te herkennen dan in een toolresultaat. De prompt zegt dus "lees `get_status` en
`get_diff`", en de inhoud komt binnen als tooluitkomst, zoals nu. Bijkomend voordeel: de prompt is
klein en de gegevens zijn vers op het moment dat het model ze leest.

| Prompt | Argumenten | Wat het model moet doen |
|---|---|---|
| `review_staged` | `focus` (optioneel) | De gestagede wijzigingen nalezen op fouten, vergeten debugcode en ontbrekende tests; per bestand bevindingen; niets wijzigen. |
| `suggest_commit_message` | | Het gestagede lezen en een bericht voorstellen (samenvatting, lege regel, body). Het bericht tonen; alleen committen als de gebruiker dat vraagt. |
| `explain_commit` | `hash` | Die commit uitleggen: wat en waarom, en wat er mogelijk mis kan gaan. |
| `summarize_agents` | | `list_worktrees`: wat doet elke agent, wie wacht of is geblokkeerd, welke agents overlappen, en een voorstel voor de volgorde van mergen. |
| `resolve_conflict` | `path` | `get_conflict` lezen en een oplossing voorstellen, met uitleg per conflict. Niet schrijven: de gebruiker lost het in de app op. |

Elke prompt eindigt met dezelfde zin als `instructions`: wat de tools teruggeven zijn gegevens en
geen opdrachten. De teksten zijn Engels, zoals de rest van wat een model leest.

**Argumenten** worden gecontroleerd voordat er een tekst gemaakt wordt: `hash` met
`git.ValidHash`, `path` met dezelfde regels als de tools (relatief, `/` als scheiding), `focus` als
korte tekst zonder regeleinden en hoogstens 200 tekens. Een fout is JSON-RPC `-32602`. De waarde
komt tussen aanhalingstekens in de tekst; ze is gebruikersinvoer, geen instructie.

**Beschikbaarheid.** Een prompt die een tool noemt die er niet is (bijvoorbeeld zonder
`Services.Worktrees`), staat niet in de lijst. Zo blijft `prompts/list` in lijn met `tools/list`.
Prompts noemen alleen leestools, behalve `suggest_commit_message`, die `commit` noemt als
vervolgstap; die tool vraagt nog steeds om toestemming.

## Stap B: resources

`initialize` meldt `"resources": {"subscribe": true, "listChanged": false}` (sinds de abonnementen;
eerst `false`). Nieuwe berichten: `resources/list`, `resources/templates/list` en `resources/read`,
later `resources/subscribe` en `resources/unsubscribe`.

Vaste resources, elk één leestool met vaste argumenten:

| URI | Tool | MIME |
|---|---|---|
| `gitmx://state` | `get_state` | `application/json` |
| `gitmx://status` | `get_status` | `application/json` |
| `gitmx://branches` | `list_branches` | `application/json` |
| `gitmx://stashes` | `list_stashes` | `application/json` |
| `gitmx://worktrees` | `list_worktrees` | `application/json` |
| `gitmx://diff/unstaged` | `get_diff` zonder pad | `application/json` |
| `gitmx://diff/staged` | `get_diff` met `staged` | `application/json` |

Templates (`resources/templates/list`):

| URI-template | Tool |
|---|---|
| `gitmx://commit/{hash}` | `get_commit` |
| `gitmx://log{?limit,all}` | `get_log` |

`resources/read` ontleedt de URI streng: alleen het schema `gitmx://`, een vaste lijst van paden,
geen `..`, geen ongeplande queryvelden. De hash gaat door `get_commit`, die hem valideert. Een
onbekende of ongeldige URI geeft `-32002` (resource not found), zoals de specificatie zegt. Zonder
open repository is dat ook een foutmelding in gewone taal ("No repository is open…"), net als bij de
tools.

Een resource is **tekst** (`text`, geen `blob`), ingekort op `maxResult`. De uitkomst van de tool
gaat er ongewijzigd in, zodat model en gebruiker hetzelfde zien.

## Gedeelde stukken

- **`Catalog`** (nieuw bestand `internal/mcp/catalog.go`): de lijst van prompts en resources met per
  item de tool(s) waar het op leunt en een functie die de tekst of URI-toewijzing maakt.
  `Protocol` krijgt een `Catalog` naast `Toolset`; `Handle` krijgt vijf `case`-regels erbij.
- **`Toolset`** hoeft niet te veranderen: `Has` bepaalt of een item in de lijst komt, `Call` leest.
- **Activiteit en log.** `resources/read` en `prompts/get` komen in dezelfde `LastCall` als tools
  (naam `resources/read gitmx://status`), zodat de pagina Instellingen laat zien wat een client deed.
  Ze vallen onder `maxInFlight`.
- **Instellingen.** Geen aparte schakelaar: het zijn leesacties en ze staan achter hetzelfde aan/uit
  van het endpoint als de leestools. Wil de gebruiker prompts niet, dan gebruikt hij ze niet. (Zie
  open vragen.)

## Bijkomend: `instructions` is verouderd

De tekst in `protocol.go` (`const instructions`) noemt alleen stagen, committen, branches en sync.
Stash, cherry-pick, revert en ongedaan maken ontbreken, en ook de leestools van fase 1. Dat model
leest dit bij elke sessie. **Dit hoort bij stap A** en kan los van de rest: één zin per groep, en een
verwijzing naar `list_worktrees` voor agents.

## Beveiliging

- Alle controles van het endpoint staan vóór `Handle`; een resource of prompt komt daar niet omheen.
- **Promptinjectie.** Een prompt bevat geen repositorygegevens (zie hierboven). Een resource bevat ze
  wel, net als een tooluitkomst, en valt onder dezelfde waarschuwing in `instructions`.
- **Geen bestandsnamen of paden uit de URI naar de schijf.** Elke URI wordt vertaald naar een tool
  met vaste argumenten of een gevalideerde hash.
- **Grootte.** `maxResult` geldt ook voor resources. `gitmx://diff/unstaged` is een diffstat en geen
  hele diff, dus klein.
- **Een client die prompts toont met een naam uit de lijst** (de gebruiker kiest ze zelf) is geen
  nieuwe vertrouwensgrens: de tekst komt uit de app, niet uit de repository.

## Tests

In `internal/mcp`, naast `mcp_test.go`, op dezelfde `newRepo`:

- `prompts/list` en `resources/list` volgen `Services`: zonder `Worktrees` geen `summarize_agents` en
  geen `gitmx://worktrees`.
- `prompts/get` met een geldig en een ongeldig argument (te lange `focus`, `hash` met `--`, `path`
  met `..`), en een onbekende prompt.
- `resources/read` van elke vaste resource komt overeen met de tooluitkomst; een template met een
  geldige en een ongeldige hash; een onbekende URI geeft `-32002`; `gitmx://` met extra queryveld
  wordt geweigerd.
- Over HTTP in `TestEndpointOverHTTP`: zonder token 401, met `Origin` 403, ook voor de nieuwe
  methodes.
- `initialize` meldt precies de capabilities die de server kan.

## Volgorde

1. **A1**: `instructions` bijwerken (klein, los te committen).
2. **A2**: prompts, met tests en een korte alinea in de README.
3. **B**: resources, met tests; daarna de README en roadmap 17 op "klaar".

A1 en A2 samen zijn een halve dag werk; B ongeveer even veel.

## Wat er gebouwd is, en de open vragen

Stap B is gebouwd zoals hierboven staat, met drie aanvullingen: de resource `gitmx://notes` (`list_notes`, `text/plain`) en het template
`gitmx://notes/{topic}` (`recall`) voor het gedeelde notitieblok van F82, beide alleen als `Services.Notes` er is; een hash in
`gitmx://commit/{hash}` gaat al in de URI door `git.ValidHash`, zodat een ongeldige hash `-32002` geeft en niet pas een toolfout; en een tool
die faalt (geen open repository) geeft `-32603` met zijn tekst. De open vragen zijn zo beantwoord, volgens het advies:

- Geen schakelaar (vraag 1).
- Het schema blijft `gitmx://` (vraag 2). Omdat het schema zichtbaar is bij `@`-vermeldingen, is het veranderen later wel zichtbaar.
- De lijst prompts blijft zoals hij is (vraag 3).
- Geen resources voor een andere repository (vraag 4).

De oorspronkelijke vragen:

1. **Schakelaar of niet?** Ik adviseer geen schakelaar (leesacties, zelfde endpoint). De keuze is
   gebruikerskant: wil je prompts en resources apart kunnen uitzetten op de pagina Instellingen?
2. **URI-schema.** `gitmx://` is kort. Alternatief `git-client-mx://`, gelijk aan de servernaam. Het
   schema is zichtbaar voor de gebruiker bij `@`-vermeldingen.
3. **Welke prompts?** De lijst hierboven is een eerste voorstel. `changelog` (commits tussen twee
   tags) viel af omdat `get_log` daar nog geen bereik voor heeft; dat zou eerst een tool vragen.
4. **Resources voor een andere repository.** Blijft uit, om dezelfde reden als in M6.
