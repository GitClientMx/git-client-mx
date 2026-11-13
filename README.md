# git-client-mx

Desktop-GUI voor git: een Angular 22-frontend in een Wails v3-venster, met een Go-backend die de
geïnstalleerde `git` aanstuurt. Het plan en de mijlpalen staan in [docs/PLAN.md](docs/PLAN.md).

## Nodig

- Go 1.26 of nieuwer, Node.js 24 met npm, git 2.40 of nieuwer
- `wails3` v3.1.0: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`
- `golangci-lint` v2, voor `wails3 task lint`

## Commando's

| Commando | Wat het doet |
|---|---|
| `wails3 dev` | App met live reload: Go wordt herbouwd bij wijzigingen, de frontend draait op `ng serve` (poort 9245) |
| `wails3 build` | Productiebuild naar `bin/git-client-mx.exe` |
| `wails3 task test` | Go-tests (`internal/...`) en Vitest |
| `wails3 task lint` | `golangci-lint` en ESLint |
| `wails3 task run:server` | De app als gewone webserver op http://localhost:8080, met werkende bindings; bedoeld voor E2E-tests |

`wails3 task build:frontend` genereert eerst de bindings in `frontend/bindings` en bouwt dan de
frontend naar `frontend/dist`, die Go embedt.

## Omgevingsvariabelen

| Variabele | Waarvoor |
|---|---|
| `GIT_CLIENT_MX_SETTINGS` | Ander instellingenbestand dan `%APPDATA%\git-client-mx\settings.json`, bijvoorbeeld voor E2E met een eigen recente lijst |
| `GIT_CLIENT_MX_TRASH_TEST=1` | Draait ook de test die echt een bestand in de prullenbak zet |
| `GIT_CLIENT_MX_ASKPASS_EXE` | Pad naar `bin/git-client-mx.exe`: test askpass met de echte app-binary in plaats van de test-binary |
| `GIT_CLIENT_MX_MCP_TOKEN` | Alleen in de servermodus: een vast token voor het MCP-endpoint, want daar is geen klembord om de configuratie op te zetten |

`GIT_CLIENT_MX_ASKPASS_ADDR` en `GIT_CLIENT_MX_ASKPASS_TOKEN` zet de app zelf, alleen voor de
git-processen die hij start. Staan ze in de omgeving, dan gedraagt de binary zich als
askpass-helper in plaats van de app te openen.

## Claude Code koppelen (MCP)

De app heeft een MCP-endpoint waarmee Claude Code de repository leest die in de app open is, en
de app een bestand of commit laat tonen. Het staat standaard uit.

1. Open **Instellingen** in de app, zet **Endpoint aanzetten** aan en kies **Opslaan** (poort 39218,
   alleen op 127.0.0.1).
2. Kies **Commando voor Claude Code kopiëren** en plak het in een terminal. Het commando bevat het
   token; de app haalt het na een minuut weer van het klembord.
3. Wil je dat Claude Code ook mag stagen, committen, van branch wisselen of synchroniseren, zet
   die groepen dan aan onder **Acties**. Elke actie vraagt daarna nog bevestiging in de app en komt
   in het auditlog.

Het token staat met DPAPI versleuteld in `mcp-secrets.dat`, het auditlog in `mcp-audit.json`,
beide naast `settings.json`.

## Opbouw

```
main.go              bootstrap: services registreren, venster openen
internal/git         git aanroepen en uitvoer parsen; weet niets van Wails
internal/services    de API voor de frontend en de MCP-server; weet niets van Wails
internal/mcp         het MCP-endpoint voor Claude Code: JSON-RPC over HTTP, tools, bevestiging, auditlog
internal/desktop     wat wel Wails of Windows nodig heeft: native dialogen, het klembord
internal/repo        watcher op de git-metadata (meldt repo:changed)
internal/settings    recente repositories, instellingen van het MCP-endpoint, de kluis met het token
internal/trash       prullenbak van het besturingssysteem
internal/askpass     git en ssh vragen via een dialoog in de app om wachtwoord of passphrase
frontend/            Angular-workspace
  bindings/          gegenereerd door wails3, niet met de hand wijzigen
  src/app/core       Backend (enige toegang tot de bindings), stores, thema
  src/app/features   de weergaven
  src/app/shared     gedeelde UI en hulpfuncties
```
