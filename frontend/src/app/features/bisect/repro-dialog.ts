import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { ReproStore } from '../../core/state/repro-store';
import { ReproPhase } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { inputValue, plural } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';

/** Wat de dialoog vooraf invult. */
export interface ReproDialogData {
  /** De commit zonder het probleem, zoals de gebruiker hem in Historie aanwees. */
  good: string;
}

/**
 * Zoekt met een script de eerste foute commit: de gebruiker plakt een script dat faalt waar het
 * probleem is en slaagt waar het niet is, kiest een goede en een foute commit en laat `git bisect run`
 * zoeken in een wegwerp-worktree. De dialoog toont het script, vraagt om bevestiging omdat het met de
 * rechten van de gebruiker draait, laat de voortgang zien en toont aan het eind de schuldige commit met
 * de vraag en aanpak uit zijn intent-notes. Sluiten laat een lopende zoektocht doorlopen.
 */
@Component({
  selector: 'app-repro-dialog',
  template: `
    <section class="dialog dialog--wide repro">
      <h2 id="repro-title" class="dialog__title">Find the first bad commit with a script</h2>

      @if (store.repro(); as repro) {
        @if (repro.running) {
          <p id="repro-message" class="dialog__message" aria-live="polite">{{ progress() }}</p>
        } @else {
          <p id="repro-message" class="dialog__message">{{ outcome() }}</p>
        }

        @if (repro.culprit; as culprit) {
          <div class="repro__culprit">
            <strong>{{ culprit.hash.slice(0, 7) }} {{ culprit.subject }}</strong>
            <span class="repro__meta">{{ culprit.author }} · {{ culprit.date.slice(0, 10) }}</span>
            @for (intent of culprit.intents; track $index) {
              <p class="repro__intent"><strong>Request:</strong> {{ intent.request }}</p>
              @if (intent.approach) {
                <p class="repro__intent"><strong>Approach:</strong> {{ intent.approach }}</p>
              }
            }
            @if (culprit.intents.length === 0) {
              <p class="repro__meta">No request is recorded for this commit.</p>
            }
          </div>
        }

        @if (repro.keptScript) {
          <p class="dialog__hint">The script is kept at <span class="mono selectable">{{ repro.keptScript }}</span>.</p>
        } @else if (!repro.running) {
          <p class="dialog__hint">The temporary script was removed.</p>
        }
        @if (repro.snapshot) {
          <p class="dialog__hint">A snapshot of your working folder was taken first; your files were not touched.</p>
        }

        <details class="repro__output">
          <summary>Script and output</summary>
          <pre class="mono selectable">{{ repro.script }}</pre>
          <pre class="mono selectable">{{ repro.output || 'No output yet.' }}</pre>
        </details>
      } @else {
        <p id="repro-message" class="dialog__message">
          The script runs on this computer with your permissions: it can read and change any file you can. It runs only in a temporary copy of the
          repository, on the bad commit first (it must fail) and on the good commit (it must succeed), then at every step of git bisect run.
          Exit code 0 means good, 125 can't test this commit, 1 to 127 bad.
        </p>
        <label class="dialog__hint" for="repro-script">Script (sh)</label>
        <textarea
          id="repro-script"
          class="field__input repro__script"
          rows="8"
          autocomplete="off"
          spellcheck="false"
          cdkFocusInitial
          placeholder="npm test -- export.spec.ts"
          [value]="script()"
          (input)="script.set(value($event))"
        ></textarea>
        <div class="repro__commits">
          <label class="dialog__hint">
            Good commit (no problem)
            <input class="field__input mono" autocomplete="off" spellcheck="false" [value]="good()" (input)="good.set(value($event))" />
          </label>
          <label class="dialog__hint">
            Bad commit (empty is HEAD)
            <input class="field__input mono" autocomplete="off" spellcheck="false" placeholder="HEAD" [value]="bad()" (input)="bad.set(value($event))" />
          </label>
        </div>
        <label class="dialog__option">
          <input type="checkbox" [checked]="keep()" (change)="keep.set(checked($event))" />
          Keep the script file afterwards, for example as a test
        </label>
        <label class="dialog__option">
          <input type="checkbox" [checked]="confirmed()" (change)="confirmed.set(checked($event))" />
          I have read this script and want to run it with my permissions
        </label>
      }

      @if (message(); as text) {
        <p class="dialog__error" role="alert">{{ text }}</p>
      }

      <div class="dialog__actions">
        @if (store.repro(); as repro) {
          @if (repro.running) {
            <button type="button" class="button" [disabled]="store.busy()" (click)="store.cancel()">Cancel search</button>
          } @else {
            <button type="button" class="button" [disabled]="store.busy()" (click)="store.dismiss()">New search</button>
            @if (repro.culprit; as culprit) {
              <button type="button" class="button" (click)="show(culprit.hash)">Show commit</button>
            }
          }
        }
        <button type="button" class="button" [class.button--primary]="!store.repro()?.running && store.repro() !== null" (click)="ref.close()">
          {{ store.repro()?.running ? 'Hide' : 'Close' }}
        </button>
        @if (store.repro() === null) {
          <button type="button" class="button button--primary" [disabled]="!canStart()" (click)="start()">Run script</button>
        }
      </div>
    </section>
  `,
  styles: `
    .repro__script,
    .repro__output pre {
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
    }

    .repro__commits {
      display: grid;
      grid-template-columns: 1fr 1fr;
      gap: var(--space-3);
    }

    .repro__culprit {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-2) var(--space-3);
      border-left: 4px solid var(--color-danger);
      background: var(--color-bg-subtle);
    }

    .repro__meta {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .repro__intent {
      margin: 0;
    }

    .repro__output pre {
      max-height: 240px;
      margin: var(--space-1) 0 0;
      overflow: auto;
      white-space: pre-wrap;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ReproDialog {

  protected readonly store = inject(ReproStore);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);
  private readonly navigation = inject(FileNavigation);
  private readonly data = inject<ReproDialogData>(DIALOG_DATA);

  protected readonly script = signal('');
  protected readonly good = signal(this.data.good);
  protected readonly bad = signal('');
  protected readonly keep = signal(false);
  protected readonly confirmed = signal(false);
  protected readonly message = errorText(this.store.error, true);

  protected readonly canStart = computed(() => this.script().trim() !== '' && this.good().trim() !== '' && this.confirmed() && !this.store.busy());
  /** Waar de zoektocht is, voor de regel boven de voortgang. */
  protected readonly progress = computed(() => {
    const repro = this.store.repro();

    if (repro === null) {
      return '';
    }

    if (repro.phase === ReproPhase.ReproChecking) {
      return 'Checking that the script fails on the bad commit and succeeds on the good one…';
    }

    const left = repro.stepsLeft >= 0 ? `, about ${plural(repro.stepsLeft, 'step')} left` : '';

    return `Searching: the script ran on ${plural(repro.tested, 'commit')}${left}.`;
  });
  /** Hoe de zoektocht afliep. */
  protected readonly outcome = computed(() => {
    const repro = this.store.repro();

    switch (repro?.phase) {
      case ReproPhase.ReproFound:
        return 'The first bad commit is:';
      case ReproPhase.ReproCancelled:
        return 'The search was cancelled.';
      default:
        return repro?.problem ?? '';
    }
  });

  constructor() {

    void this.store.load();
  }

  protected start(): void {

    void this.store.start(this.script(), this.bad(), this.good(), this.keep());
  }

  protected show(hash: string): void {

    void this.navigation.showCommit(hash);
    this.ref.close();
  }

  protected value(event: Event): string {

    return inputValue(event);
  }

  protected checked(event: Event): boolean {

    return (event.target as HTMLInputElement).checked;
  }
}

/** Opent de dialoog voor het zoeken met een script; `good` is de commit zonder het probleem. */
export async function findWithScript(dialog: Dialog, good: string): Promise<void> {

  await openDialog<void, ReproDialogData>(dialog, ReproDialog, { data: { good }, ariaLabelledBy: 'repro-title', ariaDescribedBy: 'repro-message' });
}
