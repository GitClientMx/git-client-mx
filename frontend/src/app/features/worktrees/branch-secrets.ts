import { Clipboard } from '@angular/cdk/clipboard';
import { ChangeDetectionStrategy, Component, inject, input, signal } from '@angular/core';

import { toAppError } from '../../core/wails/app-error';
import { Backend, SecretFinding, SecretHistory, SecretScan } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { Icon } from '../../shared/ui/icon';
import { INSTALL_FILTER_REPO, REPLACE_TEXT_COMMAND, removeFileCommand, secretPlace } from './branch-secrets-text';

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
  imports: [Icon],
  templateUrl: './branch-secrets.html',
  styleUrl: './branch-secrets.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BranchSecrets {

  readonly root = input.required<string>();
  readonly path = input.required<string>();

  private readonly backend = inject(Backend);
  private readonly clipboard = inject(Clipboard);

  protected readonly scan = signal<SecretScan | null>(null);
  protected readonly searched = signal<HistoryResult | null>(null);
  protected readonly scanning = signal(false);
  protected readonly problem = signal<string | null>(null);
  protected readonly copied = signal<string | null>(null);
  protected readonly short = SHORT_HASH;
  protected readonly place = secretPlace;
  protected readonly removeFile = removeFileCommand;
  protected readonly replaceText = REPLACE_TEXT_COMMAND;
  protected readonly install = INSTALL_FILTER_REPO;

  /** Scant de toegevoegde regels van de branch. */
  protected async run(): Promise<void> {

    this.scanning.set(true);
    this.problem.set(null);
    this.searched.set(null);

    try {
      this.scan.set(await this.backend.scanBranchSecrets(this.root(), this.path()));
    } catch (error) {
      this.problem.set(describeError(toAppError(error)));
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
      this.problem.set(describeError(toAppError(error)));
    }
  }

  /** Zet een commando op het klembord. */
  protected copy(command: string): void {

    this.clipboard.copy(command);
    this.copied.set(command);
  }
}
