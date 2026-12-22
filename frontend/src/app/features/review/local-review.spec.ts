import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { RoundSource } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, localStatus, localThread, noRound, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastSuccessText } from '../../testing/toasts';
import { LocalReview, describeStatus, localPlace, matchesFilter } from './local-review';
import { ReviewComments } from './review-comments';
import { RoundDiff, roundLines, roundSummary } from './round-diff';

@Component({ selector: 'app-host', imports: [LocalReview, RoundDiff], template: '<app-local-review branch="agent/one" path="/work/one" /><app-round-diff path="/work/one" />' })
class Host {}

@Component({ selector: 'app-round-host', imports: [RoundDiff], template: '<app-round-diff path="/work/one" [rounds]="rounds()" />' })
class RoundHost {

  readonly rounds = signal<string[]>([]);
}

const SENT = new Date('2026-11-21T10:00:00Z');

describe('LocalReview', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.localReviewThreads.mockResolvedValue([
      localThread(),
      localThread({ id: 't2', path: 'b.go', line: 3, endLine: 5, side: 'old', body: '<b>Drop</b> this', sent: SENT }),
    ]);
    backend.localReviewStatuses.mockResolvedValue([
      localStatus(),
      localStatus({ id: 't2', state: 'addressed', auto: 'addressed', commit: 'abcdef1234567', subject: 'Handle the error' }),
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

  /** Kiest een regel uit het menu ⋯ van een gesprek (canvas D49). */
  async function menu(root: HTMLElement, place: string, item: string): Promise<void> {

    root.querySelector<HTMLButtonElement>(`[aria-label="More for ${place}"]`)?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container .menu')).not.toBeNull());
    [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find((b) => b.textContent?.trim() === item)?.click();
  }

  function button(root: HTMLElement, text: string): HTMLButtonElement {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(text)) as HTMLButtonElement;
  }

  it('noemt de plaats van een gesprek in woorden', () => {
    expect(localPlace(localThread())).toBe('internal/a.go, line 12');
    expect(localPlace(localThread({ line: 3, endLine: 5, side: 'old' }))).toBe('internal/a.go, lines 3 to 5 (old version)');
  });

  it('zet open gesprekken eerst, zonder vinkjes, en toont tekst als tekst', async () => {
    const root = await render();

    expect(backend.localReviewThreads).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one');
    expect(root.querySelector('input[type="checkbox"]')).toBeNull();
    expect([...root.querySelectorAll('.local__state')].map((state) => state.textContent?.trim())).toEqual(['Open', 'Addressed']);
    expect(root.querySelector('.local__group')?.textContent?.trim()).toBe('Addressed · 1');
    expect(button(root, 'Send').textContent?.trim()).toBe('Send 1 open comment to the agent');
    expect(root.querySelector('b')).toBeNull();
    expect(root.textContent).toContain('<b>Drop</b> this');
    expect([...root.querySelectorAll('.local__status')].map((status) => status.textContent?.trim())[0]).toBe('Not sent yet');
    expect(root.querySelectorAll('.local__status')[1].textContent).toContain('Sent to the agent');
  });

  it('toont de antwoorden van de agent als tekst en leest ze opnieuw als de agent zijn status meldt', async () => {
    const root = await render();

    expect(root.querySelector('.local__reply')).toBeNull();

    backend.localReviewThreads.mockResolvedValue([localThread({ replies: [{ body: 'Kept: <i>on purpose</i>', agent: '', created: SENT }] })]);
    backend.emitWorktreeStatus('/work/one');

    await vi.waitFor(() => expect(root.querySelector('.local__reply')?.textContent).toContain('The agent: Kept: <i>on purpose</i>'));
    expect(root.querySelector('.local__reply i')).toBeNull();

    // Met de naam van de client erbij, zodat het antwoord niet van de gebruiker lijkt (#143).
    backend.localReviewThreads.mockResolvedValue([localThread({ replies: [{ body: 'Done.', agent: 'Claude Code', created: SENT }] })]);
    backend.emitWorktreeStatus('/work/one');

    await vi.waitFor(() => expect(root.querySelector('.local__reply')?.textContent).toContain('The agent (Claude Code): Done.'));
  });

  it('leest niet opnieuw als een andere agent zijn status meldt', async () => {
    await render();
    backend.localReviewThreads.mockClear();

    backend.emitWorktreeStatus('/work/two');
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(backend.localReviewThreads).not.toHaveBeenCalled();
  });

  it('leest de lijst opnieuw als een gesprek elders, in de diff, is bewaard', async () => {
    const root = await render();
    const before = backend.localReviewThreads.mock.calls.length;

    backend.localReviewThreads.mockResolvedValue([localThread(), localThread({ id: 't3', body: 'Written in the diff' })]);
    TestBed.inject(ReviewComments).saved.update((count) => count + 1);

    await vi.waitFor(() => expect(root.textContent).toContain('Written in the diff'));
    expect(backend.localReviewThreads.mock.calls.length).toBeGreaterThan(before);
  });

  it('toont de stand per gesprek en filtert op Open en Addressed', async () => {
    const root = await render();

    expect(root.textContent).toContain('addressed in abcdef1 Handle the error');
    expect(root.querySelectorAll('.local__thread')).toHaveLength(2);
    expect(button(root, 'Open').textContent?.trim()).toBe('Open · 1');

    button(root, 'Addressed').click();
    await vi.waitFor(() => expect(root.querySelectorAll('.local__thread')).toHaveLength(1));
    expect(root.textContent).toContain('<b>Drop</b> this');

    button(root, 'Open').click();
    await vi.waitFor(() => expect(root.textContent).not.toContain('<b>Drop</b> this'));
    expect(root.querySelectorAll('.local__thread')).toHaveLength(1);
  });

  it('houdt een gesprek zonder te volgen regel zichtbaar met de reden, onder Open', async () => {
    backend.localReviewStatuses.mockResolvedValue([localStatus({ state: 'unknown', auto: 'unknown', reason: 'the file is binary' })]);
    const root = await render();

    button(root, 'Open').click();

    await vi.waitFor(() => expect(root.textContent).toContain('unknown: the file is binary'));
    expect(root.textContent).toContain('return nil');
    expect(root.querySelector('.local__state')?.textContent?.trim()).toBe('Unknown');
    // Wat niet afgehandeld en niet verstuurd is, gaat mee, zoals in het review-dossier.
    expect(button(root, 'Send').textContent?.trim()).toBe('Send 1 open comment to the agent');
  });

  it('laat een gesprek met de hand heropenen of afhandelen', async () => {
    const root = await render();

    button(root, 'Reopen').click();

    await vi.waitFor(() => expect(backend.markLocalReview).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 't2', 'open'));

    button(root, 'Mark addressed').click();

    await vi.waitFor(() => expect(backend.markLocalReview).toHaveBeenCalledWith(REPOSITORY.root, 'agent/one', 't1', 'addressed'));
  });

  it('beschrijft en filtert standen, en verzint er geen als ze ontbreken', () => {
    expect(describeStatus(undefined)).toBe('unknown: the state could not be read');
    expect(describeStatus(localStatus({ state: 'addressed', commit: '1234567890', subject: 'Fix', manual: true }))).toBe('addressed in 1234567 Fix (set by you)');
    expect(matchesFilter(undefined, 'open')).toBe(true);
    expect(matchesFilter(undefined, 'addressed')).toBe(false);
    expect(matchesFilter(localStatus({ state: 'addressed' }), 'open')).toBe(false);
  });

  it('stuurt de gekozen gesprekken naar de agent', async () => {
    backend.sendLocalReview.mockResolvedValue({ sent: true, terminal: 't1', prompt: 'p' });
    const root = await render();

    button(root, 'Send').click();

    await vi.waitFor(() => expect(backend.sendLocalReview).toHaveBeenCalledWith(REPOSITORY.root, '/work/one', ['t1']));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Sent 1 comment to Claude Code.'));
  });

  it('stuurt vanuit het menu alleen dat ene gesprek', async () => {
    backend.localReviewThreads.mockResolvedValue([localThread(), localThread({ id: 't3', line: 20, body: 'And this' })]);
    backend.localReviewStatuses.mockResolvedValue([localStatus(), localStatus({ id: 't3' })]);
    backend.sendLocalReview.mockResolvedValue({ sent: true, terminal: 't1', prompt: 'p' });
    const root = await render();

    expect(button(root, 'Send').textContent?.trim()).toBe('Send 2 open comments to the agent');
    await menu(root, 'internal/a.go, line 20', 'Send only this one to the agent');

    await vi.waitFor(() => expect(backend.sendLocalReview).toHaveBeenCalledWith(REPOSITORY.root, '/work/one', ['t3']));
  });

  it('haalt een gesprek weg en leest de lijst opnieuw', async () => {
    const root = await render();

    await menu(root, 'internal/a.go, line 12', 'Delete comment');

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

  it('vergelijkt met een gekozen ronde van de wachtrij', async () => {
    const backend = createFakeBackend();
    const tips = ['a'.repeat(40), 'b'.repeat(40), 'c'.repeat(40)];

    backend.roundDiffAgainst.mockResolvedValue(noRound({
      found: true,
      source: RoundSource.RoundFromQueue,
      old: tips[1] ?? '',
      new: tips[2] ?? '',
      output: '1:  bbbbbbb = 1:  ccccccc one\n',
      same: 1,
      matched: true,
    }));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(RoundHost);
    const root = fixture.nativeElement as HTMLElement;

    fixture.componentInstance.rounds.set(tips);
    await fixture.whenStable();

    const select = root.querySelector<HTMLSelectElement>('#round-against');

    expect([...(select?.options ?? [])].map((option) => option.textContent?.trim())).toEqual([
      'The previous round',
      'Merge queue round 1 (aaaaaaa)',
      'Merge queue round 2 (bbbbbbb)',
      'Merge queue round 3 (ccccccc)',
    ]);

    if (select === null) {
      throw new Error('select ontbreekt');
    }

    select.value = tips[1] ?? '';
    select.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(backend.roundDiffAgainst).toHaveBeenCalledWith(REPOSITORY.root, '/work/one', tips[1]));
    await vi.waitFor(() => expect(root.textContent).toContain('Against round 2 of the merge queue.'));
    expect(backend.roundDiff).not.toHaveBeenCalled();
  });

  it('toont de keuze van rondes pas bij twee of meer rondes', async () => {
    const backend = createFakeBackend();

    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(RoundHost);

    fixture.componentInstance.rounds.set(['a'.repeat(40)]);
    await fixture.whenStable();

    expect((fixture.nativeElement as HTMLElement).querySelector('#round-against')).toBeNull();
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
