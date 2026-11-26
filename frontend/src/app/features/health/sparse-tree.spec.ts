import { describe, expect, it } from 'vitest';

import { buildSparseTree, filterSparseDirs, sameSelection, sparseSelection, sparseState, toggleSparse, visibleSparseNodes } from './sparse-tree';

const DIRS = ['docs', 'docs/guide', 'src', 'src/app', 'src/app/core', 'src/lib'];

describe('sparse-tree', () => {

  it('builds a tree with depth and names', () => {

    const tree = buildSparseTree(DIRS);

    expect(tree.map((node) => node.path)).toEqual(['docs', 'src']);
    expect(tree[1].children.map((node) => node.path)).toEqual(['src/app', 'src/lib']);
    expect(tree[1].children[0].children[0]).toMatchObject({ path: 'src/app/core', name: 'core', depth: 2 });
  });

  it('shows only the children of open folders', () => {

    const tree = buildSparseTree(DIRS);

    expect(visibleSparseNodes(tree, new Set()).map((node) => node.path)).toEqual(['docs', 'src']);
    expect(visibleSparseNodes(tree, new Set(['src'])).map((node) => node.path)).toEqual(['docs', 'src', 'src/app', 'src/lib']);
  });

  it('knows on, inherited, partial and off', () => {

    const selected = new Set(['src/app']);

    expect(sparseState('src/app', selected)).toBe('on');
    expect(sparseState('src/app/core', selected)).toBe('inherited');
    expect(sparseState('src', selected)).toBe('partial');
    expect(sparseState('docs', selected)).toBe('off');
    // "src/app2" is geen map in "src/app".
    expect(sparseState('src/app2', selected)).toBe('off');
  });

  it('drops the choices below a folder you check', () => {

    expect(toggleSparse('src', new Set(['src/app', 'docs']))).toEqual(new Set(['src', 'docs']));
  });

  it('unchecks a folder you chose, and leaves an inherited one alone', () => {

    expect(toggleSparse('src', new Set(['src']))).toEqual(new Set());
    expect(toggleSparse('src/app', new Set(['src']))).toEqual(new Set(['src']));
  });

  it('sends git the folders without what a parent already has', () => {

    expect(sparseSelection(new Set(['src/app', 'docs', 'src']))).toEqual(['docs', 'src']);
  });

  it('compares two choices', () => {

    expect(sameSelection(new Set(['a', 'b']), new Set(['b', 'a']))).toBe(true);
    expect(sameSelection(new Set(['a']), new Set(['a', 'b']))).toBe(false);
  });

  it('filters by name and keeps the folders above a match', () => {

    expect(filterSparseDirs(DIRS, 'CORE')).toEqual(['src', 'src/app', 'src/app/core']);
    expect(filterSparseDirs(DIRS, '  ')).toEqual(DIRS);
    expect(filterSparseDirs(DIRS, 'nothing')).toEqual([]);
  });
});
