import { ChangeDetectionStrategy, Component, inject, input } from '@angular/core';

import { Ref, RefKind } from '../../core/wails/backend';
import { GraphViewStore, branchRef } from './graph-view-store';

const TITLES: Record<RefKind, string> = {
  [RefKind.$zero]: '',
  [RefKind.RefHead]: 'Detached HEAD',
  [RefKind.RefBranch]: 'Local branch',
  [RefKind.RefRemote]: 'Remote branch',
  [RefKind.RefTag]: 'Tag',
};

/**
 * De branches, tags en HEAD die naar een commit wijzen, als labels. De branch waar HEAD op staat,
 * valt op.
 */
@Component({
  selector: 'app-ref-chips',
  template: `
    @for (ref of refs(); track ref.kind + ref.name) {
      <span
        class="ref"
        [class]="'ref--' + ref.kind"
        [class.ref--current]="ref.current"
        [class.ref--target]="ref.kind === kinds.RefBranch && ref.name === dropTarget()"
        [title]="title(ref)"
        [attr.data-ref]="ref.kind === kinds.RefBranch || ref.kind === kinds.RefRemote ? ref.name : null"
        [attr.data-ref-kind]="ref.kind"
      >
        @if (ref.kind === kinds.RefTag) {
          <span aria-hidden="true">◆ </span>
        }
        @if (pinned(ref)) {
          <span class="ref__pin" aria-label="Pinned to the left" role="img">⇤ </span>
        }
        {{ ref.name }}
      </span>
    }
  `,
  styles: `
    :host {
      display: contents;
    }

    .ref {
      flex: none;
      max-width: 220px;
      overflow: hidden;
      padding: 0 var(--space-1);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-sm);
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      line-height: 16px;
      text-overflow: ellipsis;
    }

    .ref--branch,
    .ref--head {
      border-color: var(--color-accent);
      color: var(--color-accent);
    }

    .ref--current {
      background: var(--color-accent);
      color: var(--color-accent-text);
      font-weight: 600;
    }

    // Een branch waarop je nu zou loslaten, tijdens het slepen.
    .ref--target {
      outline: 2px solid var(--color-focus);
      outline-offset: 1px;
    }

    .ref--tag {
      border-color: var(--color-warning);
      color: var(--color-warning);
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RefChips {

  readonly refs = input.required<Ref[]>();
  /** De lokale branch waarboven een sleep nu hangt: die valt op. */
  readonly dropTarget = input<string | null>(null);

  protected readonly kinds = RefKind;

  private readonly graphView = inject(GraphViewStore);

  protected title(ref: Ref): string {

    const title = ref.current ? `${TITLES[ref.kind]} (HEAD)` : TITLES[ref.kind];

    return this.pinned(ref) ? `${title}, pinned to the left` : title;
  }

  /** Of dit label een vastgepinde branch is. */
  protected pinned(ref: Ref): boolean {

    const full = branchRef(ref.name, ref.kind);

    return full !== null && this.graphView.isPinned(full);
  }
}
