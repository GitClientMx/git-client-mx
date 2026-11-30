# Meldingen als toast: inventaris

Stand van 30 november 2026. Op branch `feat/toasts` staat een `ToastStore`
(`frontend/src/app/core/state/toast-store.ts`) met `error()`, `failure()` en `success()`, getoond
rechtsonder boven de statusbalk door `ToastViewport` (`frontend/src/app/shared/ui/toast-viewport.ts`),
zoals in docker-desktop-mx. Dit document zegt welke meldingen naar een toast gaan, welke niet, en wat
er nog moet gebeuren.

Alle paden hieronder zijn relatief aan `frontend/src/app/`.

## De regel

Dezelfde grens als in docker-desktop-mx:

- **Toast**: een *gebeurtenis*. Een klik die net mislukte of lukte, zonder knop om het op te lossen,
  niet aan een veld gebonden en niet in een dialoog die openblijft. Fouten blijven staan tot je ze
  sluit; successen verdwijnen na vijf tellen.
- **Blijft staan**: een *toestand*. Een lijst die niet laadt (in het vlak van de inhoud), een fout in
  een veld of in een open dialoog (daar probeer je opnieuw), een fout met een knop die het oplost
  (Ask Claude, Stash and retry, Sign in again, Fix identity), een lopende operatie of een conflict.
- In een dialoog: lukt het, dan sluit de dialoog en zegt een succes-toast het. Mislukt het, dan blijft
  de fout in de dialoog.
- Een knop die zijn eigen label even in "Copied" verandert, blijft zo: dat is al de bevestiging, en
  docker-desktop-mx doet het ook (`compose-file-dialog.ts`).

## Hoe

- `ToastStore.failure(error, title?)` zet een fout van de backend om: de melding via `describeError`,
  wat git of de forge zei als `detail` (klein, `mono selectable`, scrollend).
- `ToastStore.outcome({ message, failed })` voor een uitkomst die zelf zegt of hij mislukte, zoals die
  van een actie op de forge.
- `CopyText.copy(text, what)` kopieert en zegt "Copied …" of "Could not copy … to the clipboard".
- `new ActionState(inject(ToastStore))`: een store met `ActionState` stuurt zijn fouten dan naar een
  toast in plaats van naar `error`. Zo gaan de stores van groep 1 om.
- In tests: `lastErrorToast()`, `lastErrorText()`, `lastSuccessText()`, `successToasts()` en `messageOf(code)`
  uit `testing/toasts.ts`.

## 1. Fouten met alleen Close: gedaan

Deze staan nu als toast; hun banner, `actionError` en `dismissError` zijn weg.

| Was | Store |
| --- | --- |
| de vier banners op Worktrees | `WorktreeStore`, `ForgeStore`, `SemanticStore`, `MergeQueueStore` (via `ActionState`) |
| de banner op de Repository-tab | `ForgeStore` |
| de banner van Release op Branches | `ReleaseStore` |
| de fout van Take, Restore, Rewind en Delete (Lost & found, de tijdlijn van een worktree) | `SnapshotStore` |
| Lock, Unlock, LFS pull/push | `LfsLockStore` |
| Sync address | `SubmoduleStore` |
| een terminal sluiten | `TerminalStore` |
| Undo, met de uitleg bij `undo_blocked` | `UndoStore` |
| Open in editor bij Search in files | `features/search/search-preview.ts` |
| Ask Claude for a resolution, en "The result has changed in the meantime" | `ConflictStore`, `features/changes/conflict-panel.ts` |
| Suggest rules en een notitie verwijderen in de leerlus | `LessonStore` |
| de acties op een gevonden geheim | `features/changes/secret-warning.ts` |
| een repository openen (ook bij het herstellen van de tabs) | `RepositoryStore` |
| de zeven modale OK-dialogen van Copy, Save en Apply patch | `features/patches/patch-actions.ts` |

Wat daarmee ook opgelost is:

- **Secret warning**: een mislukte *Turn them on again* was onzichtbaar, want `problem` stond alleen
  binnen `@if (findings().length > 0)`.
- **Repository openen**: de app ging naar het startscherm alleen om de fout te laten zien
  (`features/shell/repository-menu.ts`, `features/palette/commands.ts`). Nu blijf je waar je was, en een
  repository die niet opent vanuit Across, Search of Worktrees zegt het nu ook; voorheen zag je daar niets.

**Bisect** (`BisectStore.error`) stond in groep 1, maar hoort er niet in: dezelfde fout komt ook in de
banner van History, met Stash and retry en Ask Claude. Hij blijft staan (zie 4). Wel staat hij nu twee
keer in beeld als de bisect-balk en History allebei zichtbaar zijn.

## 2. Succesmeldingen: gedaan

Wat een klik deed, staat nu als succes-toast; wat binnen dezelfde melding misging, als fout-toast.
De `notice`-signalen, `announce()`, `dismissNotice()` en de bijbehorende blokken zijn weg.

| Was | Nu |
| --- | --- |
| "Popped", "Applied", "Stashed, … succeeded" | succes; een conflict na terugzetten is een fout-toast (`StashStore`) |
| "Undone: X." | succes (`UndoStore`); de undo-balk toont alleen nog het aanbod |
| "Snapshot taken.", "Restored …", "Rewound …", "The snapshot was deleted." | succes (`SnapshotStore`), ook in de tijdlijn van een worktree |
| "Deleted X here and on origin.", "Deleted N branches." | succes; met branches die niet weg konden een fout-toast (`BranchStore`) |
| `WorktreeStore.notice` en `announce()` | de store en `worktree-actions.ts` kiezen per plek: succes (verstuurd, gekopieerd, gemaakt), fout (kopiëren mislukt, issue onleesbaar, rebase-conflict) |
| "Saved." in Forge tokens, Identity, Commit signing, Snapshots, de kleine dingen; de sleutel in Settings; "… is on the clipboard" | succes, met wat er bewaard is ("Saved the forge tokens.") |
| de meldingen van de browse-dossier, de vraag-, conflict- en terugzet-dossier | succes of fout per melding; de beslisbalk toont weer alleen zijn vaste hint |
| commentaar bij de diff, lokale review, gesprekken en de stand van een request | `ToastStore.outcome()`: de uitkomst zegt zelf of hij mislukte |
| "N folders of G could not be opened" bij Open all | fout-toast; de melding op de pagina zag je nooit, want de app ging meteen naar de geopende repository |

Kopiëren met een knop of menu-item zegt het nu ook, via `CopyText` (`shared/ui/copy-text.ts`):
Copy hash (Blame, Browse, History, Lost & found), Copy name (Branches), Copy path (een repository-tab),
de Command log, het bisect-log en Copy as patch. Stil blijven: kopiëren in de merge-editor, de
terminal en het tekstmenu (zoals Ctrl+C overal), en knoppen die hun label even in "Copied" veranderen.

Een melding in een open dialoog blijft daar: "Copied. Nothing was run." in het merge-dossier
(`features/worktrees/branch-secrets.html`) en de meldingen in de gezondheidsdialoog.

## 3. Laad- en actiefout gesplitst: gedaan

Hier deelde een laadfout (toestand) hetzelfde signaal met de fout van een klik (gebeurtenis). Nu
blijft de laadfout staan waar hij stond, en komt de fout van een klik als toast.

| Waar | Blijft staan | Wordt een toast |
| --- | --- | --- |
| Branches, git-flow | een ongeldige git-flow-configuratie | Initialize, Start, Finish (`GitFlowStore`) |
| browse-dossier | het dossier dat niet laadt | Open in editor, Restore, Save a copy, Copy |
| Command log | het log dat niet te lezen is | Clear log |
| HTTPS logins, SSH keys | de lijst die niet laadt | Remove |
| Repository groups | de groepen die niet laden | New, Rename, Remove, mappen toevoegen of weghalen, Fetch (`GroupStore`) |
| Routines, takenwachtrij | de lijst die niet laadt | Run now, Start, bewerken, ook een routine die de planner zelf start |
| Notifications, Startup | de instellingen die niet laden | het vinkje |
| Updates | — (installeren en de releasepagina: in de update-dialoog) | Check now en het vinkje; de foutregel op de instellingenpagina is weg |
| Agent notes | de notities die niet laden | Shared, Import CLAUDE.md, Save, Delete; het formulier houdt zijn tekst |
| Settings, MCP | de stand die niet laadt | Save, de vinkjes, Copy, Renew token |
| Settings, API-sleutel | een sleutel die Anthropic afwijst, bij het veld | Delete, het model, de vinkjes en elke andere fout (via `report` van `ActionState`) |
| Claude in de app | een vraag die niet aankwam (hij staat weer in het invoerveld), de status | een plan goedkeuren of afwijzen, Restore point |
| Leesvolgorde | de volgorde die niet laadt | Ask why, Mark all read, afvinken |

Opgeloste bugs:

- **Autostart**: een laadfout was nooit te zien; de melding stond binnen `@if (status())`. Nu staat hij
  in de `@else` ervan.
- **Leesvolgorde**: een mislukt vinkje heette "The reading order could not be loaded". Nu is het een
  toast met de echte reden.

Bewust niet gesplitst: `OperationStore.error` op Worktrees, want op Branches heeft dezelfde fout Stash
and retry en Ask Claude.

## 4. Laten zoals het is

- Laadfouten in het vlak van de inhoud: lijsten, diffs, details.
- `BisectStore.error`: kan door lokale wijzigingen komen, en History biedt dan Stash and retry aan.
- Fouten in een open dialoog of formulier, en veldvalidatie: commit-paneel, clone, nieuwe repository,
  publish, rebase-editor, de merge-dossier-dialoog, de instellingenformulieren.
- Banners met een knop die het oplost: `features/sync/sync-error.ts`, `features/changes/changes-page.html`,
  `commit-panel.html:243`, `features/branches/branches-page.html:78,89`, `features/history/history-page.html:197`,
  `features/lost-found/lost-found-page.html:59`, `features/stash/stash-notice.ts:16`.
- Lopende operaties en conflicten: de operation-bar, de bisect-run, de CI-balk van een release.
- `features/sync/sync-bar.html:69`: "Fetched", "Pushed" verdwijnt na vier tellen vanzelf en staat
  compact naast de knoppen. Als toast bij elke fetch wordt het druk; houden zoals het is.
- `features/repository/repository-page.html:57`: "Created issue #N." heeft een knop "Open it on …".
  Een toast heeft (nog) geen actieknop.
- `features/worktrees/attempt-group.html:67`, `features/review/round-diff.ts:171`: de fout staat waar
  het resultaat had moeten staan.
- De meldingen in de gezondheidsdialoog (`features/health/health-view.ts:143`, `maintenance-panel.ts:138`).

## Twijfel, met een keuze

- **Conflicten na stash pop of chain rebase**: de tekst is eenmalig en het conflict zelf staat al in
  Changes en de operation-bar. Gekozen: een fout-toast, die blijft staan (gedaan met groep 2).
- **"You have the latest version."** (`features/update/update-settings.ts:36`): ook gezet door de
  automatische controle, en blijft als status staan. Laten.
- **De suggestiefouten in het commit-paneel** (`commit-panel.html:87,179`): staan in het formulier waar
  je opnieuw probeert. Laten.

## Volgorde

1. ~~`detail` in de toast.~~ Gedaan.
2. ~~Groep 1.~~ Gedaan.
3. ~~Groep 2.~~ Gedaan.
4. ~~Groep 3.~~ Gedaan, met de bugs in autostart en de leesvolgorde.
