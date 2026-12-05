import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { SplitPlan } from '../../core/wails/backend';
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
  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function dialog(): HTMLElement {

    return document.querySelector<HTMLElement>('.cdk-dialog-container') as HTMLElement;
  }

  function button(label: string): HTMLButtonElement {

    return [...dialog().querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim().startsWith(label)) as HTMLButtonElement;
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

    // De tweede hunk en het nieuwe bestand gaan naar commit 2.
    const selects = dialog().querySelectorAll<HTMLSelectElement>('select');

    for (const select of [selects[1], selects[2]]) {
      select.value = '1';
      select.dispatchEvent(new Event('change'));
    }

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

    await vi.waitFor(() => expect(button('Split into 2 commits')).toBeDefined());
    expect(dialog().textContent).toContain('force push');

    button('One commit per file').click();
    const messages = dialog().querySelectorAll<HTMLInputElement>('.split__message');
    type(messages[0], 'Eerste');
    type(messages[1], 'Tweede');

    await vi.waitFor(() => expect(button('Split into').disabled).toBe(true));
    dialog().querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    await vi.waitFor(() => expect(button('Split into').disabled).toBe(false));
    button('Split into').click();

    expect((await result)?.allowPushed).toBe(true);
  });

  it('geeft null bij annuleren', async () => {
    const result = askSplit(TestBed.inject(Dialog), plan());

    await vi.waitFor(() => expect(button('Cancel')).toBeDefined());
    button('Cancel').click();

    expect(await result).toBeNull();
  });
});
