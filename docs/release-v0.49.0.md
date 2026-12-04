# Releasevoorstel v0.49.0

Opgesteld op 4 december 2026. Er is niets getagd, gepusht of gepubliceerd.

- Versie: **v0.49.0** (minor, want er zijn nieuwe functies)
- Vorige tag: v0.48.0 (`e31ba5ba`)
- Te taggen commit: `1376e7f6c62302d4f001043c472d930caf0c3985` (`main`, gelijk aan `origin/main`)
- CI op die commit: **groen**, 4 van 4 geslaagd (run 289, commit-status-API van de eigen Forgejo)

## Eerst nakijken

1. `frontend/package.json` heeft sinds `02ca546b` ("Test editing files") de regel `"auhtor": "M.Schimmel"`. Het
   lijkt een proef met het bewerken in Browse files die op `main` is beland. Haal je hem eerst weg, dan verandert de
   te taggen commit en moet CI opnieuw groen zijn.
2. De notes komen uit de merge- en commitberichten. Ze bevatten zinnen als "De gebruiker vroeg …" en de regel
   "Test editing files", en worden openbaar op Codeberg en GitHub.
3. Het pushen van de tag naar `origin` start `release.yml`, en die publiceert vanzelf op Forgejo, Codeberg en GitHub.

## Commando's

```sh
git tag -a v0.49.0 -m "Versie 0.49.0" 1376e7f6c62302d4f001043c472d930caf0c3985
git push origin main v0.49.0
git push codeberg main v0.49.0
```

## Notes zoals CI ze maakt

Uitvoer van `build/release/notes.sh main`. Op `origin` staat geen `refs/notes/agents`, dus er komen geen
"Why:"-regels bij.

```text
Wat er veranderd is sinds v0.48.0:

- contextmenu sluit niet meer meteen
  De End-to-end-tests (Playwright) faalden op b26a1da. De oorzaak is gezocht en opgelost, zonder tests over te slaan. Op Linux en macOS sloot de auxclick bij het loslaten van de muisknop het contextmenu dat via trigger.open() was geopend, waardoor het meteen weer dicht ging.
- e2e-test volgt verwijderde balk
- Browse files: geen balk meer zolang opslaan gewoon lukt
- Browse files vanzelf opslaan
  De gebruiker vroeg of de Save-knop in Browse files weg kan, met detectie van bestandswijzigingen. De agent heeft dat gebouwd.
- Browse files altijd bewerkbaar
- Test editing files
- Browse files met bewerken en opslaan
  De gebruiker wilde meer kleuren in de bestandsweergave, en dat een bewerking opgeslagen kan worden en door git herkend wordt.
- Browse files met Monaco-editor
  De gebruiker vroeg om de bestandsweergave van Browse files om te zetten naar een alleen-lezen Monaco-editor.
- Remotes: gekozen kaart met zachte tint in plaats van blauwe rand
- Repository: een icoon op elke knop, Fix with a new agent groen
- agent starten bij een mislukte run
  Op de Repositorypagina kan bij een mislukte run nu een agent gestart worden die de failure op de forge oplost. Gevraagd was een knop die de failure bekijkt en een agent start, op een goede plek.
- lintfout uit CI-run 277 opgelost
- Forgejo: alleen de nieuwste poging van een job telt; wissel even hoog
- site-publicatie herhaalt bij storing
  De publicatie van de handleiding faalde door een 503 van Codeberg. Op verzoek probeert de workflow het opnieuw: git-pages-cli wordt tot vijf keer geprobeerd met oplopende pauzes, en de download gebruikt curl --retry.
- handleiding voor dossiers en repository
  Werk de handleiding bij voor dossiers en de pagina Repository, en maak waar nodig nieuwe screenshots. Er is een nieuwe pagina Dossiers, en de remotes staan nu op de pagina Repository in plaats van elders.
```

## Voorstel voor opgeschoonde notes

Met de hand geschreven. `publish.sh` laat bestaande notes staan: vervang de tekst na de release op de drie servers.

```markdown
Wat er veranderd is sinds v0.48.0:

**Nieuw**

- Browse files toont bestanden in een Monaco-editor, met regelnummers, folding en meer kleuren.
- Op de nieuwste commit kun je het bestand bewerken. Wat je typt wordt vanzelf opgeslagen (Ctrl+S meteen), en
  wijzigingen van buiten de app zie je direct.
- Repository: bij een mislukte run start Fix with a new agent een agent met de log van de forge.

**Verbeterd**

- Repository en Remotes: een icoon op elke knop, en de gekozen remote krijgt een zachte tint.
- De handleiding heeft een pagina over Dossiers en een bijgewerkte pagina Repository.

**Opgelost**

- Forgejo: na Re-run telt alleen de nieuwste poging van een job, dus een run blijft niet onterecht rood.
- Linux en macOS: het contextmenu van de bestandsweergave en van tekstvelden sluit niet meer meteen.
```
