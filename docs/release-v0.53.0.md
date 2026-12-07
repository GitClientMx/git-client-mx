# Releasevoorstel v0.53.0

Opgesteld op 7 december 2026. Er is niets getagd, gepusht of gepubliceerd.

- Versie: **v0.53.0** (minor: nieuwe functies, o.a. Redo, spec eerst, offline OSV-controle, dekking in het
  merge-dossier, voorvertoning van acties)
- Vorige tag: v0.52.0 (`85caf255`), 77 commits geleden
- Te taggen commit: `b1b5f989b15ea1aed2a3440d1bc2e8c69cafd2a0` (`main`)
- CI op die commit (origin, commit-status-API): **groen**, 4 van 4 geslaagd (run 336).
- Codeberg: `main` staat daar nog op `85caf255`, de te taggen commit is er dus nog niet.

## Nakijken vóór het taggen

De notes worden openbaar en lezen niet overal goed:

- **Onjuist:** bij "worktrees met eigen compose-naam" staat dat de merge geen nieuwe wijzigingen meebrengt. Dat
  klopt niet: de merge `9e08d8a2` brengt `1cab9ef4` mee (`{project}` en een eigen compose-projectnaam per worktree).
- "de app is gerebuild en gerestart (test ro…" is afgekapt en verbergt een reparatie in Spec eerst (`87c28b69`).
- "zoek de undo ook maar uit" is een chatzin. Bedoeld: Undo overschrijft geen niet-gevolgd of genegeerd bestand meer.
- Intern en weg te laten: drie keer "Bindings: …", de roadmapregels, "v0.52.0 voorstel", "secretscan-tests".
- Veel regels bevatten procestekst ("Er is geen verzoek van de gebruiker vastgelegd").

De tekst komt uit de mergeberichten. Aanpassen kan het eenvoudigst in de releasetekst op Forgejo en Codeberg, nadat
`release.yml` klaar is.

## Commando's

Het pushen van de tag naar `origin` start `release.yml`, en die publiceert vanzelf. Die job wacht tot de tag ook op
Codeberg staat.

```sh
git tag -a v0.53.0 b1b5f989b15ea1aed2a3440d1bc2e8c69cafd2a0 -m "Versie 0.53.0"
git push origin main
git push origin v0.53.0
git push codeberg main
git push codeberg v0.53.0
```

## Release-notes (`go run ./cmd/release-notes -previous v0.52.0 -ref main`, ongewijzigd)

Wat er veranderd is sinds v0.52.0:

- 109 niet doen, ontwerp bewaard
  Er is geen verzoek van de gebruiker vastgelegd. Het branch zet 109 (goedkeuren vanaf de telefoon) en 95 in de roadmap op niet doen, en bewaart het beveiligingsontwerp in docs/ontwerp-goedkeuren-telefoon.md.
- spec in taken en golven splitsen
  De spec wordt opgesplitst in taken die in golven worden uitgevoerd, zonder overlap tussen de taken binnen een golf. Er is geen verzoek van de gebruiker vastgelegd voor deze branch.
- Bindings: volgorde van SyncOperation-waarden bijgewerkt
- OSV-controle in de app geprobeerd
  Twee commits werken docs/ROADMAP.md bij. De OSV-controle op kwetsbaarheden (via een lokale OSV-database) is in de draaiende app geprobeerd, en een achterhaalde aantekening daarover is vervangen. Er is alleen tekst gewijzigd, één regel in docs/ROADMAP.md.
- offline kwetsbaarheidscontrole
  Voegt een offline OSV-kwetsbaarheidscontrole toe voor pakketten die een wijziging in de merge-queue raken. De kwetsbaarheden worden opgezocht in een lokale OSV-database, dus de controle werkt zonder netwerk. Het resultaat verschijnt op de queuekaart in een nieuw dialoogvenster.
- Bindings: volgorde van SyncOperation-waarden bijgewerkt
- ronde 4 in de app geprobeerd
  Na de vraag om opnieuw te bouwen en te herstarten heeft de agent ronde 4 (102 en 110) in de draaiende app getest, in een wegwerprepository. In docs/ROADMAP.md is genoteerd wat wel en niet gezien is. Het databasedeel van 107 is in dezelfde branch geparkeerd.
- ronde 4 van de roadmap bijwerken
  De agent heeft ronde 4 van de wensenlijst als gebouwd gemarkeerd in docs/ROADMAP.md. De branch bevat één commit en wijzigt twee regels in dat ene bestand. Volgens het eindrapport van de agent is er verder niets aan code of tests veranderd; het gaat alleen om de documentatie.
- acties vooraf tonen
  Acties in de graph en de undo-tijdlijn tonen wat ze zouden doen voordat ze worden uitgevoerd.
- routes met stappen en opmerkingen
  Voegt routes met stappen toe aan worktrees en een opmerking bij een gebied op de screenshot. De agent meldde dat routes, stappen en de opmerking op de screenshot klaar zijn en vroeg deze eerst te mergen. Er zijn geen expliciete verzoeken van de gebruiker vastgelegd.
- Bindings: volgorde van SyncOperation bijgewerkt
- ronde 3 van de roadmap bijwerken
  De agent heeft ronde 3 van de wensenlijst in de draaiende app geprobeerd en daarna docs/ROADMAP.md bijgewerkt. Er zijn geen verzoeken van de gebruiker vastgelegd voor deze tak.
- worktrees met eigen compose-naam
  Deel 1 van 107: {project} en een eigen compose-projectnaam per worktree. De agent meldde dat dit deel eerst gemerged moet worden. Het branch bevat in deze invoer geen commits en geen gewijzigde bestanden, dus deze merge brengt geen nieuwe wijzigingen mee.
- nieuwe pakketten online opzoeken
  Pakketten die niet in de lokale controle voorkomen, kunnen nu op verzoek in de publieke registers worden opgezocht. Er wordt pas gezocht nadat de gebruiker daarmee akkoord is gegaan.
- roadmap ronde 3 bijwerken
  Ronde 3 van de wensenlijst is gebouwd. Deze merge werkt de roadmap daarna bij. Alleen docs/ROADMAP.md verandert, in 3 regels.
- de app is gerebuild en gerestart (test ro…
- spec eerst, met acceptatiecriteria
  Gevraagd: alleen het eerste deel van roadmap 101 bouwen. Claude schrijft een spec met acceptatiecriteria die de gebruiker reviseert. De criteria worden later controlestappen, de spec blijft de intentie.
- gesprekken en transcripten bewaren
  Roadmap 106: gesprekken met de assistent bewaren en doorzoeken, met verwijderen per gesprek of in één keer. Daarnaast kunnen transcripten van Claude Code aan commits worden gekoppeld, zodat Blame en History naast de vraag het stuk gesprek tonen waarin een commit ontstond. Dit staat standaard uit.
- dekking in het merge-dossier
  Roadmap 103, eerste deel: het merge-dossier toont welke nieuwe of gewijzigde regels geen test uitvoert (Go en Vitest), met een knop om de agent daarop aan te spreken. De smell-uitleg past nu bij het soort smell, en de nolint-regels zijn uit de diff gehaald omdat CLAUDE.md onderdrukken verbiedt.
- roadmap ronde 2 bijwerken
  Werkt docs/ROADMAP.md bij met ronde 2 van de wensenlijst zoals die nu gebouwd is (8 regels toegevoegd, 9 verwijderd). Ronde 1 is eerst in de draaiende app geprobeerd, daarna is ronde 2 bijgewerkt.
- zoek de undo ook maar uit
- roadmap bijwerken na wensen 101-110
  De agent heeft de roadmap bijgewerkt: de volgorde van wensen 101-110 is vastgelegd, ronde 1 van de wensenlijst is als gebouwd gemarkeerd en de Undo-bevinding bij 110 is hersteld. Het gaat om een wijziging in docs/ROADMAP.md (11 regels toegevoegd, 10 verwijderd), zonder codewijzigingen.
- Redo na Ongedaan maken (deel 1)
  Roadmap-punt 110, eerste deel: Redo na Ongedaan maken, eerst voor de acties die HEAD verplaatsen. Die acties krijgen een eigen redo.json naast undo.json. Redo weigert zodra er iets van de gebruiker verloren zou gaan, en een nieuwe actie leegt de redo-lijst.
- meer manifesten en lockfiles
  Roadmap-punt 104 vraagt om meer pakketcontrole. Dit is het eerste, volledig offline deel: de controle leest meer manifesten en lockfiles, en de smell voor namen die op een bekend pakket lijken is uitgebreid.
- Claude stelt splitsing voor
  Roadmap-punt 105: in de splitsdialoog kan de gebruiker Claude een verdeling van de wijzigingen in logische commits met berichten laten voorstellen. De aanvraag volgt het bestaande preview- en redactiepatroon in internal/assistant (PreviewSplit/SendSplit).
- pixeldiff voor schermfoto's
  Roadmap-punt 102, eerste deel: alleen een pixeldiff tussen de schermfoto's van voor en na een wijziging, met de veranderde vlakken gemarkeerd.
- Roadmap: wensenlijst 101-110 als voorstellen
- Claude-instellingen: twee kolommen, schakelaars per groep (D40)
- Projectinstellingen voor Claude toevoegen
- Sneltoetsen: twee kolommen, toetskapjes, knoppen pas bij aanwijzen (D39)
- secretscan-tests bijgewerkt
  De branch bevat één commit die alleen internal/secretscan/secretscan_test.go aanpast (+6 -5 regels). Voor deze wijziging zijn geen verzoek van de gebruiker en geen rapport van de agent vastgelegd.
- v0.52.0 voorstel
  Routinematige release-voorbereiding voor v0.52.0; het voorstel staat in docs/release-v0.52.0.md. De release-notes tonen nu uitleg bij de drie regels, afgekapt op hele zinnen, zodat lange tekst niet midden in een zin stopt. Er is geen verzoek van de gebruiker vastgelegd voor deze branch.
