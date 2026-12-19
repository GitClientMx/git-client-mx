import { Dialog } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, ElementRef, computed, effect, inject, input, signal, untracked, viewChild } from '@angular/core';

import { CtrlEnter } from '../../shared/ui/ctrl-enter';
import { AssistantStore, describeCloudProblem, describeLocalProblem, describeProblem } from '../../core/state/assistant-store';
import { ChangesStore } from '../../core/state/changes-store';
import { CommitStore } from '../../core/state/commit-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, CommitMessage, Finding, OperationKind, Review, Severity } from '../../core/wails/backend';
import { describeError, errorText } from '../../core/wails/error-messages';
import { isCloudProvider, providerName } from '../../shared/ai-providers';
import { CoAuthorEntry, formatCoAuthor, mergeCoAuthors, parseCoAuthor } from '../../shared/co-authors';
import { SUMMARY_HARD_LIMIT, SUMMARY_SOFT_LIMIT, composeMessage, splitMessage } from '../../shared/commit-message';
import { DossierTone } from '../../shared/dossier/dossier-kind';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { plural, shortHash } from '../../shared/format';
import { Icon, IconName } from '../../shared/ui/icon';
import { confirm } from '../../shared/ui/confirm-dialog';
import { DictateButton } from '../../shared/ui/dictate-button';
import { AskClaude } from '../assistant/ask-claude';
import { sentGate, showSent } from '../assistant/sent-dialog';
import { IdentityFix } from '../credentials/identity-fix';
import { confirmAbsorb } from './absorb-dialog';
import { chooseFixupTarget } from './fixup-dialog';
import { SecretWarning } from './secret-warning';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';
import { RECENT_CO_AUTHORS_LIMIT, loadRecentCoAuthors, saveRecentCoAuthors } from './recent-co-authors';

/** Waar de gestagede wijzigingen heen gaan: een nieuwe commit, de vorige (amend), of eerdere (absorb of fixup). */
export type CommitInto = 'new' | 'last' | 'earlier';

/** Hoe ze bij Earlier… naar eerdere commits gaan: elke regel naar zijn eigen commit, of alles naar één. */
export type EarlierHow = 'absorb' | 'fixup';

/** Een bevinding van Claude als bewijskaart. */
interface FindingCard {
  finding: Finding;
  tone: DossierTone;
  icon: IconName;
  heading: string;
}

const FINDING_LOOK: Record<string, { tone: DossierTone; icon: IconName; label: string }> = {
  [Severity.SeverityError]: { tone: 'danger', icon: 'stop', label: 'Error' },
  [Severity.SeverityWarning]: { tone: 'warning', icon: 'eye', label: 'Warning' },
  [Severity.SeverityInfo]: { tone: 'muted', icon: 'message', label: 'Tip' },
};
const TONE_ORDER: Record<DossierTone, number> = { danger: 0, warning: 1, accent: 2, success: 3, muted: 4 };

/**
 * Het commitpaneel onder de bestandenlijst (docs/ONTWIKKELEN.md; canvas D6): één bericht, één
 * bestemming, één knop.
 *
 * - **Message**: de samenvatting met de ✦-knop van Claude erin, en de toelichting. Een regel eronder
 *   zegt wie het schreef en wat er verstuurd wordt.
 * - **Into**: New commit, Last commit (amend) of Earlier… (absorb of fixup). Dat vervangt de losse
 *   knoppen; de hoofdknop zegt daarna wat er gebeurt.
 * - **Before you commit**: een mogelijk geheim en de controle van Claude als bewijskaarten. Een zeker
 *   geheim houdt de knop tegen tot het eruit is of als "Not a secret" is gemarkeerd.
 * - Onderaan één zin wat erin gaat, en de knop. Ctrl+Enter commit.
 *
 * Tijdens een merge rondt een commit de merge af, met het bericht dat git voorstelt als begin.
 * Tijdens een rebase, cherry-pick of revert gaat het verder via de balk bovenaan; git neemt dan
 * het bericht van de commit over.
 */
@Component({
  selector: 'app-commit-panel',
  imports: [ChangedChecked, CtrlEnter, AskClaude, DictateButton, EvidenceCard, IdentityFix, Icon, SecretWarning, InputText],
  templateUrl: './commit-panel.html',
  styleUrl: './commit-panel.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommitPanel {

  protected readonly commits = inject(CommitStore);
  protected readonly changes = inject(ChangesStore);
  private readonly repositories = inject(RepositoryStore);
  protected readonly operations = inject(OperationStore);
  protected readonly assistant = inject(AssistantStore);
  private readonly dialog = inject(Dialog);
  private readonly backend = inject(Backend);
  private readonly secrets = viewChild(SecretWarning);
  private readonly summaryField = viewChild<ElementRef<HTMLInputElement>>('summaryField');
  /** Het veld van het bericht waar je het laatst in stond: daar komt wat je inspreekt, want de knop haalt de focus weg. */
  protected readonly lastField = signal<HTMLInputElement | HTMLTextAreaElement | null>(null);
  protected readonly dictationTarget = computed(() => this.lastField() ?? this.summaryField()?.nativeElement ?? null);

  /** Zonder knop zet de pagina eromheen de commit zelf neer, zoals het Your work-dossier (met `submit`). */
  readonly showButton = input(true);

  protected readonly summary = signal('');
  protected readonly description = signal('');
  /** De mede-auteurs van de commit die je maakt; ze komen als trailer Co-authored-by onder het bericht. */
  protected readonly coAuthors = signal<CoAuthorEntry[]>([]);
  protected readonly coAuthorInput = signal('');
  protected readonly coAuthorProblem = signal('');
  private readonly recentCoAuthors = signal<CoAuthorEntry[]>(loadRecentCoAuthors());
  private readonly historyAuthors = signal<CoAuthorEntry[]>([]);
  /** Keuzes voor het veld: eerder gekozen eerst, dan wie recent committe; zonder wie al in de lijst staat. */
  protected readonly coAuthorOptions = computed(() => {
    const chosen = new Set(this.coAuthors().map((author) => author.email.toLowerCase()));

    return mergeCoAuthors(this.recentCoAuthors(), this.historyAuthors()).filter((author) => !chosen.has(author.email.toLowerCase()));
  });
  protected readonly formatCoAuthor = formatCoAuthor;
  protected readonly into = signal<CommitInto>('new');
  protected readonly earlierHow = signal<EarlierHow>('absorb');
  /** Of het plan voor Earlier… of de controle bij Last commit loopt: blame over de recente commits duurt even. */
  protected readonly planning = signal(false);
  protected readonly amend = computed(() => this.into() === 'last');
  /** De samenvatting van de vorige commit, voor de kaart bij Last commit. */
  protected readonly lastSubject = signal('');

  protected readonly softLimit = SUMMARY_SOFT_LIMIT;
  protected readonly hardLimit = SUMMARY_HARD_LIMIT;
  protected readonly countTitle = `Ideally keep the summary under ${SUMMARY_SOFT_LIMIT} characters, and certainly under ${SUMMARY_HARD_LIMIT}.`;
  protected readonly length = computed(() => this.summary().trim().length);

  private readonly head = computed(() => this.repositories.repository()?.head ?? null);
  /** De korte hash van de vorige commit. */
  protected readonly lastShort = computed(() => shortHash(this.head()?.commit ?? ''));
  private readonly merging = computed(() => this.operations.operation()?.kind === OperationKind.OperationMerge);
  protected readonly stagedCount = computed(() => this.changes.staged().length);

  /** Tijdens een rebase, cherry-pick of revert commit je niet zelf. */
  protected readonly blocked = computed(() => this.operations.operation() !== null && !this.merging());
  /** Tijdens een bisect staat HEAD los op een oude commit: een commit daar raak je kwijt bij Stop. */
  protected readonly bisecting = computed(() => this.operations.operation()?.kind === OperationKind.OperationBisect);
  /** Amend kan alleen als er al een commit is, en niet midden in een merge. */
  protected readonly canAmend = computed(() => this.head()?.unborn === false && this.operations.operation() === null);
  /** Naar eerdere commits kan als er iets gestaged is en er niets loopt. */
  protected readonly canEarlier = computed(() => this.stagedCount() > 0 && this.canAmend() && !this.commits.committing() && !this.operations.busy());
  /** Into staat er als er een keuze is: niet tijdens een merge of een andere bewerking, en niet zonder commits. */
  protected readonly showInto = computed(() => this.canAmend());
  protected readonly intoOptions = computed(() => [
    { id: 'new' as const, label: 'New commit', enabled: true, title: 'A new commit with this message' },
    {
      id: 'last' as const,
      label: 'Last commit',
      enabled: this.canAmend(),
      title: 'Add the staged changes to the last commit and change its message (git commit --amend)',
    },
    {
      id: 'earlier' as const,
      label: 'Earlier…',
      enabled: this.canEarlier(),
      title: 'Fold the staged changes into earlier commits, like a typo three commits back',
    },
  ]);
  /** Of de vorige commit op een remote branch staat, voor welke commit; null als dat niet bekend is. */
  private readonly lastOnRemote = signal<{ commit: string; pushed: boolean } | null>(null);
  private readonly checkingRemote = signal(false);
  /**
   * Wat de kaart bij Last commit zegt over pushen: op een remote (dan vraagt pushen na een amend om
   * force), nergens, of onbekend. Zonder antwoord van de backend telt de upstream van de branch.
   */
  protected readonly lastPushed = computed<{ tone: DossierTone; text: string }>(() => {
    const known = this.lastOnRemote();
    const status = this.changes.status();

    if (known !== null && known.commit === this.head()?.commit) {
      return known.pushed
        ? { tone: 'warning', text: 'Already on a remote: pushing after this needs force.' }
        : { tone: 'accent', text: 'Not on any remote yet, so it is safe to change.' };
    }

    if (this.checkingRemote()) {
      return { tone: 'muted', text: 'Checking whether it is on a remote…' };
    }

    if (status !== null && status.upstream !== '') {
      return status.ahead === 0
        ? { tone: 'warning', text: `Already on ${status.upstream}: pushing after this needs force.` }
        : { tone: 'accent', text: `Not on ${status.upstream} yet, so it is safe to change.` };
    }

    return { tone: 'muted', text: 'If it is on a remote already, pushing after this needs force.' };
  });

  /** Een zeker geheim in de gestagede wijzigingen houdt de commit tegen; een voorbeeld in docs of tests niet. */
  protected readonly secretBlocking = computed(() => this.secrets()?.blocking() ?? false);

  readonly canCommit = computed(() => {
    if (this.commits.committing() || this.changes.busy() || this.blocked() || this.secretBlocking()) {
      return false;
    }

    if (this.into() === 'earlier') {
      return this.canEarlier() && !this.planning();
    }

    if (this.length() === 0) {
      return false;
    }

    // Een merge mag zonder wijzigingen af, maar pas als elk conflict is opgelost.
    if (this.merging()) {
      return this.operations.conflicts() === 0;
    }

    return this.amend() || this.stagedCount() > 0;
  });
  readonly buttonLabel = computed(() => {
    const head = this.head();

    if (this.commits.committing()) {
      return 'Committing…';
    }

    if (this.merging()) {
      return 'Commit merge';
    }

    if (this.into() === 'earlier') {
      if (this.planning()) {
        return 'Working out where they go…';
      }

      return this.earlierHow() === 'absorb' ? 'Show where they go…' : 'Choose the commit…';
    }

    if (this.hookFailed()) {
      return 'Try again';
    }

    if (this.amend()) {
      return `Amend ${this.lastShort()}`;
    }

    return head?.detached === true || head === null ? 'Commit' : `Commit to ${head.branch}`;
  });
  /** De zin boven de knop: wat erin gaat, of wat er eerst moet. */
  protected readonly what = computed(() => {
    const staged = this.stagedCount();
    const head = this.head();

    if (this.secretBlocking()) {
      return 'Keep the secret out first, or mark it as not a secret';
    }

    if (this.hookFailed()) {
      return 'Fix what the hook found, then try again';
    }

    if (this.merging()) {
      const conflicts = this.operations.conflicts();

      return conflicts > 0 ? `Resolve ${plural(conflicts, 'conflict')} first` : 'This commit finishes the merge';
    }

    switch (this.into()) {
      case 'earlier':
        return staged === 1
          ? '1 file goes into an earlier commit; you see which before anything moves'
          : `${staged} files go into earlier commits; you see which before anything moves`;
      case 'last':
        return staged === 0
          ? `Only the message of ${this.lastShort()} changes`
          : `${plural(staged, 'file')} ${staged === 1 ? 'is' : 'are'} added to ${this.lastShort()}, with this message`;
      default:
        if (staged === 0) {
          return 'Tick the files above that go into the commit';
        }

        if (this.length() === 0) {
          return `${plural(staged, 'file')} staged · write a summary to commit`;
        }

        return `${plural(staged, 'file')} ${staged === 1 ? 'goes' : 'go'} into a new commit${head !== null && !head.detached ? ` on ${head.branch}` : ''}`;
    }
  });

  protected readonly errorMessage = errorText(this.commits.error);
  /** Een fout van het plan voor Earlier… (absorb of fixup), zodat de knop niet stil niets doet. */
  protected readonly earlierError = errorText(this.operations.error);
  /** Een hook stopte de commit: dan is er de uitvoer van de hook, en de keuze hem toch te maken. */
  protected readonly hookFailed = computed(() => this.commits.error()?.code === 'commit_hook_failed');
  /** Een voorstel kan als er iets gestaged is, en niet tijdens een rebase. */
  protected readonly canSuggest = computed(() => this.stagedCount() > 0 && !this.blocked() && !this.commits.suggesting() && !this.commits.reviewing());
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
      case 'assistant_cloud_problem':
        return describeCloudProblem(error.detail);
      case 'assistant_cloud_setup':
        return `${describeError(error)} (${error.detail})`;
      default:
        return describeError(error);
    }
  });
  protected readonly suggestLabel = computed(() => {
    const cloud = this.assistant.commitCloud();

    if (cloud !== null) {
      return `Write with ${cloud.name}`;
    }

    return this.assistant.usesLocal() ? 'Write with the local model' : 'Write with Claude';
  });
  protected readonly suggestTitle = computed(() => {
    const things = this.assistant.smallThings();
    const cloud = this.assistant.commitCloud();

    if (cloud !== null) {
      return `${cloud.name} (${cloud.model || 'no model chosen yet'}) reads the staged diff and writes the message. The diff is sent to ${cloud.host}.`;
    }

    if (things !== null && this.assistant.usesLocal()) {
      return `A local model (${things.model}) reads the staged diff and writes the message. The diff is sent to ${things.host}`
        + `${things.remote ? ', which is another machine' : ', on this computer'}. The quality can be lower than Claude's.`;
    }

    return 'Claude (Haiku) reads the staged diff and writes the message in the style of this repository. The diff is sent to Anthropic for this.';
  });
  /** Wat het lokale model tot nu toe schreef, terwijl het streamt. */
  protected readonly writing = computed(() => {
    const streamed = this.assistant.streamed();

    return streamed.name === 'commit_message' ? streamed.text.trim() : '';
  });
  /** Wie het bericht in het veld schreef, tot de gebruiker er een nieuw voorstel voor vraagt of het veld leegt. */
  protected readonly suggestedBy = signal<{ provider: string; model: string } | null>(null);

  /** Welke gestagede bestanden er nu zijn: een controle van Claude geldt alleen zolang dat zo blijft. */
  private readonly stagedKey = computed(() =>
    this.changes
      .staged()
      .map((file) => `${file.path}:${file.staged}`)
      .join('|'),
  );
  private readonly checked = signal<{ review: Review; key: string; root: string | null; at: Date } | null>(null);
  /** De laatste controle van Claude, als die nog over deze bestanden in deze repository gaat. */
  protected readonly review = computed(() => {
    const checked = this.checked();

    return checked !== null && checked.key === this.stagedKey() && checked.root === (this.repositories.repository()?.root ?? null) ? checked : null;
  });
  /** De bevindingen als kaarten, wat tegenhoudt eerst. */
  protected readonly findings = computed<FindingCard[]>(() =>
    (this.review()?.review.findings ?? [])
      .map((finding) => {
        const look = FINDING_LOOK[finding.severity] ?? FINDING_LOOK[Severity.SeverityInfo];
        const place = finding.file === '' ? '' : `${finding.file}${finding.line > 0 ? `:${finding.line}` : ''}`;

        return { finding, tone: look.tone, icon: look.icon, heading: place === '' ? look.label : `${look.label} in ${place}` };
      })
      .sort((a, b) => TONE_ORDER[a.tone] - TONE_ORDER[b.tone]),
  );

  /**
   * Het voorgestelde bericht dat bij een merge is ingevuld, en voor welke merge. Een tweede keer
   * invullen zou getypte tekst overschrijven.
   */
  private prefilled: { merge: string; message: string } | null = null;
  /** Het bericht dat uit commit.template kwam en nog onveranderd in de velden staat; een merge mag het vervangen. */
  private fromTemplate: string | null = null;
  /** De repository waar de velden bij horen; wisselt die, dan worden ze geleegd. */
  private currentRoot: string | null = null;

  constructor() {

    // Een andere repository (tab) is een andere commit: concept, keuze en controle van de vorige gelden daar niet.
    // Dit effect staat voor de prefill hieronder, zodat een merge in de nieuwe repository daarna nog invult.
    effect(() => {
      const root = this.repositories.repository()?.root ?? null;

      untracked(() => {
        if (root !== this.currentRoot) {
          this.currentRoot = root;
          this.prefilled = null;
          this.lastSubject.set('');
          this.lastOnRemote.set(null);
          this.historyAuthors.set([]);
          this.reset();
          void this.loadHistoryAuthors();
        }
      });
    });
    effect(() => {
      const operation = this.operations.operation();

      untracked(() => this.prefill(operation?.kind === OperationKind.OperationMerge ? operation.commit : null, operation?.message ?? ''));
    });
    // Valt een keuze weg (de laatste commit verdwijnt, er is niets meer gestaged), dan terug naar New commit.
    effect(() => {
      const into = this.into();

      if ((into === 'last' && !this.canAmend()) || (into === 'earlier' && !this.canEarlier() && !this.operations.busy() && !this.commits.committing())) {
        untracked(() => this.into.set('new'));
      }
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

    const current = composeMessage(this.summary(), this.description());
    const untouched = (this.prefilled !== null && current === this.prefilled.message) || (this.fromTemplate !== null && current === this.fromTemplate);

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

      this.fromTemplate = null;

      this.summary.set(summary);
      this.description.set(description);
      this.into.set('new');
    }

    this.prefilled = { merge, message: composeMessage(this.summary(), this.description()) };
  }

  /**
   * Vult een leeg bericht met commit.template. Een concept (iets getypt, een voorstel van Claude, het
   * bericht van een merge) gaat altijd voor: dan blijft het veld zoals het is.
   */
  private async applyTemplate(): Promise<void> {

    const root = this.currentRoot;
    const template = await this.commits.template();

    if (template.trim() === '' || root !== this.currentRoot) {
      return;
    }

    if (this.summary().trim() !== '' || this.description().trim() !== '' || this.operations.operation() !== null) {
      return;
    }

    const { summary, description } = splitMessage(template);

    this.summary.set(summary);
    this.description.set(description);
    this.fromTemplate = composeMessage(summary, description);
  }

  /** Of de velden nog precies het sjabloon bevatten: dan is er geen concept en mag een ander bericht het vervangen. */
  private isTemplate(): boolean {

    return this.fromTemplate !== null && composeMessage(this.summary(), this.description()) === this.fromTemplate;
  }

  /** Haalt de auteurs van de recente commits op voor de keuzelijst; een fout laat alleen de eerder gekozen over. */
  private async loadHistoryAuthors(): Promise<void> {

    const root = this.currentRoot;
    const authors = await this.commits.coAuthorSuggestions();

    if (root === this.currentRoot) {
      this.historyAuthors.set(authors);
    }
  }

  /** Zet wat in het veld staat in de lijst met mede-auteurs. */
  protected addCoAuthor(): void {

    const text = this.coAuthorInput().trim();

    if (text === '') {
      return;
    }

    const author = parseCoAuthor(text, this.coAuthorOptions());

    if (author === null) {
      this.coAuthorProblem.set('Use the form Name <email@example.org>, or pick someone from the list.');

      return;
    }

    this.coAuthorProblem.set('');
    this.coAuthorInput.set('');

    if (!this.coAuthors().some((existing) => existing.email.toLowerCase() === author.email.toLowerCase())) {
      this.coAuthors.update((list) => [...list, author]);
    }
  }

  protected removeCoAuthor(author: CoAuthorEntry): void {

    this.coAuthors.update((list) => list.filter((existing) => existing !== author));
  }

  protected onCoAuthorInput(value: string): void {

    this.coAuthorInput.set(value);
    this.coAuthorProblem.set('');
  }

  protected onCoAuthorKeydown(event: KeyboardEvent): void {

    if (event.key === 'Enter' && !event.ctrlKey && !event.metaKey) {
      event.preventDefault();
      this.addCoAuthor();
    }
  }

  /** Onthoudt de mede-auteurs van een geslaagde commit voor de keuzelijst van de volgende. */
  private rememberCoAuthors(): void {

    const used = this.coAuthors();

    if (used.length > 0) {
      this.recentCoAuthors.set(mergeCoAuthors(used, this.recentCoAuthors()).slice(0, RECENT_CO_AUTHORS_LIMIT));
      saveRecentCoAuthors(this.recentCoAuthors());
    }
  }

  /** Kiest waar de wijzigingen heen gaan. Bij Last commit begint het bericht met dat van die commit, tenzij er al iets getypt is. */
  protected async choose(into: CommitInto): Promise<void> {

    this.into.set(into);

    if (into !== 'last') {
      return;
    }

    void this.checkRemote();

    const root = this.currentRoot;
    const message = splitMessage(await this.commits.lastMessage());

    // Is de tab ondertussen gewisseld, dan hoort dit bericht bij de vorige repository.
    if (root !== this.currentRoot) {
      return;
    }

    this.lastSubject.set(message.summary);

    if (this.into() === 'last' && ((this.summary().trim() === '' && this.description().trim() === '') || this.isTemplate())) {
      this.summary.set(message.summary);
      this.description.set(message.description);
    }
  }

  /**
   * Zoekt stil op of de vorige commit al op een remote branch staat. Het fixup-plan weet dat per
   * recente commit; het kan alleen met gestagede wijzigingen, en een fout laat de kaart op de upstream.
   */
  private async checkRemote(): Promise<void> {

    const root = this.repositories.repository()?.root;
    const commit = this.head()?.commit;

    if (root === undefined || commit === undefined || this.stagedCount() === 0) {
      return;
    }

    this.checkingRemote.set(true);

    try {
      const candidate = (await this.backend.fixupPlan(root)).candidates.find((c) => c.hash === commit);

      if (candidate !== undefined) {
        this.lastOnRemote.set({ commit, pushed: candidate.pushed });
      }
    } catch {
      // Onbekend: de kaart valt terug op de upstream.
    } finally {
      this.checkingRemote.set(false);
    }
  }

  /** Vult het bericht met een voorstel van Claude; wat er stond, wordt vervangen. */
  /** Wie het voorstel schreef, in een zin: Claude, het lokale model of een aanbieder in de cloud. */
  protected writtenBy(by: { provider: string; model: string }): string {

    if (by.provider === 'local') {
      return `Written by the local model ${by.model}: check it.`;
    }

    if (isCloudProvider(by.provider)) {
      return `Written by ${providerName(by.provider)} (${by.model}) from the diff: check it.`;
    }

    return `Written by Claude (${by.model}) from the diff`;
  }

  protected async suggest(): Promise<void> {

    // Vraagt de repository om bevestiging, dan gaat het via het venster met wat er verstuurd wordt.
    if (await this.commits.confirmBeforeSending()) {
      await this.showSent();

      return;
    }

    this.assistant.clearStreamed();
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

    this.assistant.clearStreamed();
    this.fill(await this.commits.sendPreview(preview.prompt.id, choice.excluded));
  }

  private fill(message: CommitMessage | null): void {

    if (message !== null) {
      this.summary.set(message.summary);
      this.description.set(message.description);
      this.suggestedBy.set({ provider: message.provider, model: message.model });
    }
  }

  /** Laat Claude de gestagede wijzigingen nakijken; de bevindingen komen als kaarten in het paneel. */
  protected async check(): Promise<void> {

    const key = this.stagedKey();
    const root = this.repositories.repository()?.root ?? null;
    const review = await this.commits.review(sentGate(this.dialog));

    if (review !== null) {
      this.checked.set({ review, key, root, at: new Date() });
    }
  }

  /** Kiest het bestand van een bevinding in de lijst, zodat de diff ervan verschijnt. */
  protected view(finding: Finding): void {

    if (this.changes.staged().some((file) => file.path === finding.file)) {
      this.changes.select({ path: finding.file, area: 'staged' });
    }
  }

  /**
   * Voegt de gestagede wijzigingen samen met een eerdere commit: de gebruiker kiest hem uit de laatste
   * commits (blame suggereert er een), en de app maakt een fixup! en rebaset. Stopt dat voor een
   * conflict, dan neemt de balk bovenaan het over.
   */
  private async fixup(): Promise<void> {

    const plan = await this.operations.fixupPlan();

    this.planning.set(false);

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
  private async absorb(): Promise<void> {

    const plan = await this.operations.absorbPlan();

    this.planning.set(false);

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

    if (ok && (await this.commits.commit(composeMessage(this.summary(), this.description()), this.amend(), true, this.coAuthors()))) {
      this.rememberCoAuthors();
      this.reset();
    }
  }

  protected onInput(target: 'summary' | 'description', value: string): void {

    (target === 'summary' ? this.summary : this.description).set(value);
  }

  protected onCtrlEnter(event: Event): void {

    event.preventDefault();
    void this.commit();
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

    if (this.into() === 'earlier') {
      this.planning.set(true);

      try {
        await (this.earlierHow() === 'absorb' ? this.absorb() : this.fixup());
      } finally {
        this.planning.set(false);
      }

      return;
    }

    if (await this.commits.commit(composeMessage(this.summary(), this.description()), this.amend(), false, this.coAuthors())) {
      this.rememberCoAuthors();
      this.reset();
    }
  }

  private reset(): void {

    this.summary.set('');
    this.description.set('');
    this.into.set('new');
    this.suggestedBy.set(null);
    this.checked.set(null);
    this.fromTemplate = null;
    this.coAuthors.set([]);
    this.coAuthorInput.set('');
    this.coAuthorProblem.set('');
    void this.applyTemplate();
  }
}
