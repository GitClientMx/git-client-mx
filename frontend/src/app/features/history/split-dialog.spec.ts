import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { SplitPlan } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { askSplit } from './split-dialog';
import { initialAssignment, perFile, removeCommit, splitProblems, toSplitRequest, unitFiles, unitKey } from './split-units';

const HEAD = 'f'.repeat(40);
const OLDEST = 'a'.repeat(40);

function plan(overrides: Partial<SplitPlan> = {}): SplitPlan {

  const when = new Date('2026-11-20T10:00:00Z');

  return {
    branch: 'agent/one',
    head: HEAD,
    base: 'b'.repeat(40),
    commits: [{ hash: OLDEST, subject: 'wip: alles tegelijk', message: 'wip: alles tegelijk', author: 'Test', date: when, pushed: false, branches: [], held: [] }],
    files: [
      {
        path: 'a.txt',
        oldPath: '',
        change: 'modified',
        whole: false,
        hunks: [
          { header: '@@ -1,3 +1,3 @@', added: 1, removed: 1, preview: '-een\n+EEN' },
          { header: '@@ -18,3 +18,3 @@', added: 2, removed: 0, preview: '+x\n+y' },
        ],
      },
      { path: 'c.txt', oldPath: '', change: 'added', whole: true, hunks: [] },
    ],
    ...overrides,
  };
}

describe('split-units', () => {
  it('maakt een eenheid per hunk en één voor een heel bestand', () => {
    const files = unitFiles(plan());

    expect(files.map((file) => file.units.map((unit) => unit.hunk))).toEqual([[0, 1], [-1]]);
    expect(files[1].units[0].label).toBe('whole file');
    expect(Object.values(initialAssignment(files))).toEqual([0, 0, 0]);
  });

  it('geeft elk bestand een eigen commit', () => {
    const assignment = perFile(unitFiles(plan()));

    expect(assignment[unitKey('a.txt', 0)]).toBe(0);
    expect(assignment[unitKey('a.txt', 1)]).toBe(0);
    expect(assignment[unitKey('c.txt', -1)]).toBe(1);
  });

  it('meldt wat er aan de verdeling ontbreekt', () => {
    const files = unitFiles(plan());

    expect(splitProblems(['Eerste', ''], initialAssignment(files))).toEqual(['Commit 2 needs a message.', 'Commit 2 has no changes.']);
    expect(splitProblems(['Eén'], initialAssignment(files))).toEqual(['Split into at least two commits.']);
    expect(splitProblems(['Eerste', 'Tweede'], { ...initialAssignment(files), [unitKey('c.txt', -1)]: 1 })).toEqual([]);
  });

  it('maakt het verzoek voor Go, in de volgorde van het plan', () => {
    const files = unitFiles(plan());
    const assignment = { ...initialAssignment(files), [unitKey('a.txt', 1)]: 1, [unitKey('c.txt', -1)]: 1 };

    expect(toSplitRequest(plan(), files, ['  Eerste ', 'Tweede'], assignment, true)).toEqual({
      from: OLDEST,
      head: HEAD,
      allowPushed: true,
      commits: [
        { message: 'Eerste', units: [{ path: 'a.txt', hunk: 0, header: '@@ -1,3 +1,3 @@' }] },
        { message: 'Tweede', units: [{ path: 'a.txt', hunk: 1, header: '@@ -18,3 +18,3 @@' }, { path: 'c.txt', hunk: -1, header: '' }] },
      ],
    });
  });

  it('geeft de eenheden van een weggehaalde commit aan de vorige', () => {
    expect(removeCommit({ a: 0, b: 1, c: 2 }, 1)).toEqual({ a: 0, b: 0, c: 1 });
    expect(removeCommit({ a: 0, b: 1 }, 0)).toEqual({ a: 0, b: 0 });
  });
});

describe('SplitDialog', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function dialog(): HTMLElement {

    return document.querySelector<HTMLElement>('.cdk-dialog-container') as HTMLElement;
  }

  function button(label: string): HTMLButtonElement {

    return [...dialog().querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(label)) as HTMLButtonElement;
  }

  function units(): HTMLElement[] {

    return [...dialog().querySelectorAll<HTMLElement>('.split__unit')];
  }

  function type(input: HTMLInputElement, value: string): void {

    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  it('verdeelt de hunks en geeft het verzoek terug', async () => {
    const result = askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(button('Split into 2 commits')).toBeDefined());

    expect(button('Split into').disabled).toBe(true);

    const messages = dialog().querySelectorAll<HTMLInputElement>('.split__message');
    type(messages[0], 'Pas het begin aan');
    type(messages[1], 'Voeg c toe');

    // De tweede hunk gaat met zijn nummer naar commit 2; het nieuwe bestand met een klik, nadat commit 2 gekozen is.
    units()[1].querySelector<HTMLButtonElement>('.split__pick-option[aria-label="Commit 2"]')?.click();
    dialog().querySelector<HTMLButtonElement>('[aria-label="Choose commit 2"]')?.click();
    await vi.waitFor(() => expect(dialog().querySelector('.split__hint')?.textContent).toContain('Commit 2 is chosen.'));
    units()[2].click();

    await vi.waitFor(() => expect(button('Split into').disabled).toBe(false));
    button('Split into').click();

    const request = await result;

    expect(request?.commits.map((commit) => [commit.message, commit.units.map((unit) => `${unit.path}:${unit.hunk}`)])).toEqual([
      ['Pas het begin aan', ['a.txt:0']],
      ['Voeg c toe', ['a.txt:1', 'c.txt:-1']],
    ]);
  });

  it('vraagt om bevestiging als er gepushte commits tussen staan', async () => {
    const pushed = plan();
    pushed.commits[0].pushed = true;
    const result = askSplit(TestBed.inject(Dialog), pushed);

    await vi.waitFor(() => expect(button('Split and rewrite pushed history')).toBeDefined());
    expect(dialog().textContent).toContain('force push agent/one');
    expect(button('Split and rewrite').classList).toContain('button--danger');

    button('One per file').click();
    const messages = dialog().querySelectorAll<HTMLInputElement>('.split__message');
    type(messages[0], 'Eerste');
    type(messages[1], 'Tweede');

    await vi.waitFor(() => expect(button('Split and rewrite').disabled).toBe(true));
    dialog().querySelector<HTMLInputElement>('.split__pushed input[type="checkbox"]')?.click();
    await vi.waitFor(() => expect(button('Split and rewrite').disabled).toBe(false));
    button('Split and rewrite').click();

    expect((await result)?.allowPushed).toBe(true);
  });

  it('zet het voorstel van Claude in de dialoog en splitst pas op de knop', async () => {
    backend.sendSplit.mockReturnValue(
      operation({
        commits: [
          { message: 'Voeg c toe', units: [{ path: 'c.txt', hunk: -1, header: '' }] },
          { message: 'Pas a aan', units: [{ path: 'a.txt', hunk: 0, header: '@@ -1,3 +1,3 @@' }, { path: 'a.txt', hunk: 1, header: '@@ -18,3 +18,3 @@' }] },
        ],
      }),
    );
    const result = askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(button('Suggest with Claude')).toBeDefined());
    button('Suggest with Claude').click();
    await vi.waitFor(() => expect(button('Split into').disabled).toBe(false));

    expect(backend.previewSplit).toHaveBeenCalledWith(REPOSITORY.root, OLDEST, HEAD);
    expect(backend.sendSplit).toHaveBeenCalledWith(REPOSITORY.root, 'p3', []);
    expect([...dialog().querySelectorAll<HTMLInputElement>('.split__message')].map((input) => input.value)).toEqual(['Voeg c toe', 'Pas a aan']);

    button('Split into').click();

    expect((await result)?.commits.map((commit) => commit.units.map((unit) => `${unit.path}:${unit.hunk}`))).toEqual([['c.txt:-1'], ['a.txt:0', 'a.txt:1']]);
  });

  it('toont per hunk een voorproefje met het teken los van de regel en de kleur van de soort', async () => {
    void askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(dialog().querySelector('app-diff-excerpt')).not.toBeNull());
    const first = dialog().querySelector('app-diff-excerpt')!;
    const lines = [...first.querySelectorAll('.excerpt__line')];

    expect(lines.map((line) => line.querySelector('.excerpt__marker')?.textContent)).toEqual(['-', '+']);
    expect(lines.map((line) => line.querySelector('.excerpt__content')?.textContent)).toEqual(['een', 'EEN']);
    expect(lines.map((line) => line.className.includes('is-deleted') ? 'deleted' : line.className.includes('is-added') ? 'added' : '')).toEqual(['deleted', 'added']);
    expect(first.querySelector('.excerpt__number')).toBeNull();
  });

  it('toont waarom een voorstel geweigerd is en laat de dialoog zoals hij was', async () => {
    backend.previewSplit.mockRejectedValue(new AppError('assistant_invalid_split', ''));
    void askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(button('Suggest with Claude')).toBeDefined());
    button('Suggest with Claude').click();

    await vi.waitFor(() => expect(dialog().querySelector('[role="alert"]')?.textContent).toContain('exactly one commit'));
    expect(dialog().querySelectorAll('.split__message')).toHaveLength(2);
    expect(backend.sendSplit).not.toHaveBeenCalled();
  });

  it('biedt geen voorstel aan bij gepushte commits', async () => {
    const pushed = plan();
    pushed.commits[0].pushed = true;
    void askSplit(TestBed.inject(Dialog), pushed);

    await vi.waitFor(() => expect(dialog().textContent).toContain('Suggest with AI is not offered here'));
    expect(button('Suggest with Claude')).toBeUndefined();
  });

  it('zet met Undo suggestion de eigen verdeling terug', async () => {
    backend.sendSplit.mockReturnValue(
      operation({
        commits: [
          { message: 'Voeg c toe', units: [{ path: 'c.txt', hunk: -1, header: '' }] },
          { message: 'Pas a aan', units: [{ path: 'a.txt', hunk: 0, header: '@@ -1,3 +1,3 @@' }, { path: 'a.txt', hunk: 1, header: '@@ -18,3 +18,3 @@' }] },
        ],
      }),
    );
    void askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(button('Suggest with Claude')).toBeDefined());
    type(dialog().querySelector<HTMLInputElement>('.split__message') as HTMLInputElement, 'Mijn eigen');
    button('Suggest with Claude').click();
    await vi.waitFor(() => expect(dialog().querySelectorAll('.split__claude')).toHaveLength(2));

    button('Undo suggestion').click();
    await vi.waitFor(() => expect(dialog().querySelectorAll('.split__claude')).toHaveLength(0));
    expect([...dialog().querySelectorAll<HTMLInputElement>('.split__message')].map((input) => input.value)).toEqual(['Mijn eigen', '']);
  });

  it('zet een wijziging met een cijfertoets in een commit, en filtert op een commit', async () => {
    void askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(units()).toHaveLength(3));
    units()[0].dispatchEvent(new KeyboardEvent('keydown', { key: '2', bubbles: true }));

    await vi.waitFor(() => expect(units()[0].querySelector('.split__num')?.textContent?.trim()).toBe('2'));
    expect(dialog().querySelectorAll('.split__meta')[1]?.textContent).toContain('1 change · 1 file');

    [...dialog().querySelectorAll<HTMLButtonElement>('.split__filter [role="radio"]')].find((radio) => radio.textContent?.trim() === 'In 2 · 1')?.click();
    await vi.waitFor(() => expect(units()).toHaveLength(1));
    expect(units()[0].getAttribute('aria-label')).toContain('a.txt @@ -1,3 +1,3 @@');
  });

  it('zegt bij de commit zelf wat er ontbreekt', async () => {
    void askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(units()).toHaveLength(3));
    type(dialog().querySelector<HTMLInputElement>('.split__message') as HTMLInputElement, 'Eerste');

    await vi.waitFor(() => expect(dialog().querySelectorAll('.split__meta')[1]?.textContent).toContain('needs a message and a change'));
    expect(dialog().querySelector('.split__summary')?.textContent).toContain('Commit 2 needs a message.');
  });

  it('geeft null bij annuleren', async () => {
    const result = askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(button('Cancel')).toBeDefined());
    button('Cancel').click();

    expect(await result).toBeNull();
  });
});
