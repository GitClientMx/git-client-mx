import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';

import { FileDiff, LFSObject } from '../../core/wails/backend';
import { formatSize } from '../format';

/** Hoeveel tekens van een hash of oid de weergave toont. */
const SHORT = 7;

/** Eén kant van een LFS-object zoals de weergave hem toont. */
interface LfsSide {
  label: string;
  size: string;
  oid: string;
}

/**
 * Een diff die geen tekst is om te lezen: een submodule (de vastgelegde commit ervoor en erna) of
 * een bestand in Git LFS (de grootte en het object ervoor en erna, in plaats van de tekst van de
 * pointer). Het diff-paneel laadt dit pas als zo'n diff er is.
 */
@Component({
  selector: 'app-diff-summary',
  template: `
    @if (diff().submodule; as change) {
      <div class="summary" role="group" aria-label="Submodule">
        <p class="summary__title">Submodule</p>
        <p>{{ submoduleText() }}</p>
        @if (change.old !== '' && change.new !== '' && change.old !== change.new) {
          <p class="summary__commits mono selectable">
            <span class="summary__old" [title]="change.old">{{ change.old.slice(0, short) }}</span>
            →
            <span class="summary__new" [title]="change.new">{{ change.new.slice(0, short) }}</span>
          </p>
        }
        @if (change.dirty) {
          <p class="summary__hint">The submodule also has changes of its own. Open it as a tab to see and commit them.</p>
        }
      </div>
    } @else if (diff().lfs !== null) {
      <div class="summary" role="group" aria-label="LFS object">
        <p class="summary__title">LFS object</p>
        <p>{{ lfsText() }}</p>
        <dl class="summary__sides">
          @for (side of lfsSides(); track side.label) {
            <dt>{{ side.label }}</dt>
            <dd>
              {{ side.size }} <span class="summary__oid mono selectable" [title]="'sha256:' + side.oid">{{ side.oid.slice(0, short) }}</span>
            </dd>
          }
        </dl>
        <div class="button-row">
          <button type="button" class="button button--small" (click)="showPointer.emit()">Show pointer text</button>
        </div>
      </div>
    }
  `,
  styles: `
    .summary {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      max-width: 560px;
      padding: var(--space-4);

      &__title {
        color: var(--color-text-muted);
        font-size: var(--font-size-sm);
        font-weight: 600;
        text-transform: uppercase;
      }

      &__old {
        color: var(--color-danger);
      }

      &__new {
        color: var(--color-success);
      }

      &__hint {
        color: var(--color-text-muted);
      }

      &__sides {
        display: grid;
        grid-template-columns: max-content 1fr;
        gap: var(--space-1) var(--space-3);
      }

      &__oid {
        color: var(--color-text-muted);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class DiffSummary {

  readonly diff = input.required<FileDiff>();
  /** De gebruiker wil de tekst van de pointer zien, als gewone diff. */
  readonly showPointer = output();

  protected readonly short = SHORT;

  protected readonly submoduleText = computed(() => {
    const change = this.diff().submodule;

    if (change === null) {
      return '';
    }

    if (change.old === '') {
      return `Added, at commit ${change.new.slice(0, SHORT)}.`;
    }

    if (change.new === '') {
      return `Removed; it was at commit ${change.old.slice(0, SHORT)}.`;
    }

    if (change.old === change.new) {
      return `Still at the recorded commit ${change.old.slice(0, SHORT)}.`;
    }

    return 'Now at a different commit.';
  });

  protected readonly lfsText = computed(() => {
    const lfs = this.diff().lfs;

    if (lfs?.old == null) {
      return 'A new file stored in Git LFS. The repository holds only a small pointer to it.';
    }

    if (lfs.new === null) {
      return 'A file stored in Git LFS was removed.';
    }

    return 'A file stored in Git LFS changed. The repository holds only a small pointer to each version.';
  });

  protected readonly lfsSides = computed<LfsSide[]>(() => {
    const lfs = this.diff().lfs;

    if (lfs === null) {
      return [];
    }

    return [side('Before', lfs.old), side('After', lfs.new)].filter((s): s is LfsSide => s !== null);
  });
}

function side(label: string, object: LFSObject | null): LfsSide | null {

  return object === null ? null : { label, size: formatSize(object.size), oid: object.oid };
}
