import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { AssistantStore } from '../../core/state/assistant-store';
import { Backend, MergeDossier, ScopeCheck } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { CheckTone, DossierCheck } from './dossier-check';
import { scopeReasonLabel, scopeText } from './dossier-scope-text';

/** Hoeveel bestanden één afwijzing uit het dossier hoogstens noemt; zoals `MaxScopeRejectionFiles` in Go. */
const MAX_SCOPE_REJECTION = 20;

/**
 * De controle "Request and diff" in het merge-dossier (67): welke bestanden volgens vaste patronen buiten de opdracht
 * vallen, en op verzoek het oordeel van de AI, dat de opdracht naast de diff legt. Een bewaard oordeel uit een eerdere
 * sessie staat er meteen; de bestanden erbuiten kun je als afwijzing noteren voor de leerlus.
 */
@Component({
  selector: 'app-scope-check',
  imports: [DossierCheck, Icon],
  templateUrl: './scope-check.html',
  styleUrl: './scope-check.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ScopeCheckSection {

  private readonly backend = inject(Backend);
  protected readonly assistant = inject(AssistantStore);

  readonly root = input.required<string>();
  /** De worktree van de agent. */
  readonly path = input.required<string>();
  readonly branch = input.required<string>();
  readonly dossier = input.required<MergeDossier>();

  protected readonly scopeText = scopeText;
  protected readonly scopeReasonLabel = scopeReasonLabel;
  /** Zoveel bestanden buiten de opdracht staan er per stuk; de rest staat in het getal. */
  protected readonly shownScope = 10;

  /** Het oordeel van de AI over de diff tegenover de opdracht, op verzoek. */
  protected readonly scopeCheck = signal<ScopeCheck | null>(null);
  protected readonly checkingScope = signal(false);
  protected readonly scopeError = signal<string | null>(null);
  /** Wanneer het getoonde oordeel bewaard is, en of het nog bij de huidige stand van de branch hoort; null als het net gevraagd is. */
  protected readonly scopeSaved = signal<{ at: Date; current: boolean } | null>(null);
  protected readonly notingRejection = signal(false);
  protected readonly rejectionNoted = signal(false);

  /** Zonder opdracht in het dossier valt er niets te vergelijken, dus dan ook geen knop. */
  protected readonly canCheck = computed(() => this.dossier().requests.length > 0 && this.assistant.heavyReady());

  protected readonly tone = computed<CheckTone>(() => {
    const check = this.scopeCheck();

    if (this.checkingScope()) {
      return 'busy';
    }

    if (this.dossier().scope.outside.length > 0 || (check?.outside.length ?? 0) > 0) {
      return 'warn';
    }

    return check === null ? 'todo' : 'claude';
  });

  protected readonly result = computed(() => {
    const check = this.scopeCheck();
    const outside = this.dossier().scope.outside;

    if (this.checkingScope()) {
      return `${this.assistant.heavyLabel()} is comparing…`;
    }

    if (check !== null) {
      return `AI: ${check.summary}`;
    }

    return outside.length > 0 ? scopeText(outside) : `${this.assistant.heavyLabel()} can lay the request next to the diff`;
  });

  /** De bestanden die buiten de opdracht vallen volgens de vaste patronen of de AI, hoogstens zoveel als de leerlus per afwijzing aanneemt. */
  protected readonly outsideFiles = computed(() => {
    const files = new Set(this.dossier().scope.outside.map((file) => file.path));

    for (const item of this.scopeCheck()?.outside ?? []) {
      files.add(item.file);
    }

    return [...files].slice(0, MAX_SCOPE_REJECTION);
  });

  constructor() {

    // Een oordeel uit een eerdere sessie, één keer per worktree.
    effect(() => {
      const root = this.root();
      const path = this.path();
      const asked = this.dossier().requests.length > 0;

      if (asked) {
        untracked(() => void this.loadSaved(root, path));
      }
    });
  }

  /** De zin bij een bewaard oordeel: wanneer het is, en dat het over een eerdere stand gaat als de branch sindsdien veranderde. */
  protected savedScopeText(saved: { at: Date; current: boolean }): string {

    const when = new Date(saved.at).toLocaleString('en-GB', { dateStyle: 'medium', timeStyle: 'short' });

    return saved.current ? `Saved judgement from ${when}.` : `Saved judgement from ${when}, for an earlier state of this branch: compare again.`;
  }

  /** Noteert die bestanden als afwijzing in de leerlus: een bestand dat vaker buiten de opdracht valt, wordt een kandidaat-regel. */
  protected async noteRejection(): Promise<void> {

    this.notingRejection.set(true);
    this.scopeError.set(null);

    try {
      await this.backend.noteScopeRejection(this.root(), this.branch(), this.outsideFiles(), '');
      this.rejectionNoted.set(true);
    } catch (error) {
      this.scopeError.set(describeCaught(error));
    } finally {
      this.notingRejection.set(false);
    }
  }

  /** Laat de AI de opdracht naast de diff leggen: de opdracht en de diff gaan daarvoor naar de aanbieder. */
  protected async checkScope(): Promise<void> {

    this.checkingScope.set(true);
    this.scopeError.set(null);

    try {
      this.scopeCheck.set(await this.backend.checkDossierScope(this.root(), this.path()));
      this.scopeSaved.set(null);
      this.rejectionNoted.set(false);
    } catch (error) {
      this.scopeError.set(describeCaught(error));
    } finally {
      this.checkingScope.set(false);
    }
  }

  /** Een oordeel van de AI uit een eerdere sessie. Dat het niet te lezen is, hoort het dossier niet te breken. */
  private async loadSaved(root: string, path: string): Promise<void> {

    try {
      const saved = await this.backend.savedDossierScope(root, path);

      if (saved !== null) {
        this.scopeCheck.set(saved.check);
        this.scopeSaved.set({ at: saved.at, current: saved.current });
      }
    } catch {
      // Zonder bewaard oordeel is de knop er nog.
    }
  }
}
