import { TreeItem } from '../../core/wails/backend';
import { entryType, parentDir, sortEntries } from './entry-list';

function item(name: string, kind: string, size = 0): TreeItem {

  return { name, path: name, kind, size };
}

const ITEMS = [item('b.txt', 'file', 30), item('Zeta', 'directory'), item('a.go', 'file', 5), item('alpha', 'directory'), item('c10.md', 'file', 5), item('c2.md', 'file', 9)];

const names = (items: TreeItem[]): string[] => items.map((entry) => entry.name);

describe('entryType', () => {

  it('names the kind like Explorer does', () => {
    expect(entryType(item('src', 'directory'))).toBe('File folder');
    expect(entryType(item('lib', 'submodule'))).toBe('Submodule');
    expect(entryType(item('link', 'symlink'))).toBe('Symbolic link');
    expect(entryType(item('main.go', 'file'))).toBe('GO file');
    expect(entryType(item('archive.tar.gz', 'file'))).toBe('GZ file');
    expect(entryType(item('.gitignore', 'file'))).toBe('GITIGNORE file');
    expect(entryType(item('Makefile', 'file'))).toBe('File');
    expect(entryType(item('trailing.', 'file'))).toBe('File');
  });
});

describe('sortEntries', () => {

  it('puts folders first, then sorts by name with numbers in order and case ignored', () => {
    expect(names(sortEntries(ITEMS, { key: 'name', descending: false }))).toEqual(['alpha', 'Zeta', 'a.go', 'b.txt', 'c2.md', 'c10.md']);
  });

  it('keeps folders first when the order is reversed', () => {
    expect(names(sortEntries(ITEMS, { key: 'name', descending: true }))).toEqual(['Zeta', 'alpha', 'c10.md', 'c2.md', 'b.txt', 'a.go']);
  });

  it('sorts by size, and equal sizes by name', () => {
    expect(names(sortEntries(ITEMS, { key: 'size', descending: false })).slice(2)).toEqual(['a.go', 'c10.md', 'c2.md', 'b.txt']);
    expect(names(sortEntries(ITEMS, { key: 'size', descending: true })).slice(2)).toEqual(['b.txt', 'c2.md', 'a.go', 'c10.md']);
  });

  it('sorts by type, and leaves the input alone', () => {
    const copy = [...ITEMS];

    expect(names(sortEntries(ITEMS, { key: 'type', descending: false })).slice(2)).toEqual(['a.go', 'c2.md', 'c10.md', 'b.txt']);
    expect(ITEMS).toEqual(copy);
  });
});

describe('parentDir', () => {

  it('gives the folder above a path, and the root for a top-level one', () => {
    expect(parentDir('src/app/main.ts')).toBe('src/app');
    expect(parentDir('src')).toBe('');
    expect(parentDir('')).toBe('');
  });
});
