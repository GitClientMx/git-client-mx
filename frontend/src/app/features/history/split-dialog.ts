import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, Operation, SplitPlan, SplitRequest, SplitSuggestion } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { showSent } from '../assistant/sent-dialog';
import {
  Assignment,
  MAX_SPLIT_COMMITS,
  fromProposal,
  initialAssignment,
  perFile,
  removeCommit,
  splitProblems,
  toSplitRequest,
  unitFiles,
} from './split-units';
import { ChangedChecked, ChangedText, InputText } from '../../shared/ui/field-events';

/**
 * Verdeelt de commits van een commit tot HEAD opnieuw over nieuwe commits (ROADMAP 40): per hunk, of
 * per bestand voor wat niet te delen is (nieuw, verwijderd, hernoemd, binair). Alles begint in de
 * eerste commit; de gebruiker wijst hunks aan andere commits toe en geeft elke commit een bericht.
 *
 * De app bouwt de commits zonder de werkmap aan te raken en controleert dat de boom van de laatste
 * gelijk is aan die van de oude kop. Staan er gepushte commits tussen, dan moet de gebruiker
 * bevestigen dat hij daarna geforceerd pusht.
 *
 * Staat geen van de commits op een remote, dan kan Claude een verdeling voorstellen (ROADMAP 105). Dat vult
 * alleen deze dialoog; splitsen doet de gebruiker zelf.
 */
@Component({
  selector: 'app-split-dialog',
  imports: [InputText, ChangedText, ChangedChecked],
  template: `
    <div class="dialog dialog--wide split">
      <h2 id="split-title" class="dialog__title">Split into commits</h2>
      <p id="split-message" class="dialog__message">
        The {{ plural(plan.commits.length, 'commit') }} from
        <strong>{{ plan.commits[0].subject }}</strong> up to {{ plan.branch }} are replaced by the commits below. Give each change to the
        commit it belongs to. Your files and staged changes do not change, and Undo brings the old commits back.
      </p>

      <div class="split__commits">
        @for (message of messages(); track $index; let index = $index) {
          <div class="split__commit">
            <span class="split__number">{{ index + 1 }}</span>
            <input
              class="split__message"
              type="text"
              placeholder="Commit message"
              [attr.aria-label]="'Message of commit ' + (index + 1)"
              [value]="message"
              (appInput)="setMessage(index, $event)"
            />
            <span class="split__count">{{ plural(countOf(index), 'change') }}</span>
            <button type="button" class="button button--small" [disabled]="messages().length <= 2" (click)="remove(index)">Remove</button>
          </div>
        }
        <div class="split__tools">
          <button type="button" class="button button--small" [disabled]="messages().length >= max" (click)="add()">Add a commit</button>
          <button type="button" class="button button--small" title="One commit per file, in the order of the list" (click)="splitPerFile()">
            One commit per file
          </button>
          @if (!rewritesPushed) {
            @if (suggesting()) {
              <button type="button" class="button button--small" (click)="stop()">Stop</button>
              <span class="split__count" role="status">Claude is reading the changes…</span>
            } @else {
              <button
                type="button"
                class="button button--small"
                title="Claude proposes the commits and messages; you change them and split yourself. The changes are sent to Anthropic."
                (click)="suggest(false)"
              >
                Suggest with Claude
              </button>
              <button type="button" class="button button--small" (click)="suggest(true)">Show what is sent</button>
            }
          }
        </div>
        @if (error(); as failure) {
          <p class="dialog__error" role="alert">{{ describe(failure) }}</p>
        }
      </div>

      <ul class="split__files">
        @for (file of files; track file.path) {
          <li class="split__file">
            <div class="split__path">
              <code class="selectable">{{ file.path }}</code>
              <span class="split__change">{{ file.change }}{{ file.oldPath ? ' from ' + file.oldPath : '' }}</span>
            </div>
            @for (unit of file.units; track unit.key) {
              <div class="split__unit">
                <label class="split__assign">
                  <span class="split__label">{{ unit.label }}</span>
                  @if (unit.hunk >= 0) {
                    <span class="split__stat">+{{ unit.added }} −{{ unit.removed }}</span>
                  }
                  <select [attr.aria-label]="'Commit for ' + file.path + ' ' + unit.label" (appChange)="assign(unit.key, $event)">
                    @for (message of messages(); track $index; let index = $index) {
                      <option [value]="index" [selected]="assignment()[unit.key] === index">{{ index + 1 }}. {{ shortMessage(message) }}</option>
                    }
                  </select>
                </label>
                @if (unit.preview) {
                  <pre class="split__preview">{{ unit.preview }}</pre>
                }
              </div>
            }
          </li>
        }
      </ul>

      @if (rewritesPushed) {
        <label class="dialog__option">
          <input type="checkbox" [checked]="allowPushed()" (appChecked)="allowPushed.set($event)" />
          Some of these commits are already on a remote. I know I must force push afterwards.
        </label>
      }
      @if (visibleProblems().length > 0) {
        <ul class="split__problems">
          @for (problem of visibleProblems(); track problem) {
            <li>{{ problem }}</li>
          }
        </ul>
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button button--primary" [disabled]="!canSplit()" (click)="split()">
          Split into {{ messages().length }} commits
        </button>
      </div>
    </div>
  `,
  styles: `
    .split__commits {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
    }

    .split__commit {
      display: grid;
      grid-template-columns: auto 1fr auto auto;
      align-items: center;
      gap: var(--space-2);
    }

    .split__number {
      min-width: 1.5em;
      color: var(--color-text-muted);
      text-align: right;
    }

    .split__message {
      min-width: 0;
      padding: var(--space-1) var(--space-2);
      border: 1px solid var(--color-border);
      border-radius: 4px;
      background: var(--color-bg);
      color: var(--color-text);
      font: inherit;
    }

    .split__count,
    .split__change,
    .split__stat {
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .split__tools {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
    }

    .split__files {
      max-height: 22rem;
      margin: 0;
      padding: 0;
      overflow-y: auto;
      list-style: none;
    }

    .split__file {
      padding: var(--space-2) 0;
      border-top: 1px solid var(--color-border);
    }

    .split__path {
      display: flex;
      gap: var(--space-2);
      align-items: baseline;
    }

    .split__unit {
      margin: var(--space-1) 0 0 var(--space-3);
    }

    .split__assign {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .split__label {
      flex: 1;
      overflow: hidden;
      font-family: var(--font-mono);
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .split__preview {
      max-height: 7rem;
      margin: var(--space-1) 0 0;
      overflow: auto;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .split__problems {
      margin: 0;
      padding-left: var(--space-4);
      color: var(--color-warning);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SplitDialog {

  protected readonly plan = inject<SplitPlan>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<SplitRequest | null>>(DialogRef);

  protected readonly files = unitFiles(this.plan);
  protected readonly max = MAX_SPLIT_COMMITS;
  protected readonly plural = plural;

  protected readonly messages = signal<string[]>(['', '']);
  protected readonly assignment = signal<Assignment>(initialAssignment(this.files));
  protected readonly allowPushed = signal(false);
  /** Of een van de commits die vervangen worden al op een remote staat. */
  protected readonly rewritesPushed = this.plan.commits.some((commit) => commit.pushed);

  protected readonly problems = computed(() => splitProblems(this.messages(), this.assignment()));
  /** De problemen pas tonen als de gebruiker iets deed: bij het openen mist alles nog. */
  private readonly touched = signal(false);
  protected readonly visibleProblems = computed(() => (this.touched() ? this.problems() : []));
  protected readonly canSplit = computed(() => this.problems().length === 0 && (!this.rewritesPushed || this.allowPushed()));

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);

  protected readonly suggesting = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly describe = describeError;

  private current: Operation<SplitSuggestion> | null = null;
  /** Na sluiten of Stop gaat er niets meer naar Claude, ook niet als de preview nog onderweg was. */
  private stopped = false;

  constructor() {

    inject(DestroyRef).onDestroy(() => this.stop());
  }

  /**
   * Vraagt Claude om een verdeling en zet die in de dialoog. Vraagt de repository om bevestiging, of is `show` gezet, dan
   * komt eerst het venster met de exacte tekst; sluiten daarvan is niet versturen.
   */
  protected async suggest(show: boolean): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || this.suggesting()) {
      return;
    }

    this.stopped = false;
    this.error.set(null);
    this.suggesting.set(true);

    try {
      const preview = await this.backend.previewSplit(root, this.plan.commits[0].hash, this.plan.head);
      let excluded: string[] = [];

      if (!this.stopped && (show || preview.confirm)) {
        const choice = await showSent(this.dialog, { preview, setConfirm: (confirm) => this.backend.setConfirmBeforeSending(root, confirm) });

        if (choice === null) {
          this.stopped = true;
        } else {
          excluded = choice.excluded;
        }
      }

      if (this.stopped) {
        await this.backend.discardPreview(preview.prompt.id);

        return;
      }

      const operation = this.backend.sendSplit(root, preview.prompt.id, excluded);
      this.current = operation;
      this.apply(await operation.result);
    } catch (error) {
      const failure = toAppError(error);

      // Stoppen is geen fout om te tonen.
      if (failure.code !== 'cancelled') {
        this.error.set(failure);
      }
    } finally {
      this.current = null;
      this.suggesting.set(false);
    }
  }

  protected stop(): void {

    this.stopped = true;
    this.current?.cancel();
  }

  private apply(suggestion: SplitSuggestion): void {

    const proposal = fromProposal(suggestion.commits);

    this.touched.set(true);
    this.messages.set(proposal.messages);
    this.assignment.set(proposal.assignment);
  }

  protected countOf(index: number): number {

    return Object.values(this.assignment()).filter((value) => value === index).length;
  }

  protected shortMessage(message: string): string {

    return message.trim() === '' ? '(no message yet)' : message.length > 40 ? `${message.slice(0, 40)}…` : message;
  }

  protected setMessage(index: number, value: string): void {

    this.touched.set(true);
    this.messages.update((messages) => messages.map((message, i) => (i === index ? value : message)));
  }

  protected assign(key: string, value: string): void {

    const index = Number(value);

    this.touched.set(true);
    this.assignment.update((assignment) => ({ ...assignment, [key]: index }));
  }

  protected add(): void {

    this.messages.update((messages) => [...messages, '']);
  }

  protected remove(index: number): void {

    this.touched.set(true);
    this.messages.update((messages) => messages.filter((_message, i) => i !== index));
    this.assignment.update((assignment) => removeCommit(assignment, index));
  }

  /** Elk bestand zijn eigen commit, met de bestandsnaam als begin van het bericht. */
  protected splitPerFile(): void {

    this.touched.set(true);
    const count = Math.min(this.files.length, MAX_SPLIT_COMMITS);

    this.messages.update((messages) => Array.from({ length: Math.max(count, 2) }, (_unused, i) => messages[i] ?? ''));
    this.assignment.set(perFile(this.files));
  }

  protected split(): void {

    this.ref.close(toSplitRequest(this.plan, this.files, this.messages(), this.assignment(), this.allowPushed()));
  }
}

/**
 * Vraagt hoe de commits van het plan verdeeld worden.
 *
 * @returns het verzoek, of `null` bij annuleren.
 */
export async function askSplit(dialog: Dialog, plan: SplitPlan): Promise<SplitRequest | null> {

  return (await openDialog<SplitRequest | null, SplitPlan>(dialog, SplitDialog, {
    data: plan,
    role: 'dialog',
    ariaLabelledBy: 'split-title',
    ariaDescribedBy: 'split-message',
  })) ?? null;
}
