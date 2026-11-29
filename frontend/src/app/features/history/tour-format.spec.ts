import { tour, tourDir, tourMapStatus } from '../../testing/fake-tour';
import { dirLabel, madeText, mapLine, recency, share, tourSentence, windowLabel } from './tour-format';

describe('tour-format', () => {
  const now = new Date('2026-11-22T12:00:00Z');

  it('zegt grof hoe lang geleden iets was', () => {
    expect(recency(new Date('2026-11-22T06:00:00Z'), now)).toBe('today');
    expect(recency(new Date('2026-11-21T06:00:00Z'), now)).toBe('1 day ago');
    expect(recency(new Date('2026-11-12T12:00:00Z'), now)).toBe('10 days ago');
    expect(recency(new Date('2026-08-22T12:00:00Z'), now)).toBe('3 months ago');
    expect(recency(new Date('2024-11-22T12:00:00Z'), now)).toBe('2 years ago');
  });

  it('noemt de root bij zijn naam en geeft mappen een slash', () => {
    expect(dirLabel('.')).toBe('(root files)');
    expect(dirLabel('src/app')).toBe('src/app/');
  });

  it('schrijft het venster kort', () => {
    expect([3, 6, 12, 24, 60].map(windowLabel)).toEqual(['3 m', '6 m', '12 m', '2 y', '5 y']);
    expect(windowLabel(18)).toBe('18 m');
  });

  it('maakt balken naar de grootste, en een kleine nog zichtbaar', () => {
    expect(share(50, 100)).toBe(50);
    expect(share(1, 1000)).toBe(2);
    expect(share(0, 10)).toBe(0);
    expect(share(3, 0)).toBe(0);
  });

  it('zegt in één zin waar het werk zat en of het samen verandert', () => {
    expect(tourSentence(tour())).toBe('25 commits in 12 months. Most of it in src/ and docs/, and they usually change together.');
    expect(tourSentence(tour({ pairs: [] }))).toBe('25 commits in 12 months. Most of it in src/ and docs/.');
    expect(tourSentence(tour({ dirs: [tourDir({ commits: 40 }), tourDir({ path: 'docs', commits: 3 })] }))).toBe('25 commits in 12 months. Most of it in src/.');
    expect(tourSentence(tour({ commits: 0, months: 3 }))).toBe('No commits in the last 3 months.');
  });

  it('noemt de auteur alleen als er één was', () => {
    const one = { authors: 1, top: { name: 'Ann', commits: 4 } };

    expect(tourSentence(tour({ dirs: [tourDir({ ...one, path: '.', commits: 9 })], pairs: [] }))).toBe('25 commits in 12 months, all by Ann. Most of it in the root files.');
  });

  it('zegt hoe de kaart in ARCHITECTURE.md ervoor staat', () => {
    expect(mapLine(tourMapStatus())).toEqual({ tone: 'none', text: 'There is no ARCHITECTURE.md yet.' });
    expect(mapLine(tourMapStatus({ exists: true })).text).toBe('ARCHITECTURE.md has no map from history yet.');
    expect(mapLine(tourMapStatus({ exists: true, hasMap: true, date: '2026-11-20' }))).toEqual({ tone: 'ok', text: 'Its map from 2026-11-20 is up to date.' });
    expect(mapLine(tourMapStatus({ exists: true, hasMap: true, stale: true, date: '2026-09-01', behind: 38, days: 12 })).text).toBe(
      'Its map from 2026-09-01 is 38 commits behind (12 days).',
    );
    expect(mapLine(tourMapStatus({ exists: true, hasMap: true, stale: true, date: '2026-09-01', commit: 'abcdef0123', behind: -1 })).text).toContain(
      'abcdef0, a commit that is no longer in the history',
    );
  });

  it('zegt vandaag of de datum', () => {
    const made = new Date(2026, 10, 22, 9, 5);

    expect(madeText(made, new Date(2026, 10, 22, 18, 0))).toBe('today 09:05');
    expect(madeText(made, new Date(2026, 10, 24, 18, 0))).toBe('2026-11-22 09:05');
  });
});
