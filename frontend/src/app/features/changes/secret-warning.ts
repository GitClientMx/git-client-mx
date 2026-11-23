import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';

import { Icon } from '../../shared/ui/icon';

import { ChangesStore } from '../../core/state/changes-store';
import { Latest } from '../../core/state/latest';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, ChangeKind, IgnoreScope, SecretFinding, SecretHistory } from '../../core/wails/backend';
import { toAppError } from '../../core/wails/app-error';
import { describeError } from '../../core/wails/error-messages';

/** Waar een vondst in de historie voorkomt: voor welke vondst, en de commits. */
interface HistoryResult {
  key: string;
  history: SecretHistory;
}

/** Hoeveel van een hash de gebruiker leest. */
const SHORT_HASH = 8;

/**
 * Waarschuwt bij het commitpaneel als de gestagede diff een herkenbaar geheim bevat (nice 73): een token, een
 * privésleutel, een wachtwoord in een URL, of een .env-bestand. Per vondst staan het bestand, de regel, de soort
 * en een gemaskeerd begin; de waarde zelf komt de backend niet uit. Als bewijskaart in het commitpaneel: een zekere
 * vondst (rood) houdt de commit tegen, een voorbeeld in docs of tests (oranje) niet. De gebruiker kan het bestand unstagen, een nieuw bestand aan .gitignore toevoegen, een
 * regel afzetten ("geen geheim", bewaard per repository), of zoeken of de waarde al in de historie staat.
 */
@Component({
  selector: 'app-secret-warning',
  imports: [Icon],
  templateUrl: './secret-warning.html',
  styleUrl: './secret-warning.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SecretWarning {

  private readonly backend = inject(Backend);
  private readonly changes = inject(ChangesStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly latest = new Latest();

  protected readonly findings = signal<SecretFinding[]>([]);
  protected readonly dismissed = signal(0);
  protected readonly searched = signal<HistoryResult | null>(null);
  protected readonly problem = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly short = SHORT_HASH;

  /**
   * Of er een zekere vondst is; vondsten in documentatie en tests zijn zachter. Een zekere vondst houdt
   * de commit in het commitpaneel tegen, tot het bestand eruit is of de regel als "Not a secret" is gemarkeerd.
   */
  readonly blocking = computed(() => this.findings().some((finding) => !finding.low));

  constructor() {

    effect(() => {
      const root = this.repositories.repository()?.root ?? null;
      const staged = this.changes.staged();

      // De status verandert bij elke verversing; ook een nieuwe inhoud van hetzelfde bestand levert dan een nieuwe scan.
      this.changes.status();
      untracked(() => void this.scan(root, staged.length > 0));
    });
  }

  /** Een bestand dat nieuw is, kan aan .gitignore: een bestand dat al gevolgd werd, blijft in de repository. */
  protected canIgnore(path: string): boolean {

    return this.changes.staged().some((file) => file.path === path && file.staged === ChangeKind.ChangeAdded);
  }

  /** Haalt het bestand uit de index; de wijziging blijft in de werkmap. */
  protected async unstage(path: string): Promise<void> {

    await this.changes.unstage([path]);
  }

  /** Zet een regel voor het bestand in .gitignore en haalt het uit de index. */
  protected async ignore(path: string): Promise<void> {

    const result = await this.changes.ignore(path, IgnoreScope.IgnoreFile);

    if (result !== null && result.tracked.includes(path)) {
      await this.changes.stopTracking([path]);
    }
  }

  /** Zegt dat deze regel geen geheim is; de melding komt niet terug, ook niet na een herstart. */
  protected async dismiss(finding: SecretFinding): Promise<void> {

    await this.act((root) => this.backend.dismissSecrets(root, [finding.key]));
  }

  /** Haalt de afgezette meldingen van deze repository terug. */
  protected async restore(): Promise<void> {

    await this.act((root) => this.backend.restoreDismissedSecrets(root));
  }

  /** Zoekt de commits waarin de waarde voorkwam. */
  protected async search(finding: SecretFinding): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    this.problem.set(null);

    try {
      this.searched.set({ key: finding.key, history: await this.backend.findSecretInHistory(root, finding.key) });
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
    }
  }

  /** De plek van een vondst in woorden: het bestand, met de regel als die er is. */
  protected place(finding: SecretFinding): string {

    return finding.line > 0 ? `${finding.path}:${finding.line}` : finding.path;
  }

  private async act(action: (root: string) => Promise<void>): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    this.problem.set(null);
    this.busy.set(true);

    try {
      await action(root);
      await this.scan(root, true);
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
    } finally {
      this.busy.set(false);
    }
  }

  /** Scant de gestagede diff. Een scan die mislukt, laat geen waarschuwing zien: ze is een hulp en geen voorwaarde. */
  private async scan(root: string | null, anyStaged: boolean): Promise<void> {

    const isCurrent = this.latest.next();

    if (root === null || !anyStaged) {
      this.findings.set([]);
      this.dismissed.set(0);
      this.searched.set(null);

      return;
    }

    try {
      const result = await this.backend.scanSecrets(root);

      if (isCurrent()) {
        this.findings.set(result.findings);
        this.dismissed.set(result.dismissed);

        if (this.searched() !== null && !result.findings.some((finding) => finding.key === this.searched()?.key)) {
          this.searched.set(null);
        }
      }
    } catch {
      if (isCurrent()) {
        this.findings.set([]);
      }
    }
  }
}
