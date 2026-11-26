import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { UndoStore } from '../../core/state/undo-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, HealthReport } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import type { HealthContext } from './health-dialog';
import { MaintenancePanel } from './maintenance-panel';
import { HealthSection, autoCrlfText, healthSections, isHealthy } from './health-report';

const BADGES: Record<HealthSection['tone'], string> = {
  ok: 'OK',
  info: 'Note',
  warning: 'Fix',
};

/**
 * De gezondheidscontrole van een repository (de Windows-dokter): per controle een uitkomst met
 * uitleg in gewone taal, de paden waar het om gaat, en waar de app het kan oplossen een knop.
 * core.longpaths gaat in één klik aan (in de config van de repository); een .gitattributes voor de
 * regeleinden ziet de gebruiker eerst, en de app schrijft hem zonder te committen.
 */
@Component({
  selector: 'app-health-dialog',
  imports: [Icon, MaintenancePanel],
  template: `
    <div class="dialog dialog--wide health">
      <h2 id="health-title" class="dialog__title">Repository health</h2>
      <p class="dialog__hint">Whether {{ context.name }} checks out well on every computer, including Windows and macOS.</p>

      @if (report(); as report) {
        @if (healthy()) {
          <p class="health__fine" role="status">
            <app-icon name="check" [size]="16" />
            <span>Everything looks fine. Checked {{ report.files }} {{ report.files === 1 ? 'file' : 'files' }}.</span>
          </p>
        } @else {
          <p class="dialog__hint">Checked {{ report.files }} {{ report.files === 1 ? 'file' : 'files' }}.</p>
        }

        <ul class="health__checks">
          @for (section of sections(); track section.id) {
            <li class="check" [attr.data-check]="section.id">
              <div class="check__head">
                <span [class]="'check__badge check__badge--' + section.tone">{{ badge(section) }}</span>
                <h3 class="check__title">{{ section.title }}</h3>
              </div>
              <p class="check__summary">{{ section.summary }}</p>
              @if (section.explanation) {
                <p class="check__explanation">{{ section.explanation }}</p>
              }
              @if (section.id === 'lineEndings') {
                <p class="dialog__hint">{{ autoCrlf() }}</p>
              }

              @if (section.tone !== 'ok' && section.items.length > 0) {
                <ul class="check__items">
                  @for (item of section.items; track $index) {
                    <li class="check__item">
                      <span class="check__paths">
                        @for (path of item.paths; track path) {
                          <span class="mono selectable">{{ path }}</span>
                        }
                      </span>
                      @if (item.detail) {
                        <span class="check__detail">{{ item.detail }}</span>
                      }
                    </li>
                  }
                </ul>
                @if (section.more > 0) {
                  <p class="dialog__hint">And {{ section.more }} more.</p>
                }
              }

              @if (section.id === 'longPaths' && canEnableLongPaths()) {
                <div class="button-row">
                  <button
                    type="button"
                    class="button button--small"
                    title="Sets core.longpaths=true in the config of this repository only"
                    [disabled]="busy()"
                    (click)="enableLongPaths()"
                  >
                    Turn on long paths
                  </button>
                </div>
              }

              @if (section.id === 'lineEndings' && canRenormalize()) {
                <div class="button-row">
                  <button
                    type="button"
                    class="button button--small"
                    title="Runs git add --renormalize . : stages the line endings the rules in .gitattributes ask for; nothing is committed"
                    [disabled]="busy()"
                    (click)="renormalize()"
                  >
                    Renormalize files…
                  </button>
                </div>
              }

              @if (section.id === 'lineEndings' && report.lineEndings.proposal !== '') {
                @if (reviewing()) {
                  <p class="dialog__hint">
                    @if (report.lineEndings.gitattributes === '') {
                      A new .gitattributes in the root of the repository:
                    } @else {
                      The .gitattributes in the root of the repository, with the new rules first. Your existing rules stay at the end, where they win:
                    }
                  </p>
                  <pre class="check__proposal mono selectable" aria-label="Proposed .gitattributes">{{ report.lineEndings.proposal }}</pre>
                  <p class="dialog__hint">
                    The app writes the file but does not commit it: commit it in Changes. Files already committed with CRLF stay that way until you run
                    "Renormalize files" (after you wrote .gitattributes) and commit.
                  </p>
                  <div class="button-row">
                    <button type="button" class="button button--small button--primary" [disabled]="busy()" (click)="writeGitattributes()">Write .gitattributes</button>
                    <button type="button" class="button button--small" [disabled]="busy()" (click)="reviewing.set(false)">Cancel</button>
                  </div>
                } @else {
                  <div class="button-row">
                    <button type="button" class="button button--small" [disabled]="busy()" (click)="reviewing.set(true)">Review .gitattributes…</button>
                  </div>
                }
              }
            </li>
          }
        </ul>
      } @else if (busy()) {
        <p class="dialog__message" role="status">Checking the repository…</p>
      }

      <app-maintenance-panel [root]="context.root" [name]="context.name" />

      @if (notice(); as text) {
        <p class="health__notice" role="status">{{ text }}</p>
      }
      @if (problem(); as text) {
        <div class="health__problem" role="alert">
          <p class="dialog__error">{{ text }}</p>
          @if (error()?.detail; as detail) {
            <p class="health__detail mono selectable">{{ detail }}</p>
          }
        </div>
      }

      <div class="dialog__actions">
        <button type="button" class="button" [disabled]="busy()" (click)="check()">{{ busy() && report() !== null ? 'Checking…' : 'Check again' }}</button>
        <button type="button" class="button button--primary" cdkFocusInitial (click)="ref.close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .health {
      &__fine {
        display: flex;
        align-items: center;
        gap: var(--space-2);
        color: var(--color-success);
        font-weight: 600;
      }

      &__checks {
        display: flex;
        flex-direction: column;
        gap: var(--space-3);
        margin: 0;
        padding: 0;
        list-style: none;
      }

      &__notice {
        color: var(--color-success);
      }

      &__problem {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
      }

      &__detail {
        max-height: 120px;
        overflow: auto;
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        white-space: pre-wrap;
      }
    }

    .check {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding-bottom: var(--space-3);
      border-bottom: 1px solid var(--color-border);

      &__head {
        display: flex;
        align-items: center;
        gap: var(--space-2);
      }

      &__badge {
        flex: none;
        min-width: 40px;
        padding: 0 var(--space-1);
        border-radius: var(--radius-sm);
        background: var(--color-bg-sunken);
        font-size: var(--font-size-sm);
        font-weight: 600;
        text-align: center;

        &--ok {
          color: var(--color-success);
        }

        &--info {
          color: var(--color-accent);
        }

        &--warning {
          color: var(--color-warning);
        }
      }

      &__title {
        font-size: var(--font-size-md);
        font-weight: 600;
      }

      &__explanation {
        color: var(--color-text-muted);
      }

      &__items {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        max-height: 160px;
        margin: 0;
        padding: var(--space-1) var(--space-2);
        overflow: auto;
        border-radius: var(--radius-sm);
        background: var(--color-bg-subtle);
        list-style: none;
      }

      &__item {
        display: flex;
        justify-content: space-between;
        gap: var(--space-2);
        font-size: var(--font-size-sm);
      }

      &__paths {
        display: flex;
        flex-direction: column;
        min-width: 0;
        overflow-wrap: anywhere;
      }

      &__detail {
        flex: none;
        color: var(--color-text-muted);
      }

      &__proposal {
        max-height: 200px;
        margin: 0;
        padding: var(--space-2);
        overflow: auto;
        border: 1px solid var(--color-border);
        border-radius: var(--radius-sm);
        background: var(--color-bg-subtle);
        font-size: var(--font-size-sm);
        white-space: pre-wrap;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HealthDialog {

  private readonly backend = inject(Backend);
  private readonly changes = inject(ChangesStore);
  private readonly undo = inject(UndoStore);
  private readonly dialog = inject(Dialog);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);
  protected readonly context = inject<HealthContext>(DIALOG_DATA);

  protected readonly report = signal<HealthReport | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);
  /** Wat de laatste oplossing deed, zoals "Wrote .gitattributes". */
  protected readonly notice = signal<string | null>(null);
  /** Of de gebruiker het voorstel voor .gitattributes bekijkt. */
  protected readonly reviewing = signal(false);

  protected readonly sections = computed(() => {
    const report = this.report();

    return report === null ? [] : healthSections(report);
  });
  protected readonly healthy = computed(() => isHealthy(this.sections()));
  protected readonly autoCrlf = computed(() => {
    const report = this.report();

    return report === null ? '' : autoCrlfText(report);
  });
  /** core.longpaths aanzetten helpt alleen op Windows, en alleen als er te lange paden zijn. */
  protected readonly canEnableLongPaths = computed(() => {
    const report = this.report();

    return report !== null && report.windows && !report.longPaths.enabled && report.longPaths.count > 0;
  });
  /** Opnieuw normaliseren kan als elk tekstbestand een regel heeft en er bestanden met CRLF in de index staan. */
  protected readonly canRenormalize = computed(() => {
    const report = this.report();

    return report !== null && report.lineEndings.unruled === 0 && report.lineEndings.crlfCount > 0;
  });
  protected readonly problem = computed(() => {
    const error = this.error();

    return error === null ? null : describeError(error);
  });

  constructor() {

    void this.check();
  }

  protected badge(section: HealthSection): string {

    return BADGES[section.tone];
  }

  /** Controleert de repository (opnieuw). */
  protected async check(): Promise<void> {

    this.notice.set(null);
    this.error.set(null);
    await this.refresh();
  }

  protected async enableLongPaths(): Promise<void> {

    await this.fix(() => this.backend.enableLongPaths(this.context.root), 'Turned on core.longpaths for this repository.');
  }

  protected async writeGitattributes(): Promise<void> {

    const lines = this.report()?.lineEndings;

    if (lines === undefined || lines.proposal === '') {
      return;
    }

    await this.fix(async () => {
      await this.backend.writeGitattributes(this.context.root, lines.proposal, lines.gitattributes);
      // De backend volgt alleen de .git-map: een nieuw bestand in de werkmap ziet Changes pas bij
      // de volgende verversing.
      void this.changes.refresh();
    }, 'Wrote .gitattributes. Commit it in Changes.');
  }

  /** Vraagt eerst om bevestiging: het kan de regeleinden van veel gevolgde bestanden in de index herschrijven. */
  protected async renormalize(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Renormalize files',
      message:
        'This runs "git add --renormalize ." and can rewrite the line endings of tracked files in the index, ' +
        'following the rules in .gitattributes.\n\n' +
        'Nothing is committed: you review the result in Changes. Changes you made to tracked files in your working folder are staged too. ' +
        'Untracked files are left alone.',
      confirm: 'Renormalize',
    });

    if (!ok) {
      return;
    }

    const root = this.context.root;
    let changed = 0;

    await this.fix(async () => {
      changed = await this.backend.renormalize(root);
      void this.changes.refresh();
    }, () => (changed === 0 ? 'Nothing needed renormalizing.' : `Renormalized ${plural(changed, 'file')} in the index. Review and commit them in Changes.`));
  }

  /** Voert een oplossing uit en controleert daarna opnieuw, ook als hij mislukte. */
  private async fix(action: () => Promise<void>, done: string | (() => string)): Promise<void> {

    this.busy.set(true);
    this.notice.set(null);
    this.error.set(null);

    try {
      await action();
      this.notice.set(typeof done === 'string' ? done : done());
      // Een instelling in .git/config geeft niet altijd een melding van de watcher; de lijst van Ongedaan maken moet de nieuwe actie wel tonen.
      void this.undo.load();
    } catch (error) {
      // Bij health_stale veranderde .gitattributes intussen: de controle hieronder maakt een nieuw
      // voorstel, dat de gebruiker opnieuw bekijkt.
      this.error.set(toAppError(error));
    }

    this.reviewing.set(false);
    await this.refresh();
  }

  private async refresh(): Promise<void> {

    this.busy.set(true);

    try {
      this.report.set(await this.backend.checkHealth(this.context.root));
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }
  }
}
