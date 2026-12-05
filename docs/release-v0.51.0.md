# Releasevoorstel v0.51.0

Opgesteld op 5 december 2026. Er is niets getagd, gepusht of gepubliceerd.

- Versie: **v0.51.0** (minor: Repository health is opnieuw ingedeeld en krijgt een knop in de zijbalk van Dossiers)
- Vorige tag: v0.50.0 (`83e00cd6`), 9 commits geleden
- Te taggen commit: `bebc7e5d645cd2e08b4f8aaba26014f2a3629b77` (lokale `main`)
- CI op die commit: **geen status**. De commit staat nog niet op `origin`, dus CI heeft er niet op gedraaid.
- CI op `origin/main` (`b9d3dac3`): **groen**, 4 van 4 geslaagd om 12:44 (run 303, commit-status-API van de eigen
  Forgejo). De autostartfix (`72ecf17e`, `bebc7e5d`) zit daar niet in.
- Codeberg: `main` staat daar op `83e00cd6`.

## Eerst doen en nakijken

1. Push `main` naar `origin` en tag pas als CI op `bebc7e5d` groen is.
2. De gegenereerde notes bevatten interne tekst (zie hieronder) en worden openbaar.
3. `frontend/package.json` heeft nog de regel `"auhtor": "M.Schimmel"`. Haal je hem eerst weg, dan verandert de te
   taggen commit en moet CI opnieuw groen zijn.
4. Het pushen van de tag naar `origin` start `release.yml`, en die publiceert vanzelf.

## Commando's

Eerst alleen `main`:

```sh
git push origin main
```

Als CI op `bebc7e5d` groen is:

```sh
git tag -a v0.51.0 -m "Versie 0.51.0" bebc7e5d645cd2e08b4f8aaba26014f2a3629b77
git push origin main v0.51.0
git push codeberg main v0.51.0
```

De status opvragen:

```sh
curl -k http://192.168.1.16:3000/api/v1/repos/Martijn/git-client-mx/commits/bebc7e5d645cd2e08b4f8aaba26014f2a3629b77/status
```

`git push ... main` duwt de lokale `main` zoals die op dat moment is. Staat er dan meer op dan `bebc7e5d` (ook dit
voorstel, als het gemerged is), dan gaat dat mee. De tag blijft op `bebc7e5d`.

## Notes zoals CI ze maakt

Uitvoer van `go run ./cmd/release-notes -previous v0.50.0 -ref main`. Op `origin` staat geen `refs/notes/agents`,
dus er komen geen "Why:"-regels bij.

```text
Wat er veranderd is sinds v0.50.0:

- autostart niet laten overnemen door dev-build
  De vraag was of de app mee kan starten met Windows, geminimaliseerd. De autostartfunctie bestond al. Deze branch repareert dat een dev-build (go run) de Run-sleutel van de geïnstalleerde app overnam. Die sleutel wordt nu alleen vervangen als de geregistreerde binary ontbreekt of tijdelijk is.
- Your review: één regel per bestand, de map onder de naam
- CI-frontend weer groen
- Repository health: oordeel in één zin, controles links, onderhoud rechts (D37)
- releasevoorstel v0.50.0
```

## Voorstel voor opgeschoonde notes

Met de hand geschreven. `publish.sh` laat bestaande notes staan: vervang de tekst na de release op de servers.

```markdown
Wat er veranderd is sinds v0.50.0:

**Verbeterd**

- Repository health geeft het oordeel in één zin, met de controles links en snelheid en onderhoud rechts. Je opent het
  nu ook met een knop in de zijbalk van Dossiers.
- Your review toont één regel per bestand, met de map onder de naam, ook in een smalle kolom.

**Opgelost**

- Een ontwikkelbuild neemt het automatisch starten met Windows niet meer over van de geïnstalleerde app.
```
