# Fundament en vertrouwen

Dingen die de app geen nieuwe functie geven, maar hem betrouwbaarder, begrijpelijker en bruikbaarder
maken voor wie hem naast Claude Code gebruikt.

## 57. Commandolog: wat deed de app echt?

**Probleem.** De belofte van de app is "het is gewoon git". Maar wat er precies liep, zie je niet.
Bij een fout moet je raden welk commando faalde; bij een bugmelding vraag je wat de gebruiker deed.
En wie git wil leren, ziet niet welk commando bij een knop hoort.

**Idee.** Een paneel **Command log** (en een sneltoets): elke aanroep van git, ook van
achtergrondwerk (fetch, snapshots, de wachtrij), met het volledige commando, de map, de duur, de
exitcode en de eerste regels uitvoer. Filter op fouten, op de huidige actie, en op tabblad.
**Copy command** per regel. Bij elke foutmelding een link naar het commando dat faalde.

**Sluit aan op.** Alle aanroepen lopen door één `Runner` in `internal/git`; daar hoort een haakje
voor een log. Wat geheim is, gaat door dezelfde redactie als bij de assistent (`redact.go`:
wachtwoorden in remote-URL's en tokens). Een ringbuffer in het geheugen, niet op schijf.

**Eerste stap.** De ringbuffer en een eenvoudige lijst. Houd de uitvoer kort: sommige commando's
geven megabytes.

**Risico.** Prestaties bij veel commando's per seconde (de wachtrij, de cockpit elke vijf seconden).
Log de tijd altijd, de uitvoer alleen bij een fout of een lage drempel.

## 58. Een Nederlandse interface

**Probleem.** De app, de README en de documentatie zijn Engels; de ontwikkeling en de gebruiker zijn
Nederlands. Wie de app aan een collega geeft, geeft hem in een taal die niet zijn eerste is.

**Idee.** Een taalkeuze (Engels en Nederlands) in Instellingen. Alle teksten uit de templates en de
foutcodes (`core/wails/error-messages.ts`) naar vertaalbestanden. De MCP-teksten en de prompts naar
Claude blijven Engels: die zijn voor machines.

**Sluit aan op.** Er is al één plek waar foutcodes naar tekst gaan, wat de lastigste stap is
(`error-messages.ts`). Angular heeft ingebouwde i18n, maar die wil een build per taal; voor een
desktop-app is een runtime-vertaling (bijvoorbeeld een kleine eigen pipe) lichter.

**Eerste stap.** Alleen de foutmeldingen en de menu's; de rest groeit mee. Een test die zegt dat
elk Nederlands bestand dezelfde sleutels heeft als het Engelse.

**Risico.** Vertalingen die achterlopen. Een controle in CI op ontbrekende sleutels is hier de
oplossing, niet discipline.

## 59. `gcmx` op de commandoregel en links

**Probleem.** Je zit in een terminal, in een repository, en wilt hem in de app openen. Of een
agent, een CI-bericht of een document wil naar een commit in de app verwijzen.

**Idee.** Een commando `gcmx .` (of `gcmx <pad>`) dat de repository opent in de lopende app of hem
start, en een URL-schema `gcmx://open?repo=…&commit=…` dat de app registreert (zoals de
installer al voor autostart een registersleutel schrijft). De agent kan in zijn `report_status` een
link meegeven; de cockpit kan er een kopiëren.

**Sluit aan op.** Een tweede exemplaar van de app moet de eerste bereiken; de servermodus
(`servermode_*.go`) en de MCP-listener hebben al een lokale poort. De installer is NSIS
(14): daar komt een extra regel.

**Eerste stap.** `gcmx <pad>` en dat de app dan een tab opent.

**Risico.** Een URL kan van elders komen. De app opent alleen een repository die hij al kent, of
vraagt eerst, en hij voert nooit iets uit op grond van een link.

## 60. Diagnosepakket en prestatiemeting

**Probleem.** Bij een fout bij een gebruiker weet je niets: welke git, welk Windows, welke
instellingen, wat gebeurde er net. En of de app op een grote repository snel genoeg blijft, merk je
pas als iemand klaagt.

**Idee.**
- **Copy diagnostics** in Help: de versie van de app en van git, het besturingssysteem, de
  instellingen zonder geheimen, de laatste fouten uit de commandolog (57) en de grootte van de
  repository. De gebruiker leest het en verstuurt het zelf. Geen telemetrie.
- **Prestatiemeting in CI**: een vaste testrepository met een grote geschiedenis (bijvoorbeeld
  honderdduizend commits, gegenereerd), en een Go-benchmark voor `Log`, `Status` en de graph, met
  een drempel. Zo valt een verslechtering op voordat een release uitgaat.
- **Fuzz-tests** voor de parsers van `porcelain` en `-z`-uitvoer in `internal/git`: dat is waar
  vreemde bestandsnamen (spaties, regeleinden, niet-UTF-8) het eerst misgaan.

**Sluit aan op.** CI (12) draait al op Linux en Windows; de Docker- en WSL-runs voor andere git-
versies (zie ONTWIKKELEN.md) tonen dat er aandacht is voor versieverschillen.

**Eerste stap.** Het diagnosepakket, want dat helpt de volgende bugmelding meteen.

## 61. Vragen aan de geschiedenis

**Probleem.** "Wanneer is de retry-logica hier veranderd, en waarom?" Dat is zoeken met
`log -S`, blame, het dossier en de notes (18) die in je hoofd samenkomen.

**Idee.** Een invoerveld in Historie, **Ask about this repository**, waar Claude met de bestaande
lees-tools de vraag beantwoordt en de commits noemt die hij gebruikte (klikbaar). Hij kijkt dus
alleen, net als de assistent bij **Let Claude fix this**; het antwoord is een verwijzing naar
commits, geen vrije tekst zonder bron.

**Sluit aan op.** De MCP-leestools (`get_log` met `-S`/`-G`, `get_blame`, `get_commit`,
`compare_refs`) en de prompts (`explain_commit`) bestaan al; de assistent (`internal/assistant`)
weet hoe hij een lees-lus draait en de uitvoer redigeert. Het is vooral een nieuwe ingang, geen
nieuwe motor. De notes met de vragen van agents (18) zijn precies het "waarom" dat een gewone
git-client niet kan geven.

**Eerste stap.** Eén vraag, één antwoord, met bronnen. Geen gesprek.

**Risico.** Een antwoord zonder bron is erger dan geen antwoord. De dialoog toont alleen een
antwoord als er minstens één commit bij staat.
