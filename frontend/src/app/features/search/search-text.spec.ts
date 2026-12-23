import { fileBadge, initials, splitFile } from './search-text';

describe('search-text', () => {
  it('splitst een pad, en maakt een tegeltje en beginletters', () => {
    expect(splitFile('docs/a/b.md')).toEqual({ directory: 'docs/a/', file: 'b.md' });
    expect([fileBadge('a.ts'), fileBadge('x.html'), fileBadge('Makefile')]).toEqual(['TS', 'HTM', 'TXT']);
    expect([initials('Martijn Schimmel'), initials('Cher'), initials(' ')]).toEqual(['MS', 'C', '?']);
  });
});
