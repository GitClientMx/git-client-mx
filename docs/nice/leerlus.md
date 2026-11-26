# Leerlus: de app wordt beter van elke review

De wachtrij (20 tot 22), de agent-smells (21) en het dossier (24) leggen vast wat er met het werk
van een agent gebeurt. Wat ze nu weggooien, is wat *de gebruiker daarvan vond*. Elke afwijzing, elke
herstelronde en elke handmatige correctie is informatie die de volgende agent beter had kunnen
maken. Hier wordt die informatie bewaard en teruggegeven.

## 62. Afwijzingen worden regels

**Probleem.** Je corrigeert een agent drie keer op hetzelfde ("gebruik de logger, niet
`fmt.Println`"). Je zet het in CLAUDE.md, als je eraan denkt. Meestal denk je er niet aan, en de
volgende agent maakt dezelfde fout.

**Idee.** De app noteert gebeurtenissen die zeggen "dit ging niet goed": een afgewezen branch in de
wachtrij (**Reject** met een reden), een smell die de gebruiker niet wegklikte (21), een
herstelronde (22), en de opmerkingen die met Send to agent zijn doorgestuurd (55, en 65). Een lokale
store per repository houdt ze bij, met de bestanden en de tekst van de correctie. Op een rustig
moment (na een merge, of op verzoek via **Suggest rules…**) stuurt de app de herhalende
gebeurtenissen naar Claude en vraagt: welke regels zou een agent moeten volgen om dit niet meer te
doen? Het antwoord is een **diff op CLAUDE.md** (of de `.claude/`-regels), met per regel de
gebeurtenissen die erachter zitten. De gebruiker neemt over, past aan of verwerpt.

**Sluit aan op.**
- `QueueItem` en de rondes (`queue_rounds_test.go`) bewaren al dat er een herstelronde was en
  waarom. Daar komt de reden van een afwijzing bij.
- De bewaking van grenzen (25) leest al een bestand per repository; CLAUDE.md is hetzelfde soort
  bestand.
- `internal/redact` gaat over alles wat naar Claude gaat (72).

**Eerste stap.** Een vrij tekstveld bij **Reject** en bij Send to agent, plus de lijst van
gebeurtenissen per repository. Zonder Claude: gebeurtenissen met dezelfde smell of hetzelfde bestand
groeperen en tonen als "kandidaat-regel". Het voorstel van Claude komt daarna.

**Risico.** Regels die te specifiek zijn ("niet in `foo.go` zo") vervuilen CLAUDE.md. Daarom zegt de
prompt aan Claude: alleen een regel als hij in minstens drie gebeurtenissen zit, en elke regel
krijgt zijn bronnen. De app schrijft nooit zelf naar CLAUDE.md; het blijft een diff die de
gebruiker in Changes ziet en commit.

**Status (21 nov. 2026).** De eerste stap en het voorstel van Claude zijn gebouwd.
- *Reject… en Note…* op een kaart in de wachtrij (`MergeQueue.Reject` en `NoteRound`): een vrij
  tekstveld; Reject haalt de branch uit de rij (de branch en worktree blijven) en noteert de reden
  (mag leeg), Note noteert bij een herstelronde wat de agent verkeerd deed. Elke gebeurtenis bewaart
  de bestanden van de branch en de soorten smell. `lessons.go` en `settings.LessonEvent`; de store
  staat lokaal per repository in de instellingen (hoogstens 300).
- *Kandidaat-regels:* `LessonsOf` groepeert met vaste patronen op dezelfde smell of hetzelfde
  bestand (vanaf twee gebeurtenissen); vanaf drie staat een groep op "enough for a rule". De lijst
  staat onder de wachtrij op de pagina Worktrees (`app-lessons`).
- *Suggest rules…* (`assistant.SuggestRules`): alleen de groepen van minstens drie gebeurtenissen,
  de tekst door `redact.Secrets`, met de bestaande CLAUDE.md. Claude geeft regels met bronnen; de
  app laat een regel vallen met minder dan drie bestaande bronnen en maakt zelf de unified diff.
  De UI toont de diff en kan hem kopiëren; de app schrijft nooit naar CLAUDE.md.
- *Bewust nog niet:* smells die de gebruiker niet wegklikte en opmerkingen van Send to agent (55,
  65) als gebeurtenis (er is daar nog geen tekst van de gebruiker om te noteren); `.claude/`-regels
  naast CLAUDE.md; een vast moment na een merge in plaats van op verzoek; de preview van wat naar
  Claude gaat (72).

**Status (26 nov. 2026, vervolg).** Drie gaten uit "bewust nog niet" zijn dicht (Forgejo-issue 56).
- *Een smell die niet wegging:* landt een branch in de wachtrij terwijl er smells in staan, dan noteert
  `Land` een gebeurtenis van soort `smell` (`recordLandedSmells`), met de bestanden en de soorten smell en
  zonder tekst. Ze telt mee in dezelfde groepen als een afwijzing.
- *Een opmerking bij Send to agent:* `LocalReviewService.Send` noteert de tekst van de verstuurde gesprekken
  als gebeurtenis van soort `comment`, met de bestanden waar ze bij staan (`RecordReviewLessons`).
- *`.claude/rules`:* Suggest rules leest de `.md`-bestanden in `.claude/rules` mee, zodat Claude geen regel
  voorstelt die er al staat. Het voorstel blijft een diff op CLAUDE.md; de app schrijft nergens.
- Beide nieuwe soorten staan in de prompt als zwakker bewijs dan een afwijzing met tekst.
- *Nog niet:* regels voorstellen op een vast moment na een merge (eerst vragen).

## 63. Promptbibliotheek per repository

**Probleem.** Sommige opdrachten werken steeds ("voeg een test toe die eerst faalt, dan de fix"),
andere eindigen steeds in een herstelronde. Je weet het onbewust, maar je hebt het nergens staan.

**Idee.** De taakrij (43) en New agent bewaren de opdracht bij elke branch. Als een branch landt of
wordt afgewezen, krijgt de opdracht een uitkomst: *gemerged zonder herstelronde*, *met N rondes*,
*afgewezen*. Een bibliotheek per repository toont opdrachten per uitkomst. Een goede opdracht is met
één klik een **sjabloon** (met `{plaats}`-velden), en New agent biedt de sjablonen aan. Claude kan
helpen een opdracht scherper te maken op basis van de afgewezen voorgangers: "deze opdracht noemt
geen testbestand; de drie vorige vergelijkbare werden afgewezen om ontbrekende tests."

**Sluit aan op.** De taakrij (43) en de opdracht die al bij een agent staat; de vragen in het
dossier (24).

**Eerste stap.** Alleen bewaren en tonen: opdracht, uitkomst, aantal rondes. Geen Claude, geen
sjablonen. Dat is genoeg om patronen te zien.

**Risico.** Uitkomsten zeggen weinig over kleine steekproeven. De bibliotheek toont aantallen en
doet geen uitspraken ("dit is de beste opdracht").

**Status (22 nov. 2026).** De eerste stap is gebouwd, zonder Claude.
- *Bewaren:* `CreateAgents` (New agent en Start in de taakrij) legt per branch de opdracht vast, door
  `redact.Secrets` en op hoogstens 2000 tekens; de sessie van Claude Code (SessionStart) vult het
  model aan. Land in de wachtrij zet de uitkomst op "merged" met het aantal herstelrondes (het
  aantal testrondes min de eerste); Reject zet hem op "rejected". De wachtrij zelf gedraagt zich
  hetzelfde. Lokaal in de instellingen (`settings.PromptRecord`), hoogstens 200 per repository.
  `prompt_library.go`.
- *Tonen:* `app-prompt-library` op de pagina Worktrees, onder de leerlus: aantallen per uitkomst als
  filterknoppen, de lijst met opdracht, uitkomst, model en datum, en onder vijf afgeronde opdrachten
  de tekst "Too little data". **Use as template** opent New agent met de tekst; `{plaats}`-velden
  blijven staan, zijn in de lijst gemarkeerd en New agent noemt ze.
- *Bewust nog niet:* Claude die een opdracht scherper maakt; een uitkomst voor een branch die buiten
  de wachtrij gemerged wordt (die blijft "open" tot hij vergeten wordt); een eigen pagina.

**Status (26 nov. 2026, vervolg).** Een branch buiten de wachtrij (Forgejo-issue 57): bij elke `List` kijkt
`reconcile` (`prompt_outside.go`) of de tip van een open opdracht in `main` zit. Zo ja, dan wordt de
uitkomst "merged" met de vlag `Outside`: het aantal herstelrondes is niet bekend, dus het telt als afgerond
maar niet als "zonder herstelronde" (eigen teller en filter "Outside the queue"). Een verse branch zonder
eigen commit staat ook "in main"; daarom bewaart de opdracht de tip bij het maken (`Base`) en telt een
branch pas als zijn tip daarvan verschilt.

## 64. Agent-profielen per soort taak

**Probleem.** Welke instelling of welk model je voor welke taak kiest, is gevoel.

**Idee.** Naast de opdracht (63) bewaart de app met welk model en welke instelling de agent liep en
wat de uitkomst was. Een overzicht toont per soort taak (de gebruiker labelt, of Claude stelt een
label voor: refactor, test, UI, migratie) hoe vaak een branch zonder rondes landde. Bij New agent
staat een suggestie: "voor migraties landde model X vaker zonder herstelronde." Geen kosten of
tokens, alleen uitkomst.

**Sluit aan op.** De cockpit (16) kent het model en de instellingen van elke terminal; best-of-N
(23) levert van nature vergelijkbare pogingen.

**Eerste stap.** Een kolom "model" in de bibliotheek van 63.

**Risico.** Schijnzekerheid bij kleine aantallen. Toon het aantal en zeg "te weinig om te zeggen"
onder een drempel.

**Status (22 nov. 2026).** De eerste stap is gebouwd: de kolom "model" staat in de bibliotheek van
63 (uit de SessionStart-hook van Claude Code; "model unknown" als hij het niet meldde). Een label per
soort taak, het overzicht per label en de suggestie bij New agent zijn er nog niet.

**Status (22 nov. 2026, vervolg).** Het label, het overzicht en de suggestie staan.
- *Label:* `settings.PromptRecord.Label`, in dezelfde store en met dezelfde limieten. De gebruiker kiest
  of typt het in New agent (veld "Kind of task", met refactor, test, ui, migration, bugfix, docs als
  voorstel) en wijzigt het in de bibliotheek (veld bij elke opdracht; `PromptService.SetLabel`). Het
  gaat door `NormalizeLabel`: kleine letters, witruimte samengevoegd, `redact.Secrets`, hoogstens 30
  tekens. Geen Claude en geen automatisch raden. `prompt_labels.go`.
- *Overzicht:* "By kind of task" in de promptbibliotheek: per label het aantal opdrachten en hoeveel van
  de afgeronde zonder herstelronde landden, en per bekend model hetzelfde. Onder `MinPromptSample`
  (5) afgeronde opdrachten, per label en per model, staat er "too little data (n of 5 finished)".
  Geen woord als "beste".
- *Suggestie:* bij New agent, als het gekozen label genoeg gegevens heeft: het model met het hoogste
  aandeel zonder herstelronde onder de modellen met minstens 5 afgeronde opdrachten, en minstens één
  zonder herstelronde: "For migration, opus landed without a repair round in 4 of 5." Altijd met de
  aantallen, nooit een voorschrift; zonder genoeg gegevens staat er niets.
- *Nog niet:* een label voorstellen door Claude (eerst vragen).

**Status (26 nov. 2026, vervolg).** Forgejo-issue 58.
- *De drempel* is instelbaar per repository (`PromptService.SetMinSample`, 1 tot 100, 0 is de standaard 5;
  `settings.PromptSamples`). Hij geldt voor de bibliotheek, de labels, de modellen en de suggestie, en staat
  als veld "Threshold" onder "What it tells you".
- *Een branch buiten de app:* `PromptService.AddBranch` zet een lokale branch met een label in de
  bibliotheek; de opdracht zijn de commitberichten die niet in `HEAD` zitten (of het bericht van de tip).
  Landt de branch daarna buiten de wachtrij, dan pakt `reconcile` hem op.
