# Releasevoorstel v0.50.0

Opgesteld op 5 december 2026. Er is niets getagd, gepusht of gepubliceerd.

- Versie: **v0.50.0** (minor, want er zijn nieuwe functies)
- Vorige tag: v0.49.0 (`1376e7f6`)
- Te taggen commit: `83e00cd6c51bc79c24e5e8bd1ec747dba23dcab1` (`main`, gelijk aan `origin/main`)
- CI op die commit: **pending** om 09:52 (run 299, commit-status-API van de eigen Forgejo): Prestaties is
  geslaagd, Go, Frontend en End-to-end zijn nog niet klaar. Niets is mislukt.
- Codeberg: `main` staat daar nog op `cd827443`. De API heeft voor `83e00cd6` geen statussen.

## Eerst nakijken

1. **Tag pas als CI groen is.** Nakijken:
   `curl -s http://192.168.1.16:3000/api/v1/repos/Martijn/git-client-mx/commits/83e00cd6c51bc79c24e5e8bd1ec747dba23dcab1/status`
2. De gegenereerde notes lezen niet goed (zie hieronder): een regel staat dubbel, "releasevoorstel" zegt gebruikers
   niets, en de secretscan en de redactie van broncode ontbreken. Ze worden openbaar op Codeberg en GitHub.
3. `frontend/package.json` heeft nog de regel `"auhtor": "M.Schimmel"` (ook gemeld bij v0.49.0). Haal je hem eerst
   weg, dan verandert de te taggen commit en moet CI opnieuw groen zijn.
4. Het pushen van de tag naar `origin` start `release.yml`, en die publiceert vanzelf op Forgejo, Codeberg en GitHub.

## Commando's

Voer ze uit als CI groen is. De tag noemt de commit uitdrukkelijk, zodat een latere merge op `main` (bijvoorbeeld
van dit voorstel) niet verandert wat je tagt.

```sh
git tag -a v0.50.0 -m "Versie 0.50.0" 83e00cd6c51bc79c24e5e8bd1ec747dba23dcab1
git push origin main v0.50.0
git push codeberg main v0.50.0
```

`git push ... main` duwt de lokale `main` zoals die op dat moment is. Staat er dan meer op dan `83e00cd6`, dan gaat
dat mee.

## Notes zoals CI ze maakt

Uitvoer van `go run ./cmd/release-notes -previous v0.49.0 -ref main`. Op `origin` staat geen `refs/notes/agents`,
dus er komen geen "Why:"-regels bij.

```text
Wat er veranderd is sinds v0.49.0:

- Bindings: browseservice-typen opnieuw gegenereerd
- queuetest: de instellingen van de draaiende queue niet doorgeven aan de scripts
- Browse files: bestanden in de boom, met een klik van bestand naar bestand
- Browse files toont afbeeldingen
- redactie ook voor export DB_PASSWORD=
  Een wachtwoord zoals "export DB_PASSWORD=..." werd door de redactie niet herkend. De gevraagde fix is een tweede configuratiepatroon voor een sleutel achter export, set of ENV, alleen met "=" en met dezelfde uitzonderingen als de bestaande regel.
- agents kijken hun eigen werk na
  Agents kunnen hun eigen werk nu nakijken via MCP.
- agents kijken hun eigen werk na
  Agents die via MCP werken, moeten hun eigen werk kunnen nakijken. Gevraagd waren drie leestools: get_review_comments, get_lessons en scan_secrets.
- releasevoorstel
```

## Voorstel voor opgeschoonde notes

Met de hand geschreven. `publish.sh` laat bestaande notes staan: vervang de tekst na de release op de drie servers.

```markdown
Wat er veranderd is sinds v0.49.0:

**Nieuw**

- Browse files toont afbeeldingen (onder meer PNG, JPEG, GIF, WebP en SVG), passend of op ware grootte. Een SVG kun
  je ook als broncode bekijken.
- Browse files toont in de boom ook de bestanden: met een klik ga je van bestand naar bestand, ook met het toetsenbord.
- MCP: agents kijken hun eigen werk na met get_review_comments, get_lessons, scan_secrets en get_outgoing.

**Verbeterd**

- De secretscan van commits vindt ook een geheim dat een latere commit weer weghaalde, en zegt het als niet elke
  commit is nagekeken.
- Broncode in een diff voor Claude blijft leesbaar: de strenge regel voor configuratie geldt daar niet meer.
  Daardoor wordt in broncode een waarde zonder aanhalingstekens niet meer herkend, tenzij het een bekend token is.

**Opgelost**

- Een wachtwoord achter `export`, `set` of `ENV` (zoals `export DB_PASSWORD=...`) wordt nu weggehaald en door de
  secretscan gemeld.
```
