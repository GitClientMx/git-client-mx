import { ChangeDetectionStrategy, Component, computed, inject, input, output, resource } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, FileDiff, LFSObject, LogEntry, SubmoduleRange } from '../../core/wails/backend';
import { formatSize, plural } from '../format';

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
        @if (range.value(); as commits) {
          @if (commits.missing) {
            <p class="summary__hint">The commits in between are not available here: the submodule is not checked out, or has not fetched them yet.</p>
          } @else {
            @for (section of sections(); track section.title) {
              <p class="summary__subtitle">{{ section.title }}</p>
              <ul class="summary__list">
                @for (entry of section.entries; track entry.hash) {
                  <li>
                    <span class="mono selectable" [title]="entry.hash">{{ entry.hash.slice(0, short) }}</span>
                    {{ entry.subject }}
                    <span class="summary__hint">{{ entry.authorName }}</span>
                  </li>
                }
              </ul>
            }
          }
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

      &__subtitle {
        font-weight: 600;
      }

      &__list {
        display: flex;
        flex-direction: column;
        gap: var(--space-1);
        padding-left: var(--space-4);
        list-style: none;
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

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  /**
   * De commits tussen de oude en de nieuwe commit van een gewijzigde submodule. Alleen als beide er
   * zijn en verschillen; de backend leest alleen, en geeft `missing` zonder de commits.
   */
  protected readonly range = resource<SubmoduleRange | null, { root: string; path: string; old: string; next: string } | null>({
    params: () => {
      const change = this.diff().submodule;
      const root = this.repositories.repository()?.root;
      const path = this.diff().newPath || this.diff().oldPath;

      return change && root && path && change.old !== '' && change.new !== '' && change.old !== change.new ? { root, path, old: change.old, next: change.new } : null;
    },
    loader: ({ params }) => (params === null ? Promise.resolve(null) : this.backend.submoduleRange(params.root, params.path, params.old, params.next)),
  });

  /** De lijsten van `range` met een kop, alleen de gevulde: wat erbij kwam en wat eraf ging. */
  protected readonly sections = computed(() => {
    const commits = this.range.value();

    if (commits === null || commits === undefined) {
      return [];
    }

    return [
      { title: heading('New in the submodule', commits.added, commits.addedMore), entries: commits.added },
      { title: heading('No longer included', commits.removed, commits.removedMore), entries: commits.removed },
    ].filter((section) => section.entries.length > 0);
  });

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

function heading(title: string, entries: readonly LogEntry[], more: boolean): string {

  return `${title}: ${more ? `${entries.length}+ commits` : plural(entries.length, 'commit')}`;
}

function side(label: string, object: LFSObject | null): LfsSide | null {

  return object === null ? null : { label, size: formatSize(object.size), oid: object.oid };
}
