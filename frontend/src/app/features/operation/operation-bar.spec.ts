import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { OperationStore } from '../../core/state/operation-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ConflictKind, OperationKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { OperationBar } from './operation-bar';

describe('OperationBar', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), provideRouter([])] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(OperationBar);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  it('is leeg zonder lopende bewerking', async () => {
    const root = await render();

    expect(root.textContent?.trim()).toBe('');
  });

  it('toont een merge met conflicten, en afronden kan pas als ze weg zijn', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { conflict: ConflictKind.ConflictBothModified })], undefined, runningOperation()));

    const root = await render();

    expect(root.querySelector('.operation__title')?.textContent).toBe('Merge van feature in main');
    expect(root.querySelector('.operation__state')?.textContent?.trim()).toBe('1 bestand met een conflict');
    expect(button(root, 'Merge afronden')?.disabled).toBe(true);
    expect(button(root, 'Overslaan')).toBeUndefined();
    expect(root.querySelector('a[href="/changes"]')?.textContent).toBe('Conflicten oplossen');
  });

  it('rondt een merge af als alles opgelost is', async () => {
    backend.status.mockResolvedValue(status([], undefined, runningOperation()));

    const root = await render();

    expect(root.querySelector('.operation__state')?.textContent?.trim()).toBe('Geen conflicten meer');
    button(root, 'Merge afronden')?.click();

    await vi.waitFor(() => expect(backend.continueOperation).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('toont de stap van een rebase en vraagt eerst bij overslaan', async () => {
    backend.status.mockResolvedValue(
      status([], undefined, runningOperation({ kind: OperationKind.OperationRebase, branch: 'feature', ours: 'main', theirs: 'abc1234', commit: 'abc1234'.padEnd(40, '0'), step: 2, total: 5 })),
    );

    const root = await render();

    expect(root.querySelector('.operation__title')?.textContent).toBe('Rebase van feature op main');
    expect(root.querySelector('.operation__detail')?.textContent).toBe('Stap 2 van 5: abc1234 Werk op feature');

    button(root, 'Overslaan')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm__title')?.textContent).toBe('Commit overslaan?'));
    expect(backend.skipOperation).not.toHaveBeenCalled();

    button(document.querySelector('.confirm') ?? document, 'Overslaan')?.click();
    await vi.waitFor(() => expect(backend.skipOperation).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('breekt pas af na bevestiging', async () => {
    backend.status.mockResolvedValue(status([], undefined, runningOperation()));

    const root = await render();

    button(root, 'Afbreken')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm__title')?.textContent).toBe('Merge afbreken?'));
    button(document.querySelector('.confirm') ?? document, 'Afbreken')?.click();

    await vi.waitFor(() => expect(backend.abortOperation).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('toont een fout bij doorgaan', async () => {
    backend.status.mockResolvedValue(status([], undefined, runningOperation({ kind: OperationKind.OperationCherryPick })));
    backend.continueOperation.mockRejectedValueOnce(new AppError('empty_step', ''));

    const root = await render();

    button(root, 'Doorgaan')?.click();

    await vi.waitFor(() => expect(root.querySelector('[role="alert"]')?.textContent).toContain('Sla hem over'));
  });
});

describe('OperationStore', () => {
  let backend: FakeBackend;
  let store: OperationStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(OperationStore);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
  });

  it('ziet conflicten als uitkomst, niet als fout', async () => {
    backend.merge.mockRejectedValueOnce(new AppError('conflict', ''));

    expect(await store.merge('feature', true)).toBe('conflict');
    expect(backend.merge).toHaveBeenCalledWith(REPOSITORY.root, 'feature', true);
    expect(store.error()).toBeNull();
  });

  it('bewaart andere fouten', async () => {
    backend.rebase.mockRejectedValueOnce(new AppError('git_failed', 'cannot rebase: You have unstaged changes.'));

    expect(await store.rebase('main')).toBe('failed');
    expect(store.error()?.detail).toContain('unstaged');

    store.dismissError();
    expect(store.error()).toBeNull();
  });

  it('haalt de lopende bewerking uit de status', async () => {
    expect(store.operation()).toBeNull();

    backend.status.mockResolvedValue(status([], undefined, runningOperation()));
    await TestBed.inject(ChangesStore).refresh();

    expect(store.operation()?.theirs).toBe('feature');
  });
});
