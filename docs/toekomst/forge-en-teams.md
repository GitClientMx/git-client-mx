# Forge en teams

Hier alleen wat 26 nog open laat staan of wat daar logisch op volgt. Het uitgangspunt blijft: de
app kiest een adapter aan de remote (`internal/forge`) en laat weg wat een forge niet kan.

## 54. CI-fout van de forge naar de agent

**Probleem.** De lokale wachtrij (20 tot 22) test een branch en geeft de fout door. Maar op een
team-repository draait de echte CI op de forge, en daar faalt iets wat lokaal slaagde. De gebruiker
kopieert de log met de hand naar de agent.

**Idee.** Bij een request of een commit met een rode CI-status in Historie of de cockpit
**Fix this CI failure**: de app haalt de logs van de falende job op, kapt ze in zoals
`queue_feedback.go` dat met testuitvoer doet (hoogstens 100 regels en 8 KB, zonder kleurcodes), en
stuurt dat als opdracht naar de agent van die branch, in de terminal van de app, via het klembord
of via de MCP-leestool `get_queue_feedback`. Daarna zet de agent zich weer in de rij.

**Sluit aan op.**
- `feedbackParts` in de wachtrij is al een lijst bouwstenen per soort bevinding; CI-logs worden er
  één bij. `TerminalService.submit` weet hoe hij een opdracht veilig plakt (22).
- `internal/forge` doet nu alleen `CIStatus` en `CreatePullRequest`; het opvragen van een
  job-log komt erbij als nieuwe, optionele interface (zoals `PullRequester`), zodat een adapter hem
  mag weglaten. Per forge is dat anders: GitHub-checks en logs, GitLab-jobtraces, Forgejo-runs.

**Eerste stap.** Eén forge (de eerste waar jij op werkt) en alleen de log van de eerste falende
job.

**Risico.** Logs bevatten geheimen. De bestaande `redact`-laag in `internal/assistant` moet er
overheen, ook als de log alleen naar een lokale agent gaat.

## 55. Een bestaande pull request volgen en reviewen

**Probleem.** De cockpit maakt een request (26, fase 2), maar kent hem daarna niet meer: geen
status, geen reviewopmerkingen, geen "klaar om te mergen". Een request opzoeken en openen staat als
*nog open* in 26.

**Idee.** Bij een worktree en een branch de request die erbij hoort: titel, status, reviewers,
checks en de openstaande opmerkingen, in een zijpaneel. Opmerkingen op een regel komen in de diff
te staan (zoals de review-bevindingen van Claude al kunnen). **Send comments to agent** zet ze om
in één opdracht, net als bij 22.

**Sluit aan op.** `forge.PullRequester` en `ForgeService.PullRequestSupport`. Een nieuwe interface
`RequestReader` zodat een adapter alleen levert wat hij kan.

**Eerste stap.** De request vinden en zijn status tonen (en openen in de browser). Opmerkingen in de
diff is de tweede stap; aan een request reageren of hem mergen is bewust niet nodig: dat doet de
gebruiker op de forge.

**Risico.** Groot, omdat het per forge een eigen model is (reviews, threads, conceptstatus). Beperk
het tot lezen.

## 56. Issues koppelen

**Probleem.** Commitberichten en branchnamen noemen issues (`#123`, `PROJ-45`); in de app zijn
het gewone tekst.

**Idee.** Herken het patroon, maak het klikbaar naar de issue op de forge, en toon de titel en de
status in de tooltip. **New agent from issue…**: de titel en de beschrijving van de issue worden de
opdracht (43). Het commitbericht kan het nummer voorstellen uit de branchnaam.

**Sluit aan op.** `forge.Parse` kent de host en het pad; een issue-URL is een pad erbij. Voor
trackers buiten de forge (Jira, Linear) een instelling met een URL-sjabloon: alleen klikbaar,
zonder API.

**Eerste stap.** Klikbaar maken met een sjabloon; titels ophalen is daarna een adapter erbij.

## Wat hier ook kan, maar later

- **Eigen tokens per host** en een forge zelf kiezen in Instellingen: staat al in 26.
- **Een lijst van je repositories bij de forge** in Clone… (27).
- **De signing key bij de forge zetten** (37).
- **Labels en reviewers meegeven** bij het maken van een request.
