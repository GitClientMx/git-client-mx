import { TestBed } from '@angular/core/testing';

import { TWO_HUNKS } from '../../testing/diff-fixture';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { AppError } from '../wails/app-error';
import { ChangeKind } from '../wails/backend';
import { ChangesStore, toSelection } from './changes-store';
import { RepositoryStore } from './repository-store';

const ROOT = REPOSITORY.root;

describe('ChangesStore: regels kiezen', () => {
  let backend: FakeBackend;
  let store: ChangesStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]));
    backend.diff.mockResolvedValue(TWO_HUNKS);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(ChangesStore);
    await TestBed.inject(RepositoryStore).open(ROOT);
    TestBed.tick();
    await store.refresh();
  });

  it('kiest regels, en met Shift een reeks', () => {
    expect(store.linesSelectable()).toBe(true);

    store.toggleLine('0:1', false);
    store.toggleLine('1:1', true);

    expect([...store.lines()].sort()).toEqual(['0:1', '0:2', '1:1']);

    store.toggleLine('0:2', false);
    expect([...store.lines()].sort()).toEqual(['0:1', '1:1']);
  });

  it('staget de gekozen regels per hunk, met de kop ter controle', async () => {
    store.toggleLine('0:2', false);
    store.toggleLine('1:1', false);

    expect(await store.applyLines('stage')).toBe(true);

    expect(backend.stageLines).toHaveBeenCalledWith(ROOT, 'a.txt', [
      { hunk: 0, header: '@@ -1,3 +1,3 @@', lines: [2] },
      { hunk: 1, header: '@@ -20,2 +20,3 @@', lines: [1] },
    ]);
    expect(store.lines().size).toBe(0);
  });

  it('kan een hele hunk in één keer', async () => {
    expect(await store.applyLines('discard', 0)).toBe(true);

    expect(backend.discardLines).toHaveBeenCalledWith(ROOT, 'a.txt', [{ hunk: 0, header: '@@ -1,3 +1,3 @@', lines: [1, 2] }]);
  });

  it('houdt de keuze bij een verversing met dezelfde diff, en wist hem bij een andere', async () => {
    store.toggleLine('1:1', false);

    await store.refresh();
    expect(store.lines().size).toBe(1);

    backend.diff.mockResolvedValue({ ...TWO_HUNKS, hunks: [TWO_HUNKS.hunks[1]] });
    await store.refresh();
    expect(store.lines().size).toBe(0);
  });

  it('meldt een verouderde diff als fout', async () => {
    backend.stageLines.mockRejectedValueOnce(new AppError('stale_diff', ''));
    store.toggleLine('1:1', false);

    expect(await store.applyLines('stage')).toBe(false);
    expect(store.actionError()?.code).toBe('stale_diff');
  });

  it('kan niet kiezen bij een binair bestand', async () => {
    backend.diff.mockResolvedValue({ ...TWO_HUNKS, binary: true });
    await store.refresh();

    expect(store.linesSelectable()).toBe(false);
    store.toggleLine('0:1', false);
    expect(store.lines().size).toBe(0);
  });
});

describe('toSelection', () => {
  it('groepeert per hunk, gesorteerd, en slaat onbekende hunks over', () => {
    expect(toSelection(TWO_HUNKS, ['1:1', '0:2', '0:1', '7:0'])).toEqual([
      { hunk: 0, header: '@@ -1,3 +1,3 @@', lines: [1, 2] },
      { hunk: 1, header: '@@ -20,2 +20,3 @@', lines: [1] },
    ]);
  });
});
