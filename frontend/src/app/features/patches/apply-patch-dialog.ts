import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { toAppError } from '../../core/wails/app-error';
import { ApplyOptions, ApplyPreview, Backend, PatchInput } from '../../core/wails/backend';
import { describeErrorDetailed } from '../../core/wails/error-messages';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';

/** Wat de gebruiker koos: de patch en hoe hij toegepast wordt. */
export interface ApplyChoice {
  input: PatchInput;
  options: ApplyOptions;
}

/**
 * Apply patch… (ROADMAP 49): kies een bestand of plak de patch, bekijk wat er verandert, en pas hem toe. Het voorbeeld
 * komt van `git apply --check`: er verandert niets zolang Apply niet is ingedrukt. Past de patch niet schoon, dan kan
 * een driewegsamenvoeging soms wel; de conflicten staan dan in de bestanden. Een patch met een mailkop
 * (`git format-patch`) kan ook als commit, met zijn auteur en bericht.
 */
@Component({
  selector: 'app-apply-patch-dialog',
  imports: [InputText, ChangedChecked],
  template: `
    <div class="dialog dialog--wide apply">
      <h2 id="apply-title" class="dialog__title">Apply patch</h2>
      <p id="apply-message" class="dialog__message">
        Choose a patch file or paste the patch. Nothing changes until you press Apply; Undo puts the files back.
      </p>

      <div class="apply__source">
        <button type="button" class="button" (click)="chooseFile()">Choose file…</button>
        @if (file() !== null) {
          <code class="apply__file selectable" [title]="file()">{{ file() }}</code>
        }
      </div>
      <label class="field">
        <span>Or paste the patch</span>
        <textarea
          class="field__input apply__text"
          rows="6"
          spellcheck="false"
          aria-label="Patch text"
          [value]="text()"
          (appInput)="onText($event)"
          (change)="check()"
        ></textarea>
      </label>

      @if (error() !== '') {
        <p class="dialog__error" role="alert">{{ error() }}</p>
      }

      @if (preview(); as preview) {
        <section class="apply__preview" aria-live="polite">
          @if (preview.applies) {
            <p class="apply__ok">
              {{ preview.files.length }} {{ preview.files.length === 1 ? 'file' : 'files' }} change: +{{ preview.added }} −{{ preview.deleted }}
            </p>
          } @else {
            <p class="dialog__error" role="alert">This patch does not apply.</p>
            @if (preview.problem !== '') {
              <pre class="apply__problem selectable">{{ preview.problem }}</pre>
            }
          }
          <ul class="apply__files">
            @for (item of preview.files; track item.path) {
              <li>
                <span class="selectable">{{ item.oldPath !== '' ? item.oldPath + ' → ' : '' }}{{ item.path }}</span>
                <span class="apply__counts">{{ item.binary ? 'binary' : '+' + item.added + ' −' + item.deleted }}</span>
              </li>
            }
          </ul>

          @if (preview.canThreeWay || threeWay()) {
            <label class="dialog__option">
              <input type="checkbox" [checked]="threeWay()" (appChecked)="setThreeWay($event)" />
              <span>Try a three-way merge. Anything that still clashes is left as a conflict in the file.</span>
            </label>
          }
          @if (preview.mailbox) {
            <label class="dialog__option">
              <input type="checkbox" [checked]="asCommit()" (appChecked)="asCommit.set($event)" />
              <span>Apply as a commit by {{ preview.author }}: “{{ preview.subject }}”</span>
            </label>
          }
        </section>
      }

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="button" class="button" [disabled]="!hasInput() || checking()" (click)="check()">Check</button>
        <button type="button" class="button button--primary" cdkFocusInitial [disabled]="!canApply()" (click)="apply()">Apply</button>
      </div>
    </div>
  `,
  styles: `
    .apply__source {
      display: flex;
      align-items: center;
      gap: var(--space-2);
    }

    .apply__file {
      overflow: hidden;
      color: var(--color-text-muted);
      text-overflow: ellipsis;
      white-space: nowrap;
    }

    .apply__text {
      font-family: var(--font-mono);
      font-size: var(--font-size-sm);
      resize: vertical;
    }

    .apply__preview {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
    }

    .apply__ok {
      font-weight: 600;
    }

    .apply__problem {
      margin: 0;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      white-space: pre-wrap;
    }

    .apply__files {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      max-height: 160px;
      margin: 0;
      overflow-y: auto;
      padding: 0;
      list-style: none;

      li {
        display: flex;
        justify-content: space-between;
        gap: var(--space-3);
      }
    }

    .apply__counts {
      color: var(--color-text-muted);
      white-space: nowrap;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class ApplyPatchDialog {

  protected readonly ref = inject<DialogRef<ApplyChoice | null>>(DialogRef);
  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  protected readonly text = signal('');
  protected readonly file = signal<string | null>(null);
  protected readonly preview = signal<ApplyPreview | null>(null);
  protected readonly error = signal('');
  protected readonly checking = signal(false);
  protected readonly threeWay = signal(false);
  protected readonly asCommit = signal(false);

  protected readonly input = computed<PatchInput>(() => ({ text: this.file() === null ? this.text() : '', file: this.file() ?? '' }));
  protected readonly hasInput = computed(() => this.file() !== null || this.text().trim() !== '');
  protected readonly canApply = computed(() => this.preview()?.applies === true && !this.checking());

  /** Laat de gebruiker een patchbestand kiezen en bekijkt het meteen. */
  protected async chooseFile(): Promise<void> {

    try {
      const path = await this.backend.chooseOpenFile('Choose a patch');

      if (path === null) {
        return;
      }

      this.file.set(path);
      this.text.set('');
      await this.check();
    } catch (error) {
      this.error.set(describeErrorDetailed(toAppError(error)));
    }
  }

  /** Geplakte tekst vervangt een gekozen bestand; het oude voorbeeld klopt dan niet meer. */
  protected onText(value: string): void {

    this.text.set(value);
    this.file.set(null);
    this.preview.set(null);
    this.error.set('');
  }

  protected setThreeWay(value: boolean): void {

    this.threeWay.set(value);
    void this.check();
  }

  /** Vraagt git wat er zou gebeuren; er verandert niets. */
  protected async check(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || !this.hasInput()) {
      return;
    }

    this.checking.set(true);
    this.error.set('');

    try {
      const preview = await this.backend.previewPatch(root, this.input(), this.threeWay());

      this.preview.set(preview);

      if (!preview.mailbox) {
        this.asCommit.set(false);
      }
    } catch (error) {
      this.preview.set(null);
      this.error.set(describeErrorDetailed(toAppError(error)));
    } finally {
      this.checking.set(false);
    }
  }

  protected apply(): void {

    this.ref.close({
      input: this.input(),
      options: { threeWay: this.threeWay(), commit: this.asCommit() },
    });
  }
}

/**
 * Vraagt welke patch toegepast moet worden en hoe.
 *
 * @returns de keuze, of `null` bij annuleren.
 */
export async function askApplyPatch(dialog: Dialog): Promise<ApplyChoice | null> {

  return (await openDialog<ApplyChoice | null>(dialog, ApplyPatchDialog, {
    role: 'dialog',
    ariaLabelledBy: 'apply-title',
    ariaDescribedBy: 'apply-message',
  })) ?? null;
}
