import { TWO_HUNKS } from '../../testing/diff-fixture';
import { reviewTarget } from './review-target';

describe('reviewTarget', () => {
  it('neemt de nieuwe kant met de tekst van de regels', () => {
    const target = reviewTarget(TWO_HUNKS, { old: { start: 2, end: 3 }, new: { start: 2, end: 3 }, functionLine: '' });

    expect(target).toEqual({ side: 'new', line: 2, endLine: 3, code: 'TWEE\ndrie' });
  });

  it('geeft bij één regel geen eindregel', () => {
    expect(reviewTarget(TWO_HUNKS, { old: null, new: { start: 21, end: 21 }, functionLine: '' })).toEqual({ side: 'new', line: 21, endLine: 0, code: 'nieuw' });
  });

  it('valt voor alleen verwijderde regels terug op de oude kant', () => {
    expect(reviewTarget(TWO_HUNKS, { old: { start: 2, end: 2 }, new: null, functionLine: '' })).toEqual({ side: 'old', line: 2, endLine: 0, code: 'twee' });
  });

  it('geeft niets zonder regels', () => {
    expect(reviewTarget(TWO_HUNKS, { old: null, new: null, functionLine: 'func Een() {' })).toBeNull();
  });
});
