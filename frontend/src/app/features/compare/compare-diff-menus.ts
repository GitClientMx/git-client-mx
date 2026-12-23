import { Signal, computed, inject } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { ChangeKind, CompareMode, Comparison } from '../../core/wails/backend';
import { DiffMenuAction } from '../../shared/diff/diff-panel';
import { DiffLines } from '../../shared/diff/diff-rows';
import { DiffToolActions, diffSide } from '../../shared/diff/diff-tool-actions';
import { DiffSources, lineHistoryActions } from '../../shared/diff/line-history';
import { StructureScope } from '../../shared/diff/structure';
import { shortHash } from '../../shared/format';
import { ReviewComments } from '../review/review-comments';
import { CompareStore } from './compare-store';

/** Waar de diff van Compare over gaat, zoals de pagina het weet. */
export interface CompareDiffContext {
  store: CompareStore;
  /** De vergelijking die bij de URL hoort; `null` zolang er geen is. */
  comparison: Signal<Comparison | null>;
  /** From en To zoals de teksten ze noemen. */
  names: Signal<{ a: string; b: string }>;
  /** De branch waarop commentaar voor de agent kan: To als dat een lokale branch is. */
  commentBranch: Signal<string | null>;
}

/**
 * Wat de diff van Compare krijgt: het label, de structuurweergave, het menu onder ⋯, het menu van gekozen regels en de +
 * voor commentaar. De oude kant is `from` van de vergelijking (of de ouder van de gekozen commit), de nieuwe B (of die commit).
 * Maak hem in een injectiecontext.
 */
export class CompareDiffMenus {

  private readonly navigation = inject(FileNavigation);
  private readonly diffTool = inject(DiffToolActions);
  private readonly reviews = inject(ReviewComments);

  constructor(private readonly context: CompareDiffContext) {}

  /** De structuurweergave kijkt naar dezelfde twee commits als de diff: from en B.hash van de vergelijking. */
  readonly structureScope = computed<StructureScope | null>(() => {
    const comparison = this.context.comparison();
    const commit = this.context.store.commit();

    if (commit !== null) {
      return { kind: 'commit', hash: commit.hash };
    }

    return comparison === null ? null : { kind: 'range', from: comparison.from, to: comparison.b.hash };
  });

  /** Waar de diff over gaat, zoals git hem schrijft: `A...B` sinds de merge-base, `A..B` direct; of de gekozen commit. */
  readonly label = computed(() => {
    const comparison = this.context.comparison();
    const commit = this.context.store.commit();
    const { a, b } = this.context.names();

    if (comparison === null) {
      return '';
    }

    if (commit !== null) {
      return shortHash(commit.hash);
    }

    return comparison.mode === CompareMode.CompareDirect ? `${a}..${b}` : `${a}...${b}`;
  });

  private readonly canBlameFile = computed(() => {
    const file = this.context.store.selectedFile();

    return file !== null && file.change !== ChangeKind.ChangeDeleted;
  });

  /** De nieuwe kant van de diff: de gekozen commit, of B. */
  private readonly newRev = computed(() => this.context.store.commit()?.hash ?? this.context.comparison()?.b.hash ?? '');

  /** Onder ⋯ en in het contextmenu van de diff: historie van het bestand, en blame zoals het in B (of de commit) is. */
  readonly menu = computed<DiffMenuAction[][]>(() => {
    const file = this.context.store.selectedFile();
    const comparison = this.context.comparison();
    const rev = this.newRev();
    const commit = this.context.store.commit();
    const oldRev = (commit === null ? comparison?.from : commit.parent) ?? '';

    if (file === null || comparison === null) {
      return [];
    }

    return [
      [
        { label: 'History', icon: 'history', run: () => void this.navigation.showHistory(file.path) },
        { label: 'Blame', icon: 'blame', disabled: !this.canBlameFile(), run: () => void this.navigation.showBlame(file.path, rev) },
      ],
      this.diffTool.action({ old: diffSide(oldRev, oldRev === '' ? '' : file.origPath || file.path), new: diffSide(rev, file.path) }),
    ];
  });

  /** "History of these lines": de oude kant staat in `from`, de nieuwe in B. */
  readonly lineMenu = computed(() => {
    const store = this.context.store;
    const file = store.selectedFile();
    const comparison = this.context.comparison();

    if (file === null || comparison === null) {
      return null;
    }

    const commit = store.commit();
    const oldRev = commit === null ? comparison.from : commit.parent;
    const sources: DiffSources = {
      old: file.change === ChangeKind.ChangeAdded || oldRev === null ? null : { path: file.origPath || file.path, rev: oldRev },
      new: this.canBlameFile() ? { path: file.path, rev: this.newRev() } : null,
      fn: null,
    };

    sources.fn = sources.new ?? sources.old;

    const branch = this.context.commentBranch();
    const path = file.path;

    return (lines: DiffLines): DiffMenuAction[] => [
      ...lineHistoryActions(lines, sources, this.navigation),
      ...(branch === null ? [] : this.reviews.actions(branch, path, store.diff(), lines)),
    ];
  });

  /** De + en de toets C in de diff: een commentaar in wording, in de composer onder de diff. */
  readonly comment = computed(() => {
    const branch = this.context.commentBranch();
    const path = this.context.store.selectedFile()?.path ?? null;
    const diff = this.context.store.diff();

    return branch === null || path === null ? null : (lines: DiffLines): void => this.reviews.start(branch, path, diff, lines);
  });
}
