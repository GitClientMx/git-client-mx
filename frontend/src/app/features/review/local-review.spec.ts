import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, localThread, noRound, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { LocalReview, localPlace } from './local-review';
import { RoundDiff, roundLines, roundSummary } from './round-diff';

@Component({ selector: 'app-host', imports: [LocalReview, RoundDiff], template: '<app-local-review branch="agent/one" path="/work/one" /><app-round-diff path="/work/one" />' })
class Host {}

const SENT = new Date('2026-11-21T10:00:00Z');

describe('LocalReview', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.localReviewThreads.mockResolvedValue([
      localThread(),
      localThread({ id: 't2', path: 'b.go', line: 3, endLine: 5, side: 'old', body: '<b>Drop</b> this', sent: SENT }),
    ]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(Host);

    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.local__list')).not.toBeNull());

    return root;
  }

  function button(root: HTMLElement, text: string): HTMLButtonElement {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(text)) as HTMLButtonElement;
  }

  it('noemt de plaats van een gesprek in woorden', () => {
    expect(localPlace(localThread())).toBe('internal/a.go, line 12');
    expect(localPlace(localThread({ line: 3, endLine: 5, side: 'old' }))).toBe('internal/a.go, lines 3 to 5 (old version)');
  });

  it('kiest wat nog niet verstuurd is vooraf, en toont tekst als tekst', async () => {
    const root = await render();

    expect(backend.localReviewThreads).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one');
    expect(button(root, 'Send').textContent).toContain('Send 1 to agent');
    expect(root.querySelector('b')).toBeNull();
    expect(root.textContent).toContain('<b>Drop</b> this');
    expect(root.textContent).toContain('sent');
  });

  it('stuurt de gekozen gesprekken naar de agent', async () => {
    backend.sendLocalReview.mockResolvedValue({ sent: true, terminal: 't1', prompt: 'p' });
    const root = await render();

    button(root, 'Send').click();

    await vi.waitFor(() => expect(backend.sendLocalReview).toHaveBeenCalledWith(REPOSITORY.root, '/work/one', ['t1']));
    await vi.waitFor(() => expect(root.textContent).toContain('Sent 1 comment to Claude Code.'));
  });

  it('haalt een gesprek weg en leest de lijst opnieuw', async () => {
    const root = await render();

    button(root, 'Delete').click();

    await vi.waitFor(() => expect(backend.deleteLocalReviewComment).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 't1'));
    await vi.waitFor(() => expect(backend.localReviewThreads).toHaveBeenCalledTimes(2));
  });

  it('zegt dat er nog niets is, en dat de vorige ronde ontbreekt', async () => {
    backend.localReviewThreads.mockResolvedValue([]);
    backend.roundDiff.mockResolvedValue(noRound());

    const fixture = TestBed.createComponent(Host);
    const root = fixture.nativeElement as HTMLElement;

    await fixture.whenStable();
    await vi.waitFor(() => expect(root.textContent).toContain('No comments yet'));

    button(root, 'Compare with previous round').click();

    await vi.waitFor(() => expect(root.textContent).toContain('no earlier round'));
    expect(backend.roundDiff).toHaveBeenCalledWith(REPOSITORY.root, '/work/one');
  });
});

describe('RoundDiff', () => {
  it('kleurt de kopregels en de diff van de diffs', () => {
    const lines = roundLines('1:  abc1234 = 1:  abc1234 one\n2:  abc1235 ! 2:  abc1236 two\n    @@ Metadata\n    ## b.txt ##\n    -old\n    +new\n-:  ------- > 3:  abc1238 four\n');

    expect(lines.map((line) => line.kind)).toEqual(['same', 'changed', 'hunk', 'plain', 'minus', 'plus', 'added']);
  });

  it('vat samen wat er veranderde', () => {
    expect(roundSummary(noRound({ found: true, same: 2, changed: 1, added: 1 }))).toBe('2 commits unchanged, 1 changed, 1 added.');
    expect(roundSummary(noRound({ found: true }))).toBe('Nothing to compare.');
  });

  it('toont de uitvoer en waarschuwt zonder overeenkomst', async () => {
    const backend = createFakeBackend();
    const output = '1:  aaaaaaa < -:  ------- one\n-:  ------- > 1:  bbbbbbb two\n';

    backend.roundDiff.mockResolvedValue(noRound({ found: true, old: 'a'.repeat(40), new: 'b'.repeat(40), output, removed: 1, added: 1 }));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(Host);
    const root = fixture.nativeElement as HTMLElement;

    await fixture.whenStable();
    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('previous round'))?.click();

    await vi.waitFor(() => expect(root.querySelector('.round__output')).not.toBeNull());
    expect(root.textContent).toContain('1 added, 1 gone');
    expect(root.textContent).toContain('No commit of the previous round matches');
    expect(root.querySelectorAll('.round__removed')).toHaveLength(1);
  });
});
