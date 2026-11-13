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

## Opbouw

```
main.go              bootstrap: services registreren, venster openen
internal/git         git aanroepen en uitvoer parsen; weet niets van Wails
internal/services    de API voor de frontend (en later de MCP-server); weet niets van Wails
internal/desktop     wat wel Wails nodig heeft, zoals native dialogen
frontend/            Angular-workspace
  bindings/          gegenereerd door wails3, niet met de hand wijzigen
  src/app/core       Backend (enige toegang tot de bindings), stores, thema
  src/app/features   de weergaven
  src/app/shared     gedeelde UI en hulpfuncties
```
