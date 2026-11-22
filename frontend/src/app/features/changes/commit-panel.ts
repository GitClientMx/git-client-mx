import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { AssistantStore, describeLocalProblem, describeProblem } from '../../core/state/assistant-store';
import { ChangesStore } from '../../core/state/changes-store';
import { CommitStore } from '../../core/state/commit-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { CommitMessage, OperationKind } from '../../core/wails/backend';
import { describeError, errorText } from '../../core/wails/error-messages';
import { SUMMARY_HARD_LIMIT, SUMMARY_SOFT_LIMIT, composeMessage, splitMessage } from '../../shared/commit-message';
import { Icon } from '../../shared/ui/icon';
import { AskClaude } from '../assistant/ask-claude';
import { sentGate, showSent } from '../assistant/sent-dialog';
import { IdentityFix } from '../credentials/identity-fix';
import { confirmAbsorb } from './absorb-dialog';
import { chooseFixupTarget } from './fixup-dialog';
import { confirm } from '../../shared/ui/confirm-dialog';
import { showReview } from './review-dialog';
import { SecretWarning } from './secret-warning';

/**
 * Het commitbericht en de commitknop, onder de bestandenlijst. Ctrl+Enter commit.
 *
 * Tijdens een merge rondt een commit de merge af, met het bericht dat git voorstelt als begin.
 * Tijdens een rebase, cherry-pick of revert gaat het verder via de balk bovenaan; git neemt dan
 * het bericht van de commit over.
 */
@Component({
  selector: 'app-commit-panel',
  imports: [AskClaude, IdentityFix, Icon, SecretWarning],
  templateUrl: './commit-panel.html',
  styleUrl: './commit-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommitPanel {

  protected readonly commits = inject(CommitStore);
  private readonly changes = inject(ChangesStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly operations = inject(OperationStore);
  protected readonly assistant = inject(AssistantStore);
  private readonly dialog = inject(Dialog);

  /** Zonder knop zet de pagina eromheen de commit zelf neer, zoals het Your work-dossier (met `submit`). */
  readonly showButton = input(true);

  protected readonly summary = signal('');
  protected readonly description = signal('');
  protected readonly amend = signal(false);

  protected readonly softLimit = SUMMARY_SOFT_LIMIT;
  protected readonly hardLimit = SUMMARY_HARD_LIMIT;
  protected readonly countTitle = `Ideally keep the summary under ${SUMMARY_SOFT_LIMIT} characters, and certainly under ${SUMMARY_HARD_LIMIT}.`;
  protected readonly length = computed(() => this.summary().trim().length);

  private readonly head = computed(() => this.repositories.repository()?.head ?? null);
  private readonly merging = computed(() => this.operations.operation()?.kind === OperationKind.OperationMerge);

  /** Tijdens een rebase, cherry-pick of revert commit je niet zelf. */
  protected readonly blocked = computed(() => this.operations.operation() !== null && !this.merging());
  /** Tijdens een bisect staat HEAD los op een oude commit: een commit daar raak je kwijt bij Stop. */
  protected readonly bisecting = computed(() => this.operations.operation()?.kind === OperationKind.OperationBisect);
  /** Amend kan alleen als er al een commit is, en niet midden in een merge. */
  protected readonly canAmend = computed(() => this.head()?.unborn === false && this.operations.operation() === null);
  readonly canCommit = computed(() => {
    if (this.length() === 0 || this.commits.committing() || this.changes.busy() || this.blocked()) {
      return false;
    }

    // Een merge mag zonder wijzigingen af, maar pas als elk conflict is opgelost.
    if (this.merging()) {
      return this.operations.conflicts() === 0;
    }

    return this.amend() || this.changes.staged().length > 0;
  });
  readonly buttonLabel = computed(() => {
    const head = this.head();

    if (this.commits.committing()) {
      return 'Committing…';
    }

    if (this.merging()) {
      return 'Commit merge';
    }

    if (this.amend()) {
      return 'Amend last commit';
    }

    return head?.detached === true || head === null ? 'Commit' : `Commit to ${head.branch}`;
  });

  /** Een fixup kan als er iets gestaged is en er niets loopt; bij Amend hoort de wijziging in de laatste commit. */
  protected readonly canFixup = computed(
    () => this.changes.staged().length > 0 && !this.blocked() && !this.merging() && !this.amend() && !this.commits.committing() && !this.operations.busy(),
  );

  protected readonly errorMessage = errorText(this.commits.error);
  /** Een hook stopte de commit: dan is er de uitvoer van de hook, en de keuze hem toch te maken. */
  protected readonly hookFailed = computed(() => this.commits.error()?.code === 'commit_hook_failed');
  /** Een voorstel kan als er iets gestaged is, en niet tijdens een rebase (de knop staat er alleen met een sleutel). */
  protected readonly canSuggest = computed(() => this.changes.staged().length > 0 && !this.blocked() && !this.commits.suggesting() && !this.commits.reviewing());
  protected readonly suggestErrorMessage = computed(() => {
    const error = this.commits.suggestError();

    if (error === null) {
      return null;
    }

    switch (error.code) {
      case 'assistant_problem':
        return describeProblem(error.detail.split(':')[0]);
      case 'assistant_local_problem':
        return describeLocalProblem(error.detail);
      case 'assistant_local_endpoint':
        return `${describeError(error)} ${error.detail}`;
      default:
        return describeError(error);
    }
  });
  protected readonly suggestLabel = computed(() => (this.assistant.usesLocal() ? 'Suggest with local model' : 'Suggest with Claude'));
  protected readonly suggestTitle = computed(() => {
    const things = this.assistant.smallThings();

    if (things?.provider === 'local') {
      return `A local model (${things.model}) reads the staged diff and suggests a message. The diff is sent to ${things.host}`
        + `${things.remote ? ', which is another machine' : ', on this computer'}. The quality can be lower than Claude's.`;
    }

    return 'Claude (Haiku) reads the staged diff and suggests a message in the style of this repository. The diff is sent to Anthropic for this.';
  });
  /** Wie het bericht in het veld schreef, tot de gebruiker er een nieuw voorstel voor vraagt of het veld leegt. */
  protected readonly suggestedBy = signal<{ provider: string; model: string } | null>(null);

  /**
   * Het voorgestelde bericht dat bij een merge is ingevuld, en voor welke merge. Een tweede keer
   * invullen zou getypte tekst overschrijven.
   */
  private prefilled: { merge: string; message: string } | null = null;

  constructor() {

    effect(() => {
      const operation = this.operations.operation();

      untracked(() => this.prefill(operation?.kind === OperationKind.OperationMerge ? operation.commit : null, operation?.message ?? ''));
    });
  }

  /**
   * Vult bij een nieuwe merge het voorgestelde bericht in, als er nog niets getypt is. Is de merge
   * voorbij (afgerond via de balk, of afgebroken) en staat het voorstel er nog onveranderd, dan
   * gaat het weer weg.
   */
  private prefill(merge: string | null, message: string): void {

    if (merge === this.prefilled?.merge) {
      return;
    }

    const untouched = this.prefilled !== null && composeMessage(this.summary(), this.description()) === this.prefilled.message;

    if (merge === null) {
      if (untouched) {
        this.summary.set('');
        this.description.set('');
      }

      this.prefilled = null;

      return;
    }

    if (untouched || (this.summary().trim() === '' && this.description().trim() === '')) {
      const { summary, description } = splitMessage(message);

      this.summary.set(summary);
      this.description.set(description);
      this.amend.set(false);
    }

    this.prefilled = { merge, message: composeMessage(this.summary(), this.description()) };
  }

  /** Vult het bericht met een voorstel van Claude; wat er stond, wordt vervangen. */
  protected async suggest(): Promise<void> {

    // Vraagt de repository om bevestiging, dan gaat het via het venster met wat er verstuurd wordt.
    if (await this.commits.confirmBeforeSending()) {
      await this.showSent();

      return;
    }

    this.fill(await this.commits.suggest());
  }

  /**
   * Toont de exacte tekst die naar Claude gaat voor een commitbericht, met de plekken die zijn weggepoetst.
   * Send verstuurt dat object; er wordt niets opnieuw opgebouwd.
   */
  protected async showSent(): Promise<void> {

    const preview = await this.commits.preview();

    if (preview === null) {
      return;
    }

    const choice = await showSent(this.dialog, { preview, setConfirm: (confirm) => this.commits.setConfirmBeforeSending(confirm) });

    if (choice === null) {
      await this.commits.discardPreview(preview.prompt.id);

      return;
    }

    this.fill(await this.commits.sendPreview(preview.prompt.id, choice.excluded));
  }

  private fill(message: CommitMessage | null): void {

    if (message !== null) {
      this.summary.set(message.summary);
      this.description.set(message.description);
      this.suggestedBy.set({ provider: message.provider, model: message.model });
    }
  }

  /** Laat Claude de gestagede wijzigingen nakijken; Bekijken kiest het bestand. */
  protected async review(): Promise<void> {

    const review = await this.commits.review(sentGate(this.dialog));

    if (review === null) {
      return;
    }

    const path = await showReview(this.dialog, review);

    if (path !== null && this.changes.staged().some((file) => file.path === path)) {
      this.changes.select({ path, area: 'staged' });
    }
  }

  /**
   * Voegt de gestagede wijzigingen samen met een eerdere commit: de gebruiker kiest hem uit de laatste
   * commits (blame suggereert er een), en de app maakt een fixup! en rebaset. Stopt dat voor een
   * conflict, dan neemt de balk bovenaan het over.
   */
  protected async fixup(): Promise<void> {

    const plan = await this.operations.fixupPlan();

    if (plan === null) {
      return;
    }

    const choice = await chooseFixupTarget(this.dialog, plan);

    if (choice !== null) {
      await this.operations.fixup(choice.target, plan.head, choice.allowPushed);
    }
  }

  /**
   * Neemt elke gestagede hunk op in de commit die zijn regels het laatst veranderde. De dialoog toont
   * eerst wat waar heen gaat en wat blijft staan; stopt de rebase voor een conflict, dan neemt de balk
   * bovenaan het over.
   */
  protected async absorb(): Promise<void> {

    const plan = await this.operations.absorbPlan();

    if (plan === null) {
      return;
    }

    const choice = await confirmAbsorb(this.dialog, plan);

    if (choice !== null) {
      await this.operations.absorb(plan.head, choice.allowPushed);
    }
  }

  /**
   * Maakt de commit die een hook tegenhield toch, zonder de hooks (git commit --no-verify), na een bevestiging:
   * wat de hook controleert (lint, tests, een berichtregel) is dan niet gedaan voor deze commit.
   */
  protected async commitAnyway(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Commit without running the hooks?',
      message:
        'The pre-commit and commit-msg hooks stopped this commit. Committing anyway skips them, so the checks they do (linting, tests, ' +
        'message rules) are not done for this commit. Your team may run them again on the server.',
      confirm: 'Commit anyway',
      danger: true,
    });

    if (ok && (await this.commits.commit(composeMessage(this.summary(), this.description()), this.amend(), true))) {
      this.summary.set('');
      this.description.set('');
      this.amend.set(false);
    }
  }

  protected onInput(target: 'summary' | 'description', event: Event): void {

    const value = (event.target as HTMLInputElement | HTMLTextAreaElement).value;

    (target === 'summary' ? this.summary : this.description).set(value);
  }

  protected async onAmendChange(event: Event): Promise<void> {

    const checked = (event.target as HTMLInputElement).checked;

    this.amend.set(checked);

    // Bij aanpassen beginnen met het bestaande bericht, tenzij er al iets getypt is.
    if (checked && this.summary().trim() === '' && this.description().trim() === '') {
      const { summary, description } = splitMessage(await this.commits.lastMessage());

      this.summary.set(summary);
      this.description.set(description);
    }
  }

  protected onKeydown(event: KeyboardEvent): void {

    if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      void this.commit();
    }
  }

  /** Commit met het bericht in het paneel, zoals de knop; voor een pagina die het paneel zonder knop toont. */
  submit(): Promise<void> {

    return this.commit();
  }

  protected async commit(event?: Event): Promise<void> {

    event?.preventDefault();

    if (!this.canCommit()) {
      return;
    }

    if (await this.commits.commit(composeMessage(this.summary(), this.description()), this.amend())) {
      this.summary.set('');
      this.description.set('');
      this.amend.set(false);
    }
  }
}
