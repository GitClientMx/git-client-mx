import { fileBadge, highlightParts, initials, splitFile } from './search-text';

describe('search-text', () => {
  it('knipt een regel rond wat de zoekopdracht raakte', () => {
    expect(highlightParts('een Naald en een naald', /naald/gi)).toEqual([
      { text: 'een ', hit: false },
      { text: 'Naald', hit: true },
      { text: ' en een ', hit: false },
      { text: 'naald', hit: true },
    ]);
    expect(highlightParts('niets', null)).toEqual([{ text: 'niets', hit: false }]);
    expect(highlightParts('', /x/g)).toEqual([{ text: '', hit: false }]);
  });

  it('splitst een pad, en maakt een tegeltje en beginletters', () => {
    expect(splitFile('docs/a/b.md')).toEqual({ directory: 'docs/a/', file: 'b.md' });
    expect([fileBadge('a.ts'), fileBadge('x.html'), fileBadge('Makefile')]).toEqual(['TS', 'HTM', 'TXT']);
    expect([initials('Martijn Schimmel'), initials('Cher'), initials(' ')]).toEqual(['MS', 'C', '?']);
  });
});
