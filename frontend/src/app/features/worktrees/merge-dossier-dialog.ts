import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { AssistantStore } from '../../core/state/assistant-store';
import { Backend, BoundaryFile, Hotspot, MergeDossier, QueueFinding, QueueItem, ScopeCheck } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { plural, timeAgo } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { PluralPipe } from '../../shared/ui/plural-pipe';
import { AdversarySection } from './adversary';
import { BranchSecrets } from './branch-secrets';
import { CoverageCheckSection } from './coverage-check';
import { CheckTone, DossierCheck, DossierChecks } from './dossier-check';
import { scopeReasonLabel, scopeText } from './dossier-scope-text';
import { riskExplanation, riskLabel } from '../history/hotspot-sort';
import { showStory } from '../history/story-dialog';
import { MutationCheckSection } from './mutation-check';
import { RelatedTestsSection } from './related-tests';
import { LocalReview } from '../review/local-review';
import { ReadOrderList } from '../review/read-order';
import { RoundDiff } from '../review/round-diff';
import { findingsText, reviewRunning, smellHeading, smellHint, smellLabel, smellLocation, smellsText, smellVerdict, testText, timingsText, verdictText } from './merge-queue-text';
import { retestText } from './queue-card';
import { StateDot } from './state-dot';
import { agentState } from './worktree-text';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Hoeveel bestanden één afwijzing uit het dossier hoogstens noemt; zoals `MaxScopeRejectionFiles` in Go. */
const MAX_SCOPE_REJECTION = 20;

/** Wat het paneel nodig heeft: welke worktree, waarin, en hoe er gemerged wordt. */
export interface MergeDossierContext {
  root: string;
  /** De worktree van de agent. */
  path: string;
  branch: string;
  base: string;
  /** Wat er boven het dossier staat: hoe er gemerged wordt, en waarschuwingen zoals conflicten. */
  lines: string[];
  /** Via de merge-wachtrij: het bericht is dan dat van de geteste proef-merge. */
  queued: boolean;
  /**
   * De bestanden binnen een grens voor agents die de merge binnenbrengt (ROADMAP 25). Zijn die er,
   * dan kan mergen pas na een vinkje dat de gebruiker ze bekeek.
   */
  boundaries?: BoundaryFile[];
  /** Alleen lezen, zoals vanuit de graph in Historie (87): geen bericht en geen merge, alleen Close. */
  readOnly?: boolean;
}

/**
 * De keuze uit het paneel. `merge`: mergen met `message`. `retest`: alleen in de wachtrij; die
 * maakt een nieuwe proef-merge met `message` (leeg: weer het voorstel) en test opnieuw.
 */
export interface MergeDossierChoice {
  action: 'merge' | 'retest';
  message: string;
}

/** Waar het bericht in het veld vandaan komt. */
type MessageSource = 'template' | 'claude' | 'trial' | 'custom';

const SOURCES: Record<MessageSource, string> = {
  template: 'Made from the dossier.',
  claude: 'Written by AI from the dossier.',
  trial: 'The message of the tested trial merge.',
  custom: 'Your own message, in the tested trial merge.',
};

/** "3 commits · 4 files · +40 −3": wat de merge binnenbrengt. */
export function dossierSummary(dossier: MergeDossier): string {

  const commits = plural(dossier.commits.length + dossier.more, 'commit');

  return `${commits} · ${plural(dossier.files, 'file')} · +${dossier.insertions} −${dossier.deletions}`;
}

/**
 * Het merge-dossier van een agent-branch vóór de bevestiging (ROADMAP 24): waarom de agent het
 * deed (de vragen uit record_intent), wat hij meldde, de uitslag van de wachtrij en de commits. Met
 * het merge-commitbericht om aan te passen: van Claude als er een API-sleutel is, anders een
 * sjabloon uit het dossier.
 *
 * In de wachtrij zit het bericht in de geteste proef-merge. Een ander bericht is een andere commit,
 * dus dan kiest de gebruiker opnieuw testen in plaats van mergen: zo landt altijd wat getest is.
 */
@Component({
  selector: 'app-merge-dossier-dialog',
  imports: [
    AdversarySection,
    BranchSecrets,
    CoverageCheckSection,
    DossierCheck,
    Icon,
    LocalReview,
    MutationCheckSection,
    PluralPipe,
    ReadOrderList,
    RelatedTestsSection,
    RoundDiff,
    StateDot,
    InputText,
    ChangedChecked,
    ShortHashPipe,
  ],
  templateUrl: './merge-dossier-dialog.html',
  styleUrl: './merge-dossier-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [DossierChecks],
})
export class MergeDossierDialog {

  protected readonly context = inject<MergeDossierContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<MergeDossierChoice | null>>(DialogRef);
  private readonly backend = inject(Backend);
  private readonly dialog = inject(Dialog);
  private readonly assistant = inject(AssistantStore);
  /** De controles in de lijst: voor de tellers in de kop, en welke open is. */
  protected readonly checks = inject(DossierChecks);

  protected readonly summary = dossierSummary;
  protected readonly agentState = agentState;
  protected readonly timeAgo = timeAgo;
  protected readonly testText = testText;
  protected readonly timingsText = timingsText;
  protected readonly reviewRunning = reviewRunning;
  protected readonly retestText = retestText;
  protected readonly findingsText = findingsText;
  protected readonly smellsText = smellsText;
  protected readonly smellHeading = smellHeading;
  protected readonly smellHint = smellHint;
  protected readonly smellLabel = smellLabel;
  protected readonly smellLocation = smellLocation;
  protected readonly smellVerdict = smellVerdict;
  protected readonly verdictText = verdictText;
  /** Zoveel smells staan er per stuk in het dossier; de rest staat op de kaart. */
  protected readonly shownSmells = 10;
  /** Zoveel bestanden binnen een grens staan er per stuk; de rest staat in de cockpit. */
  protected readonly shownBoundaries = 10;
  protected readonly boundaries = this.context.boundaries ?? [];
  /**
   * Het vinkje bij de grenzen: de extra bevestiging. De app kan een agent niet tegenhouden, wel
   * zorgen dat wie mergt deze bestanden bewust doorlaat.
   */
  protected readonly boundariesChecked = signal(false);

  protected readonly scopeText = scopeText;
  protected readonly riskLabel = riskLabel;
  protected readonly riskExplanation = riskExplanation;
  protected readonly scopeReasonLabel = scopeReasonLabel;
  /** Zoveel bestanden buiten de opdracht staan er per stuk; de rest staat in het getal. */
  protected readonly shownScope = 10;
  /** Het oordeel van Claude over de diff tegenover de opdracht (67), op verzoek. */
  protected readonly scopeCheck = signal<ScopeCheck | null>(null);
  protected readonly checkingScope = signal(false);
  protected readonly scopeError = signal<string | null>(null);
  /** Wanneer het getoonde oordeel bewaard is, en of het nog bij de huidige stand van de branch hoort; null als het net gevraagd is. */
  protected readonly scopeSaved = signal<{ at: Date; current: boolean } | null>(null);
  protected readonly notingRejection = signal(false);
  protected readonly rejectionNoted = signal(false);

  protected readonly dossier = signal<MergeDossier | null>(null);
  protected readonly loading = signal(true);
  protected readonly loadError = signal<string | null>(null);
  /** Het bericht in het veld. */
  protected readonly message = signal('');
  /** Of de gebruiker het bericht openklapte om het te lezen of te veranderen. */
  protected readonly editing = signal(false);
  /** Of Claude een bericht schrijft, en waarom dat niet lukte. */
  protected readonly writing = signal(false);
  protected readonly writeError = signal<string | null>(null);
  /** Het bericht zoals het voorgesteld is, of in de proef-merge zit. */
  private readonly proposed = signal('');
  private readonly source = signal<MessageSource>('template');

  /** Of de gebruiker het bericht veranderde. */
  protected readonly edited = computed(() => this.message().trim() !== this.proposed().trim());
  /** In de wachtrij is een ander bericht een nieuwe proef-merge, met opnieuw de tests. */
  protected readonly retest = computed(() => this.context.queued && this.edited());
  /** Zonder dossier in de wachtrij is het bericht onbekend: dan landt de proef-merge zoals hij is. */
  protected readonly readOnly = this.context.readOnly === true;
  protected readonly showEditor = computed(() => !this.readOnly && !this.loading() && (!this.context.queued || this.dossier() !== null));
  /** Mergen over een grens heen kan pas met het vinkje; opnieuw testen merget nog niets. */
  protected readonly needsBoundaryCheck = computed(() => this.boundaries.length > 0 && !this.retest());
  protected readonly canConfirm = computed(() => !this.loading() && (!this.showEditor() || this.message().trim() !== '')
    && (!this.needsBoundaryCheck() || this.boundariesChecked()));
  /** Claude om een bericht vragen kan bij een gewone merge; in de wachtrij deed die dat al. */
  protected readonly canSuggest = computed(() => !this.readOnly && !this.context.queued && this.dossier() !== null && this.assistant.heavyReady());
  /** Zonder opdracht in het dossier valt er niets te vergelijken, dus dan ook geen knop. */
  protected readonly canCheckScope = computed(() => (this.dossier()?.requests.length ?? 0) > 0 && this.assistant.heavyReady());
  /** Het verhaal van de branch vraagt Claude; zonder sleutel en bij een lege branch is er geen knop. */
  protected readonly canTellStory = computed(() => (this.dossier()?.commits.length ?? 0) > 0 && this.assistant.heavyReady());
  protected readonly sourceText = computed(() => (this.edited() ? 'Edited by you.' : SOURCES[this.source()]));
  /** Het bericht staat open zodra de gebruiker het wil zien, het veranderde, of er iets over te zeggen valt. */
  protected readonly messageOpen = computed(() => this.editing() || this.edited() || this.writeError() !== null);
  /** De knop zegt wat er gebeurt: mergen, over een grens heen mergen, of opnieuw testen. */
  protected readonly confirmLabel = computed(() => {
    if (this.retest()) {
      return 'Retest with this message';
    }

    return this.needsBoundaryCheck() ? 'Merge anyway' : `Merge into ${this.context.base}`;
  });
  /** In de wachtrij een eigen bericht: terug naar het voorstel kan, met opnieuw de tests. */
  protected readonly canReset = computed(() => this.context.queued && this.source() === 'custom' && !this.edited());

  constructor() {

    void this.load();
  }

  /** "2 files you set as off-limits for agents". */
  protected boundaryResult(): string {

    return `${plural(this.boundaries.length, 'file')} you set as off-limits for agents`;
  }

  /** De opdracht van de agent in een paar woorden, of dat hij er geen vastlegde. */
  protected whyText(dossier: MergeDossier): string {

    const first = dossier.requests.at(0)?.request.split('\n')[0] ?? '';

    if (first === '') {
      return 'the agent recorded no request for these commits';
    }

    return dossier.requests.length === 1 ? first : `${first} (and ${plural(dossier.requests.length - 1, 'more request')})`;
  }

  /** De hotspots: een risk hint uit vaste regels, dus een waarschuwing om naar te kijken en nooit een probleem. */
  protected hotspotResult(files: readonly Hotspot[], high: number): string {

    const text = `${plural(files.length, 'hotspot')} in this merge`;

    return high > 0 ? `${text}, ${high} high` : text;
  }

  /** Het verhaal van deze branch: de commits sinds de basis, met Claude. */
  protected tellStory(): void {

    const dossier = this.dossier();

    if (dossier !== null) {
      void showStory(this.dialog, { title: dossier.branch, path: '', rev: dossier.head, base: dossier.baseCommit });
    }
  }

  protected scopeTone(dossier: MergeDossier): CheckTone {

    const check = this.scopeCheck();

    if (this.checkingScope()) {
      return 'busy';
    }

    if (dossier.scope.outside.length > 0 || (check?.outside.length ?? 0) > 0) {
      return 'warn';
    }

    return check === null ? 'todo' : 'claude';
  }

  protected scopeResult(dossier: MergeDossier): string {

    const check = this.scopeCheck();

    if (this.checkingScope()) {
      return `${this.assistant.heavyLabel()} is comparing…`;
    }

    if (check !== null) {
      return `AI: ${check.summary}`;
    }

    return dossier.scope.outside.length > 0 ? scopeText(dossier.scope.outside) : `${this.assistant.heavyLabel()} can lay the request next to the diff`;
  }

  /** De wachtrij: een test die faalde of een fout van Claude is een probleem; smells en waarschuwingen om naar te kijken. */
  protected queueTone(item: QueueItem): CheckTone {

    const severities = (item.review?.findings ?? []).map((finding) => finding.severity);

    if (item.test?.passed === false || severities.includes('error')) {
      return 'bad';
    }

    if (item.smells.length > 0 || severities.includes('warning')) {
      return 'warn';
    }

    return 'ok';
  }

  protected queueResult(item: QueueItem): string {

    const parts = [item.test === null ? 'trial merge clean, no test command' : testText(item.test).replace(/^./, (first) => first.toLowerCase())];

    if (item.smells.length > 0) {
      parts.push(smellsText(item.smells));
    }

    if (item.review !== null) {
      parts.push(`AI review: ${findingsText(item.review) || 'no findings'}`);
    }

    return parts.join(' · ');
  }

  /** De zwaarste bevindingen van Claude, hoogstens drie; de rest staat in het getal. */
  protected findings(item: QueueItem): QueueFinding[] {

    return (item.review?.findings ?? []).filter((finding) => finding.severity !== 'info').slice(0, 3);
  }

  /** Laat Claude het bericht schrijven. `replace`: ook als de gebruiker het al aanpaste. */
  protected async suggest(replace: boolean): Promise<void> {

    this.writing.set(true);
    this.writeError.set(null);

    try {
      const message = await this.backend.suggestMergeMessage(this.context.root, this.context.path);

      // Wat de gebruiker intussen zelf schreef, gaat voor, tenzij hij er zelf om vroeg.
      if (replace || !this.edited()) {
        this.propose(message, 'claude');
      }
    } catch (error) {
      this.writeError.set(describeCaught(error));
    } finally {
      this.writing.set(false);
    }
  }

  /** De zin bij een bewaard oordeel: wanneer het is, en dat het over een eerdere stand gaat als de branch sindsdien veranderde. */
  protected savedScopeText(saved: { at: Date; current: boolean }): string {

    const when = new Date(saved.at).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' });

    return saved.current ? `Saved judgement from ${when}.` : `Saved judgement from ${when}, for an earlier state of this branch: compare again.`;
  }

  /** De bestanden die buiten de opdracht vallen volgens de vaste patronen of Claude, hoogstens zoveel als de leerlus per afwijzing aanneemt. */
  protected outsideFiles(dossier: MergeDossier): string[] {

    const files = new Set(dossier.scope.outside.map((file) => file.path));

    for (const item of this.scopeCheck()?.outside ?? []) {
      files.add(item.file);
    }

    return [...files].slice(0, MAX_SCOPE_REJECTION);
  }

  /** Noteert die bestanden als afwijzing in de leerlus: een bestand dat vaker buiten de opdracht valt, wordt een kandidaat-regel. */
  protected async noteRejection(dossier: MergeDossier): Promise<void> {

    this.notingRejection.set(true);
    this.scopeError.set(null);

    try {
      await this.backend.noteScopeRejection(this.context.root, this.context.branch, this.outsideFiles(dossier), '');
      this.rejectionNoted.set(true);
    } catch (error) {
      this.scopeError.set(describeCaught(error));
    } finally {
      this.notingRejection.set(false);
    }
  }

  /** Laat Claude de opdracht naast de diff leggen: de opdracht en de diff gaan daarvoor naar Anthropic. */
  protected async checkScope(): Promise<void> {

    this.checkingScope.set(true);
    this.scopeError.set(null);

    try {
      this.scopeCheck.set(await this.backend.checkDossierScope(this.context.root, this.context.path));
      this.scopeSaved.set(null);
      this.rejectionNoted.set(false);
    } catch (error) {
      this.scopeError.set(describeCaught(error));
    } finally {
      this.checkingScope.set(false);
    }
  }

  protected confirm(): void {

    if (this.canConfirm()) {
      this.ref.close({ action: this.retest() ? 'retest' : 'merge', message: this.message().trim() });
    }
  }

  /** Terug naar het voorstel van de app: een nieuwe proef-merge, en opnieuw de tests. */
  protected reset(): void {

    this.ref.close({ action: 'retest', message: '' });
  }

  private async load(): Promise<void> {

    try {
      const dossier = await this.backend.mergeDossier(this.context.root, this.context.path);
      const trial = dossier.queue !== null && dossier.queue.merge !== '';

      this.dossier.set(dossier);
      this.propose(dossier.message, trial ? (dossier.customMessage ? 'custom' : 'trial') : 'template');
      await this.loadSavedScope(dossier);
    } catch (error) {
      this.loadError.set(describeCaught(error));

      // Zonder dossier het bericht van git. In de wachtrij landt de proef-merge met zijn eigen bericht.
      if (!this.context.queued) {
        this.propose(`Merge branch '${this.context.branch}'`, 'template');
      }
    } finally {
      this.loading.set(false);
    }

    if (this.canSuggest()) {
      await this.suggest(false);
    }
  }

  /** Een oordeel van Claude uit een eerdere sessie. Dat het niet te lezen is, hoort het dossier niet te breken. */
  private async loadSavedScope(dossier: MergeDossier): Promise<void> {

    if (dossier.requests.length === 0) {
      return;
    }

    try {
      const saved = await this.backend.savedDossierScope(this.context.root, this.context.path);

      if (saved !== null) {
        this.scopeCheck.set(saved.check);
        this.scopeSaved.set({ at: saved.at, current: saved.current });
      }
    } catch {
      // Zonder bewaard oordeel is de knop er nog.
    }
  }

  private propose(message: string, source: MessageSource): void {

    this.proposed.set(message);
    this.message.set(message);
    this.source.set(source);
  }
}

/**
 * Toont het merge-dossier en vraagt of de branch gemerged mag.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function confirmMergeDossier(dialog: Dialog, context: MergeDossierContext): Promise<MergeDossierChoice | null> {

  return (await openDialog<MergeDossierChoice | null, MergeDossierContext>(dialog, MergeDossierDialog, {
    data: context,
    ariaLabelledBy: 'dossier-title',
    ariaDescribedBy: 'dossier-lines',
  })) ?? null;
}
