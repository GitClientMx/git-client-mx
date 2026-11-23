# Tab "Repository": acties, issues en pull requests op één plek

Opdracht van 23 nov. 2026, vastgelegd vóór de bouw. Dit is de opdracht in de woorden van de
eigenaar, plus de aanpak die daaruit volgt. Onderaan staat wat nog onderzocht moet worden.

## 1. De opdracht (letterlijk)

> ik wil een extra tab "Repository", deze hoeft niet altijd in beeld te staan. Ik wil dat het de
> laatste 15 actions toont (codeberg, github en gitlab), luistert naar issues en pull request.
> Wanneer er iets gepushed wordt monitor de workflow. Een deel hebben we al denk ik, maar een
> fatsoenlijke module van die, gebruikt maakt van wat er al is. (Refactoring is altijd goed).
> Houd rekening met de nieuwe layout en filosofie.

## 2. Eisen

| # | Eis | Toelichting |
|---|---|---|
| 1 | Extra tab "Repository" | Niet altijd in beeld: de gebruiker kan hem openen en sluiten |
| 2 | Laatste 15 actions | Van Codeberg, GitHub en GitLab (en Forgejo, zie 3) |
| 3 | Luistert naar issues en pull requests | Wijzigingen verschijnen zonder handmatig verversen |
| 4 | Monitort de workflow na een push | Na een push de bijbehorende run volgen tot die klaar is |
| 5 | Hergebruik wat er al is | Eerst in kaart brengen, dan een nette module eromheen |
| 6 | Refactoring is welkom | Dubbele of verspreide forge-code samenbrengen |
| 7 | Nieuwe layout en filosofie | Zie `PLAN.md` en `ONTWERPTAAL.md`; geen eigen stijl introduceren |

## 3. Uitgangspunten

- **Forge-neutraal.** Geen voorkeursforge: de forge wordt herkend aan de remote-URL (GitHub,
  GitLab, Forgejo, Codeberg). Eén interface, per forge een adapter.
- **Geen kosten- of tokenregistratie.** Alleen status, duur en uitkomst van runs.
- **Uitbreiden vóór bijbouwen.** `internal/forge` heeft al adapters (`adapters.go`), CI-logs
  (`ci_log.go`), Forgejo Actions (`forgejo_actions.go`) en releases (`releases.go`). De nieuwe
  module bouwt daarop voort in plaats van ernaast.
- **Tab op verzoek.** De tab hoeft niet permanent zichtbaar te zijn; hij verschijnt bij openen of
  wanneer er iets te melden is (bijvoorbeeld een lopende run na een push).

## 4. Aanpak in stappen

1. **Verkennen.** Wat doet `internal/forge` al, welke Angular-code toont CI-status, hoe worden
   tabs en panelen in de nieuwe layout opgebouwd, en is er al een pollmechanisme of eventkanaal.
2. **Contract.** Eén forge-neutrale interface vastleggen: `ListRuns(limit)`, `ListIssues`,
   `ListPullRequests`, `WatchRun`. Vastleggen vóór de adapters worden aangepast.
3. **Backend.** Adapters voor GitHub en GitLab toevoegen naast de bestaande Forgejo/Codeberg;
   bestaande code erachter laten schuiven waar dat dubbel werk scheelt.
4. **Monitoring.** Na een push de run opsporen op commit-SHA en pollen tot de status eindigt.
   Backoff bij rate limits; stoppen als de tab of de repo sluit.
5. **Frontend.** Tab "Repository" in de bestaande layout, met een lijst van de laatste 15 runs,
   issues en pull requests. Hergebruik bestaande componenten voor status en lijsten.
6. **Tests.** Per adapter tegen een nepserver (geen echte netwerktoegang of echte
   inloggegevens in tests); frontend met de bestaande testopzet.
7. **Handleiding.** Een pagina in `site/` bij de feature, zoals bij elke andere functie.

## 5. Nog te onderzoeken

- Welke forges ondersteunt `internal/forge` nu werkelijk, en tot waar?
- Bestaat er al polling of een eventkanaal naar de frontend dat hergebruikt kan worden?
- Hoe krijgen GitHub en GitLab hun authenticatie (token uit de bestaande instellingen)?
- Hoe vaak mag er gepold worden zonder rate limits te raken, per forge?
- Waar hoort de tab in de layout, en hoe past "niet altijd in beeld" bij de bestaande tabs?

## 6. Status

Nog niets gebouwd. Volgende stap: verkenning (stap 1) en de bevindingen hier onder sectie 5
invullen.
