import { TreeNode, baseName, buildTree, folderName, shortNames, splitPath } from './paths';

describe('namen van paden', () => {
  it('geeft de bestandsnaam van een git-pad en de mapnaam van een systeempad', () => {
    expect(baseName('src/app/main.go')).toBe('main.go');
    expect(baseName('main.go')).toBe('main.go');
    expect(folderName('C:\\projects\\demo\\')).toBe('demo');
  });

  it('noemt hoogstens drie namen, en telt ook wat niet in de lijst staat', () => {
    expect(shortNames(['a/x', 'y', 'z'])).toEqual(['x', 'y', 'z']);
    expect(shortNames(['w', 'x', 'y', 'z'])).toEqual(['w', 'x', '2 more']);
    expect(shortNames(['w', 'x'], 9)).toEqual(['w', 'x', '7 more']);
  });
});

describe('splitPath', () => {
  it('splitst naam en map', () => {
    expect(splitPath('src/app/app.ts')).toEqual({ name: 'app.ts', dir: 'src/app' });
  });

  it('geeft een lege map voor een bestand in de root', () => {
    expect(splitPath('README.md')).toEqual({ name: 'README.md', dir: '' });
  });
});

describe('buildTree', () => {
  function shape(nodes: TreeNode<string>[]): unknown[] {

    return nodes.map((node) => (node.item === null ? { [node.label]: shape(node.children) } : node.label));
  }

  it('zet mappen voor bestanden, beide alfabetisch', () => {
    const tree = buildTree(['b.txt', 'a/z.txt', 'A.txt', 'c/x.txt'], (path) => path);

    expect(shape(tree)).toEqual([{ a: ['z.txt'] }, { c: ['x.txt'] }, 'A.txt', 'b.txt']);
  });

  it('voegt mappen met maar één submap samen', () => {
    const tree = buildTree(['src/app/core/a.ts', 'src/app/core/b.ts', 'src/app/x.ts'], (path) => path);

    expect(shape(tree)).toEqual([{ 'src/app': [{ core: ['a.ts', 'b.ts'] }, 'x.ts'] }]);
  });

  it('geeft mappen hun volledige pad als sleutel', () => {
    const tree = buildTree(['src/app/core/a.ts'], (path) => path);

    expect(tree[0].key).toBe('src/app/core');
    expect(tree[0].children[0].key).toBe('src/app/core/a.ts');
    expect(tree[0].children[0].item).toBe('src/app/core/a.ts');
  });
});
