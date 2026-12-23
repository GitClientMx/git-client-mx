import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeDetectionStrategy, Component, computed, inject, input, signal } from '@angular/core';

import { ToastStore } from '../../core/state/toast-store';
import { Backend, SecretFinding, SecretHistory, SecretScan } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { CheckTone, DossierCheck } from './dossier-check';
import { INSTALL_FILTER_REPO, REPLACE_TEXT_COMMAND, removeFileCommand, secretPlace } from './branch-secrets-text';
import { CopiedFlag } from '../../shared/ui/copied-flag';

/** Waar een vondst in de historie voorkomt: voor welke vondst, en de commits. */
interface HistoryResult {
  key: string;
  history: SecretHistory;
}

/** Hoeveel van een hash de gebruiker leest. */
const SHORT_HASH = 8;

/**
 * "Scan this branch for secrets" in het merge-dossier (nice 73): dezelfde scan als in Changes, over wat de branch
 * sinds de basis toevoegde. De vondsten staan gemaskeerd; er is geen actie die iets wijzigt. Staat een waarde al in
 * de historie, dan komt er een korte checklist (eerst roteren, dan uit de historie halen, dan anderen waarschuwen)
 * met het commando om te kopiëren. De app voert dat commando niet uit.
 */
@Component({
  selector: 'app-branch-secrets',
  imports: [DossierCheck],
  templateUrl: './branch-secrets.html',
  styleUrl: './branch-secrets.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BranchSecrets {

  readonly root = input.required<string>();
  readonly path = input.required<string>();

  private readonly backend = inject(Backend);
  private readonly clipboard = inject(Clipboard);
  private readonly toasts = inject(ToastStore);

  protected readonly scan = signal<SecretScan | null>(null);
  protected readonly searched = signal<HistoryResult | null>(null);
  protected readonly scanning = signal(false);
  protected readonly problem = signal<string | null>(null);
  private readonly copiedFlag = new CopiedFlag<string>();
  protected readonly copied = this.copiedFlag.key;
  protected readonly short = SHORT_HASH;
  protected readonly place = secretPlace;
  protected readonly removeFile = removeFileCommand;
  protected readonly replaceText = REPLACE_TEXT_COMMAND;
  protected readonly install = INSTALL_FILTER_REPO;

  /** Nog niet gescand, bezig, niets gevonden, of vondsten (een voorbeeld weegt minder). */
  protected readonly tone = computed<CheckTone>(() => {
    const scan = this.scan();

    if (this.scanning()) {
      return 'busy';
    }

    if (scan === null) {
      return 'todo';
    }

    if (scan.findings.length === 0) {
      return scan.partial ? 'warn' : 'ok';
    }

    return scan.findings.some((finding) => !finding.low) ? 'bad' : 'warn';
  });

  protected readonly result = computed(() => {
    const scan = this.scan();

    if (this.scanning()) {
      return 'scanning the added lines…';
    }

    if (scan === null) {
      return 'not scanned yet';
    }

    if (scan.findings.length === 0) {
      return scan.partial ? 'nothing found, but not every commit was checked' : 'nothing recognisable in the added lines';
    }

    return scan.findings.length === 1 ? 'a possible secret in the added lines' : `${scan.findings.length} possible secrets in the added lines`;
  });

  /** Scant de toegevoegde regels van de branch. */
  protected async run(): Promise<void> {

    this.scanning.set(true);
    this.problem.set(null);
    this.searched.set(null);

    try {
      this.scan.set(await this.backend.scanBranchSecrets(this.root(), this.path()));
    } catch (error) {
      this.problem.set(describeCaught(error));
    } finally {
      this.scanning.set(false);
    }
  }

  /** Zoekt de commits waarin de waarde voorkwam. */
  protected async search(finding: SecretFinding): Promise<void> {

    this.problem.set(null);

    try {
      this.searched.set({ key: finding.key, history: await this.backend.findBranchSecretInHistory(this.root(), this.path(), finding.key) });
    } catch (error) {
      this.problem.set(describeCaught(error));
    }
  }

  /** Zet een commando op het klembord. */
  protected copy(command: string): void {

    if (this.clipboard.copy(command)) {
      this.copiedFlag.show(command);
    } else {
      this.toasts.error('Could not copy the command to the clipboard.');
    }
  }
}
