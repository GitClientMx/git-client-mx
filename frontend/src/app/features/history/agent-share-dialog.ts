import { Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { AgentShare, Backend, ShareRow } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked } from '../../shared/ui/field-events';

/** Het aandeel van `part` in `whole` als geheel getal in procenten; 0 bij een leeg geheel. */
export function sharePercent(part: number, whole: number): number {

  return whole === 0 ? 0 : Math.round((part / whole) * 100);
}

/**
 * Het aandeel van agents per map (ROADMAP 71): hoeveel regels er nu staan die een agent schreef, en hoeveel van wat
 * agents ooit schreven er nog zo staat. De rest is herschreven door een mens of een latere commit. Een klik op een map
 * gaat een niveau dieper. Hier staat ook de keuze om de opdracht aan de agent in de herkomst te bewaren.
 */
@Component({
  selector: 'app-agent-share-dialog',
  imports: [ChangedChecked],
  template: `
    <div class="dialog dialog--wide share">
      <h2 id="share-title" class="dialog__title">Agent share</h2>
      <p id="share-message" class="dialog__message">
        How much of each folder an agent wrote, from the origin that is kept as a git note on commits made in agent worktrees. Lines "still
        standing" are those that blame still attributes to an agent.
      </p>
      <nav class="share__path" aria-label="Folder">
        <button type="button" class="button button--small" [disabled]="dir() === '' || loading()" (click)="up()">Up</button>
        <span class="mono">/{{ dir() }}</span>
      </nav>
      @if (error(); as failure) {
        <p class="dialog__error" role="alert">{{ describe(failure) }}</p>
      }
      @if (loading()) {
        <p role="status">Counting lines…</p>
      } @else if (share(); as shown) {
        @if (shown.commits === 0) {
          <p class="share__empty">
            No commits with an agent origin yet. The origin is added to commits made in an agent worktree, when the worktrees are listed.
          </p>
        } @else {
          <p class="share__total" role="status">
            {{ shown.agentLines }} of {{ plural(shown.lines, 'line') }} ({{ percent(shown.agentLines, shown.lines) }}%) written by
            agents; of the {{ shown.written }} they added, {{ shown.agentLines }} still stand
            ({{ percent(shown.agentLines, shown.written) }}%).
            @if (shown.truncated) {
              Only part of the repository was counted.
            }
          </p>
          <table class="share__table">
            <thead>
              <tr>
                <th scope="col">Name</th>
                <th scope="col" class="share__number">Agent share</th>
                <th scope="col" class="share__number">Written by agents</th>
                <th scope="col" class="share__number">Still standing</th>
              </tr>
            </thead>
            <tbody>
              @for (row of shown.rows; track row.path) {
                <tr>
                  <td class="mono">
                    @if (row.folder) {
                      <button type="button" class="share__folder" (click)="open(row)">{{ name(row) }}/</button>
                    } @else {
                      {{ name(row) }}
                    }
                  </td>
                  <td class="share__number">{{ percent(row.agentLines, row.lines) }}%</td>
                  <td class="share__number">{{ row.written }}</td>
                  <td class="share__number">{{ row.agentLines }} ({{ percent(row.agentLines, row.written) }}%)</td>
                </tr>
              }
            </tbody>
          </table>
        }
      }
      <label class="dialog__option">
        <input type="checkbox" [checked]="includeRequest()" (appChecked)="setIncludeRequest($event)" />
        Also keep the request to the agent in the origin of new commits
      </label>
      <p class="dialog__hint">Off by default: a request can be sensitive. When on, it goes through the secret filter first. Nothing here is ever pushed.</p>
      <div class="dialog__actions">
        <button type="button" class="button" (click)="close()">Close</button>
      </div>
    </div>
  `,
  styles: `
    .share__path {
      display: flex;
      gap: var(--space-2);
      align-items: center;
      margin-bottom: var(--space-2);
    }

    .share__table {
      width: 100%;
      border-collapse: collapse;

      th,
      td {
        padding: var(--space-1) var(--space-2);
        text-align: left;
      }

      th {
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        font-weight: normal;
      }
    }

    .share__number {
      text-align: right;
      white-space: nowrap;
    }

    .share__folder {
      padding: 0;
      border: 0;
      background: none;
      color: var(--color-accent);
      font: inherit;
      cursor: pointer;
    }

    .share__empty,
    .share__total {
      color: var(--color-text-muted);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class AgentShareDialog {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly ref = inject<DialogRef<void>>(DialogRef);

  protected readonly dir = signal('');
  protected readonly share = signal<AgentShare | null>(null);
  protected readonly loading = signal(false);
  protected readonly error = signal<AppError | null>(null);
  protected readonly includeRequest = signal(false);
  protected readonly percent = sharePercent;
  protected readonly plural = plural;
  protected readonly describe = describeError;

  /** Het laatst gevraagde overzicht; een traag antwoord op een eerdere map telt niet meer. */
  private latest = 0;

  constructor() {

    void this.load();
    void this.loadChoice();
  }

  /** De naam van een rij: het pad zonder de map waarin we kijken. */
  protected name(row: ShareRow): string {

    return this.dir() === '' ? row.path : row.path.slice(this.dir().length + 1);
  }

  /** Gaat een niveau dieper. */
  protected open(row: ShareRow): void {

    this.dir.set(row.path);
    void this.load();
  }

  /** Gaat een niveau omhoog. */
  protected up(): void {

    const dir = this.dir();

    this.dir.set(dir.includes('/') ? dir.slice(0, dir.lastIndexOf('/')) : '');
    void this.load();
  }

  /** Bewaart de keuze; mislukt dat, dan springt het vinkje terug. */
  protected async setIncludeRequest(include: boolean): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    this.includeRequest.set(include);

    try {
      await this.backend.setProvenanceRequestIncluded(root, include);
    } catch (error) {
      this.includeRequest.set(!include);
      this.error.set(toAppError(error));
    }
  }

  protected close(): void {

    this.ref.close();
  }

  private async load(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    const ticket = ++this.latest;

    this.loading.set(true);
    this.error.set(null);

    try {
      const share = await this.backend.agentShare(root, this.dir());

      if (ticket === this.latest) {
        this.share.set(share);
      }
    } catch (error) {
      if (ticket === this.latest) {
        this.error.set(toAppError(error));
      }
    } finally {
      if (ticket === this.latest) {
        this.loading.set(false);
      }
    }
  }

  private async loadChoice(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    try {
      this.includeRequest.set(await this.backend.provenanceRequestIncluded(root));
    } catch (error) {
      this.error.set(toAppError(error));
    }
  }
}

/** Opent het overzicht van het aandeel van agents in de repository in de tab. */
export async function openAgentShare(dialog: Dialog): Promise<void> {

  await openDialog<void>(dialog, AgentShareDialog, { ariaLabelledBy: 'share-title', ariaDescribedBy: 'share-message' });
}
