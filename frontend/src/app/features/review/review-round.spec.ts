import { localStatus, localThread } from '../../testing/fake-backend';
import { ReviewRound, reviewRound, roundStatus, roundSummary } from './review-round';

/** Geen gesprekken: niets open, niets verstuurd. */
const NO_ROUND: ReviewRound = { total: 0, openByPath: new Map(), open: 0, unsent: [], sent: 0, addressed: 0, lastSent: null, back: false };

const SENT = new Date('2026-12-16T10:00:00Z');
const BEFORE = new Date('2026-12-16T09:00:00Z');
const AFTER = new Date('2026-12-16T11:00:00Z');

describe('reviewRound', () => {
  it('telt open gesprekken per bestand, wat nog niet verstuurd is, en een onbekende stand als open', () => {
    const round = reviewRound(
      [localThread({ id: 'a' }), localThread({ id: 'b' }), localThread({ id: 'c', path: 'b.go' }), localThread({ id: 'd', path: 'b.go' })],
      [localStatus({ id: 'a' }), localStatus({ id: 'b', state: 'addressed' }), localStatus({ id: 'd' })],
      BEFORE,
    );

    expect(round.total).toBe(4);
    expect(round.open).toBe(3);
    expect([...round.openByPath]).toEqual([
      ['internal/a.go', 1],
      ['b.go', 2],
    ]);
    // Het afgehandelde gesprek hoeft niet meer naar de agent.
    expect(round.unsent).toEqual(['a', 'c', 'd']);
    expect(round.lastSent).toBeNull();
    expect(round.back).toBe(false);
  });

  it('weet wanneer er verstuurd is en of de agent daarna terugkwam', () => {
    const threads = [localThread({ id: 'a', sent: SENT }), localThread({ id: 'b', sent: SENT }), localThread({ id: 'c' })];
    const statuses = [localStatus({ id: 'a', state: 'addressed' }), localStatus({ id: 'b' }), localStatus({ id: 'c' })];

    const waiting = reviewRound(threads, statuses, BEFORE);

    expect(waiting).toMatchObject({ sent: 2, addressed: 1, lastSent: SENT, back: false, unsent: ['c'] });
    expect(reviewRound(threads, statuses, AFTER).back).toBe(true);
    expect(reviewRound(threads, statuses, null).back).toBe(false);
  });

  it('vat de stand samen voor de kop', () => {
    expect(roundSummary(NO_ROUND)).toBe('');
    expect(roundSummary(reviewRound([localThread({ id: 'a' }), localThread({ id: 'b' })], [], BEFORE))).toBe('2 open comments · 2 not sent');
    expect(roundSummary(reviewRound([localThread({ sent: SENT })], [localStatus({ state: 'addressed' })], BEFORE))).toBe('all comments addressed');
  });

  it('zegt wat de ronde betekent voor de beslissing', () => {
    const now = new Date(SENT.getTime() + 60_000);
    const sent = [localThread({ id: 'a', sent: SENT }), localThread({ id: 'b', sent: SENT })];
    const statuses = [localStatus({ id: 'a', state: 'addressed' }), localStatus({ id: 'b' })];

    expect(roundStatus(NO_ROUND)).toBe('');
    expect(roundStatus(reviewRound([localThread()], [], BEFORE))).toBe('1 comment not sent yet');
    expect(roundStatus(reviewRound(sent, statuses, BEFORE), now)).toMatch(/^Comments sent at \d\d:\d\d; waiting for the agent$/);
    expect(roundStatus(reviewRound(sent, statuses, BEFORE), new Date('2026-12-20T10:00:00Z'))).toBe('Comments sent on 16 Dec; waiting for the agent');
    expect(roundStatus(reviewRound(sent, statuses, AFTER), now)).toBe('1 of 2 comments addressed');
  });
});
