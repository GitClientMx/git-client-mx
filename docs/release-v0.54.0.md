# Releasevoorstel v0.54.0

Opgesteld op 8 december 2026. Er is niets getagd, gepusht of gepubliceerd.

- Versie: **v0.54.0** (minor: nieuwe functies, vooral Azure DevOps)
- Vorige tag: v0.53.0, 41 commits geleden
- Te taggen commit: `cac90477021b34705eb0fe891cce05fae1f4ef4c` (`main`, gelijk aan `origin/main`)
- CI op die commit (origin, commit-status-API): **groen**, 5 van 5 geslaagd (CI-run 344 en de site, run 345).
- Codeberg en GitHub: `main` staat daar op `dd43ba65`. Codeberg meldt geen status voor de te taggen commit.

## Nakijken vóór het taggen

De gegenereerde notes worden openbaar en lezen niet overal goed:

- "maak de knop maar (voor removeVoice)" en "wanneer ik de applicatie opstart krijg ik…" zijn chatzinnen.
- "Azure over SSH werkt nu zonder v3" is onduidelijk: bedoeld is dat `v3` niet meer in de repositorynaam staat.
- Intern: twee keer "Claude-instellingen…", "main na releases…" en "notes zonder docs".

`release.yml` maakt de notes zelf; vervang de tekst na de run in de releases door die hieronder. Of Azure DevOps
tegen een echte organisatie is geprobeerd, heb ik niet nagegaan.

## Voorgestelde tekst

Wat er veranderd is sinds v0.53.0:

- Azure DevOps: CI-status, pipeline-runs en de log van een gefaalde taak.
- Azure DevOps: pull requests maken, lezen, bespreken, goedkeuren en mergen, met reviewers.
- Azure DevOps: work items als issues, repositories tonen en aanmaken, commit- en bestandspagina's openen op de
  website, en Across repositories.
- Azure DevOps over SSH: een SSH-adres hoort bij dezelfde repository als het HTTPS-adres, zonder `v3` in de naam.
- Spraakherkenning is weer te verwijderen bij Instellingen.
- Een verwijderde map (zoals een opgeruimde worktree) geeft niet meer bij elke start een fout.
- Een remote verhuizen verliest geen branches van de oude host, en het oude adres krijgt een vrije remotenaam.
- Controledialogen tonen leesbare foutmeldingen; versturen naar de AI stopt als het venster sluit.
- Publish: geen onterechte melding "origin is set", Push zonder remote opent Publish to…, en de kop van de tab
  Repository klopt tijdens het laden.

## Commando's

```sh
git tag -a v0.54.0 cac90477021b34705eb0fe891cce05fae1f4ef4c -m "Versie 0.54.0"
git push origin main
git push origin v0.54.0
git push codeberg main
git push codeberg v0.54.0
```

Het pushen van de tag naar `origin` start `release.yml`, en die publiceert vanzelf op Forgejo, Codeberg en GitHub.

## Gegenereerde notes (`go run ./cmd/release-notes -previous v0.53.0 -ref main`, ongewijzigd)

Wat er veranderd is sinds v0.53.0:

- Azure over SSH en Publish-fouten
  Azure over SSH werkt nu zonder v3: een SSH-adres verwijst naar dezelfde repository als het HTTPS-adres. De branch lost ook drie kleine fouten op rond Publish en de kop van de tab Repository.
- Claude-instellingen uitbreiden met recht voor rm
- Azure DevOps: Publish to… zet origin weer
- Azure DevOps: een reviewer met een spatie in de naam niet meer weigeren
- Azure DevOps issues en commitpagina's
  Azure DevOps-work-items verschijnen nu als issues, en commit- en bestandspagina's openen op de Azure DevOps-website. Across repositories werkt daarbij ook mee. Dat is de tweede stap na de eerdere Azure DevOps-ondersteuning op deze branch.
- Azure DevOps repositories tonen en aanmaken
  Azure DevOps-repositories kunnen nu worden getoond en aangemaakt, met een eigen token per organisatie. Het branch voegt de Azure-forge toe in internal/forge/azure_repos.go, koppelt die aan de forge-services en de accountinstellingen, en past de documentatie en de frontend-bindings aan.
- Azure DevOps pipeline-runs en taaklogs
  Azure DevOps toont nu pipeline-runs en de log van een gefaalde taak. Nieuw is internal/forge/azure_runs.go, met tests in azure_runs_test.go. azure.go is aangepast om de runs te gebruiken. Ook de functiepagina, de privacypagina, ONTWIKKELEN.md en ROADMAP.md zijn bijgewerkt.
- Azure DevOps CI-status en pull requests
  Azure DevOps-repositories konden nog geen CI-status en pull requests tonen. Deze branch voegt het toe in drie stappen: de CI-status van een commit lezen, pull requests maken, lezen en in de lijst tonen, en erop reageren, goedkeuren, mergen en reviewers instellen.
- Claude-instellingen uitbreiden met rechten en opschoning
- maak de knop maar (voor removeVoice)
- codereview-issues #87-#95 opgelost
  Op verzoek de codereview-issues #87 t/m #95 opgelost, beginnend met de bugs. Elk issue staat in een eigen commit met gerichte tests; de volledige testrun kwam pas aan het eind.
- main na releases ook naar remotes zetten
  Het verzoek was om beide remotes te synchroniseren en de release-workflow ook main te laten pushen naar Codeberg en GitHub.
- wanneer ik de applicatie opstart krijg ik…
- notes zonder docs
  Release-notes slaan merges en commits over die alleen docs/ of frontend/bindings/ raken, zodat die niet in de release-notes terechtkomen. De agent heeft dat filter in internal/releasenotes toegevoegd, met tests.
