import { dirLabel, recency } from './tour-format';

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
});
