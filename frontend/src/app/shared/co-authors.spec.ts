import { formatCoAuthor, mergeCoAuthors, parseCoAuthor } from './co-authors';

const KNOWN = [{ name: 'Grace Hopper', email: 'Grace@Example.org', commits: 4 }];

describe('parseCoAuthor', () => {
  it('leest Naam <e-mail>', () => {
    expect(parseCoAuthor('  Ada Lovelace <ada@example.org> ', [])).toEqual({ name: 'Ada Lovelace', email: 'ada@example.org', commits: 0 });
  });

  it('vindt een suggestie op e-mail of naam, zonder hoofdletters', () => {
    expect(parseCoAuthor('grace@example.org', KNOWN)?.name).toBe('Grace Hopper');
    expect(parseCoAuthor('grace hopper', KNOWN)?.email).toBe('Grace@Example.org');
  });

  it('weigert tekst zonder geldig adres', () => {
    expect(parseCoAuthor('Ada', KNOWN)).toBeNull();
    expect(parseCoAuthor('<ada@example.org>', [])).toBeNull();
    expect(parseCoAuthor('Ada <geen adres>', [])).toBeNull();
  });
});

describe('mergeCoAuthors', () => {
  it('houdt de eerste per e-mailadres', () => {
    const merged = mergeCoAuthors(
      [{ name: 'A', email: 'a@x.org', commits: 0 }],
      [{ name: 'A2', email: 'A@X.org', commits: 9 }, { name: 'B', email: 'b@x.org', commits: 1 }],
    );

    expect(merged.map((author) => author.name)).toEqual(['A', 'B']);
  });

  it('schrijft Naam <e-mail>', () => {
    expect(formatCoAuthor({ name: 'A', email: 'a@x.org' })).toBe('A <a@x.org>');
  });
});
