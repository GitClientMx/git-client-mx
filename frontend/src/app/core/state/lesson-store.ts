import { DestroyRef, Injectable, computed, inject } from '@angular/core';

import { Backend, BackendEvent, ChangeKind, LessonEvent, LessonList, Rule } from '../wails/backend';
import { describeError } from '../wails/error-messages';
import { ActionState } from './action-state';
import { ChangesStore } from './changes-store';
import { SentGate, sendGated } from './prompt-gate';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';
import { onRepositorySwitch } from './on-repository-switch';
import { Resource } from './resource';

/** Het bericht van de commit die een regel in CLAUDE.md zet. */
export const RULES_COMMIT_MESSAGE = 'Add rules from rejected agent work to CLAUDE.md';
/** Het bericht voor een regel die de gebruiker zonder notitie schreef. */
export const OWN_RULE_COMMIT_MESSAGE = 'Add a rule to CLAUDE.md';

/**
 * De regels (`LessonService` in Go): wat onder de kop van de app in CLAUDE.md staat, en de notities over het werk van agents
 * waar nog geen regel van gemaakt is. Claude formuleert alleen op verzoek (`phrase`). Pas als de gebruiker erom vraagt,
 * zet `add` de regel in CLAUDE.md (met een snapshot vooraf, zoals elke patch) en commit hem desgewenst, alleen dat bestand.
 */
@Injectable({ providedIn: 'root' })
export class LessonStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly toasts = inject(ToastStore);

  private readonly list = new Resource<LessonList | null>(null);
  private readonly action = ActionState.toasting(this.toasts);
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** De notities zonder regel, de nieuwste eerst. */
  readonly events = computed<LessonEvent[]>(() => this.list.value()?.notes ?? []);
  /** De regels in CLAUDE.md, in de volgorde van het bestand. */
  readonly rules = computed<Rule[]>(() => this.list.value()?.rules ?? []);
  /** Of er een regel wordt toegevoegd of een notitie wordt weggehaald. */
  readonly busy = this.action.busy;

  constructor() {

    onRepositorySwitch(this.root, () => {
      this.list.reset();
      this.action.reset();
      void this.load();
    }, { whenOpen: () => void this.load() });

    // Een afwijzing haalt de branch uit de rij en meldt dat; dan is er ook een notitie bij.
    const stop = this.backend.on(BackendEvent.MergeQueueChanged, () => void this.load());

    inject(DestroyRef).onDestroy(stop);
  }

  /** Leest opnieuw; een fout laat de oude lijst staan. */
  async load(): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    // Bijzaak: een fout wordt niet getoond.
    await this.list.load(() => this.backend.lessons(root));
  }

  /** Haalt één notitie weg. */
  async remove(event: LessonEvent): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => this.backend.removeLesson(root, event.id), { after: () => this.load() });

    return result.ok;
  }

  /**
   * Laat Claude van `note` een regel maken. Geeft de regel, leeg als er niets te leren viel, en `null` als de gebruiker het
   * versturen annuleerde. Een fout gaat naar de aanroeper: de dialoog toont hem bij de knop.
   */
  async phrase(note: string, gate?: SentGate): Promise<string | null> {

    const root = this.root();

    if (root === null) {
      return null;
    }

    // Vraagt de repository om bevestiging vooraf (nice 72), dan toont `gate` eerst wat er naar Claude gaat.
    const suggestion = await sendGated(this.backend, root, gate, {
      preview: () => this.backend.previewRules(root, note),
      send: (id, excluded) => this.backend.sendRules(root, id, excluded),
      direct: () => this.backend.suggestRules(root, note),
    });

    return suggestion?.rule ?? null;
  }

  /**
   * Zet `rule` in CLAUDE.md, als patch met een snapshot vooraf en een regel in Undo. Met `commit` commit hij daarna alleen
   * dat bestand; staat er al iets anders gestaged, dan zou dat meegaan, en dan voegt de app de regel alleen toe. `note` is
   * de tekst van de notitie waaruit de regel kwam en `event` haar id: die verdwijnt dan van het bord. Leeg is een regel die
   * de gebruiker zelf schreef.
   *
   * Het gaat in drie stappen, elk met een eigen uitkomst: toevoegen, onthouden, committen. Mislukt de commit, dan staat de
   * regel er al en is hij onthouden: opnieuw proberen zou hem er twee keer in zetten, dus de gebruiker commit hem zelf.
   *
   * @returns of de regel in CLAUDE.md staat
   */
  async add(rule: string, note: string, commit: boolean, event = ''): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    let file = '';
    let others = 0;
    const result = await this.action.run(async () => {
      const proposal = await this.backend.ruleDiff(root, rule);

      file = proposal.file;

      if (commit) {
        const status = await this.backend.status(root);

        others = status.files.filter((item) => item.staged !== ChangeKind.ChangeNone && item.path !== file).length;
      }

      await this.backend.applyPatch(root, { text: proposal.diff, file: '' }, { threeWay: false, commit: false });
    }, { after: () => this.changes.refresh() });

    if (!result.ok) {
      return false;
    }

    // Pas na het toevoegen: alleen een regel die echt in CLAUDE.md staat, wordt onthouden. En vóór de commit: de regel
    // staat er dan al, wat de commit ook doet.
    const adopted = await this.action.run(() => this.backend.adoptRule(root, rule, note, event), { report: () => false, after: () => this.load() });

    if (!adopted.ok) {
      this.toasts.error(`Added the rule to ${file}, but the app could not record it: ${describeError(adopted.error)} Its note stays on the board.`);
    }

    if (commit && others === 0) {
      const committed = await this.action.run(async () => {
        await this.backend.stage(root, [file]);
        await this.backend.commit(root, note === '' ? OWN_RULE_COMMIT_MESSAGE : RULES_COMMIT_MESSAGE, false);
      }, { report: () => false, after: () => this.changes.refresh() });

      if (!committed.ok) {
        this.toasts.error(`Added the rule to ${file}, but the commit failed: ${describeError(committed.error)} Commit it yourself in Changes.`);

        return true;
      }
    }

    if (commit && others === 0) {
      this.toasts.success(`Added the rule to ${file} and committed it.`);
    } else if (commit) {
      this.toasts.success(`Added the rule to ${file}. Other files are staged, so commit it yourself in Changes.`);
    } else {
      this.toasts.success(`Added the rule to ${file}. Review and commit it in Changes.`);
    }

    return true;
  }

}
