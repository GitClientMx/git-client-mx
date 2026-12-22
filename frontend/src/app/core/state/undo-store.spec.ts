import { TestBed } from '@angular/core/testing';

import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lastErrorToast, lastSuccessText, messageOf, successToasts } from '../../testing/toasts';
import { AppError } from '../wails/app-error';
import { UndoItem, UndoKind } from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { UndoStore, describeBlocked, describeUndo } from './undo-store';

function item(id: string, overrides: Partial<UndoItem> = {}): UndoItem {

  return { id, kind: UndoKind.UndoCommit, title: `Commit "${id}"`, at: new Date('2026-11-14T10:00:00Z'), blocked: '', ...overrides };
}

describe('UndoStore', () => {
  let backend: FakeBackend;
  let store: UndoStore;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.undoList.mockResolvedValue([item('oud')]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    store = TestBed.inject(UndoStore);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await vi.waitFor(() => expect(store.items()).toHaveLength(1));
  });

  it('biedt wat er al stond niet aan, een nieuwe actie wel', async () => {
    expect(store.offer()).toBeNull();

    backend.undoList.mockResolvedValue([item('nieuw'), item('oud')]);
    backend.emitRepositoryChanged(REPOSITORY.root);

    await vi.waitFor(() => expect(store.offer()?.id).toBe('nieuw'));
  });

  it('haalt de lijst bij het openen één keer op', async () => {
    await new Promise((resolve) => setTimeout(resolve, 50));
    TestBed.tick();

    expect(backend.undoList).toHaveBeenCalledTimes(1);
    expect(backend.redoList).toHaveBeenCalledTimes(1);
  });

  it('biedt een nieuwe actie die al niet meer kan niet aan', async () => {
    backend.undoList.mockResolvedValue([item('nieuw', { blocked: 'head_moved' }), item('oud')]);
    await store.load();

    expect(store.offer()).toBeNull();
  });

  it('draait een actie terug en meldt dat', async () => {
    backend.undoList.mockResolvedValue([item('nieuw'), item('oud')]);
    await store.load();

    expect(await store.undo(item('nieuw'))).toBe(true);
    expect(backend.undo).toHaveBeenCalledWith(REPOSITORY.root, 'nieuw');
    expect(store.offer()).toBeNull();
    expect(lastSuccessText()).toContain('Undone: Commit "nieuw".');
  });

  it('zegt waarom het niet meer kon', async () => {
    backend.undo.mockRejectedValue(new AppError('undo_blocked', 'file_changed'));

    expect(await store.undo(item('oud'))).toBe(false);
    expect(lastErrorToast()?.message).toBe(`${messageOf('undo_blocked')} ${describeBlocked('file_changed')}`);
    expect(describeBlocked('file_changed')).toContain('changed');
  });

  it('doet een ongedaan gemaakte actie opnieuw', async () => {
    backend.redoList.mockResolvedValue([item('terug')]);
    await store.load();

    expect(store.redoItems().map((redo) => redo.id)).toEqual(['terug']);
    expect(await store.redo(item('terug'))).toBe(true);
    expect(backend.redo).toHaveBeenCalledWith(REPOSITORY.root, 'terug');
    expect(lastSuccessText()).toContain('Redone: Commit "terug".');
  });

  it('zegt waarom opnieuw doen niet kon', async () => {
    backend.redo.mockRejectedValue(new AppError('redo_blocked', 'file_in_way'));

    expect(await store.redo(item('terug'))).toBe(false);
    expect(lastErrorToast()?.message).toBe(`${messageOf('redo_blocked')} ${describeBlocked('file_in_way')}`);
  });

  it('legt per soort uit wat ongedaan maken doet', () => {
    expect(describeUndo(item('x'))).toContain('staged');
    expect(describeUndo(item('x', { kind: UndoKind.UndoDiscard }))).toContain('discarded content');
  });

  describe('de melding van een actie in haar aanbod', () => {
    const deleted = item('weg', { kind: UndoKind.UndoDeleteBranch, title: 'Deleted branch "weg"' });
    const text = 'Deleted weg here and on origin. Undo brings it back here only.';

    it('zet de melding in het aanbod, zonder tweede toast', async () => {
      const mark = await store.mark();

      backend.undoList.mockResolvedValue([deleted, item('oud')]);
      await store.announce(mark, text);

      expect(store.offer()?.id).toBe('weg');
      expect(store.offerText()).toBe(text);
      expect(successToasts()).toHaveLength(0);
    });

    it('geeft een aanbod dat er al stond de tekst van de actie', async () => {
      const mark = await store.mark();

      backend.undoList.mockResolvedValue([deleted, item('oud')]);
      await store.load();

      expect(store.offerText()).toBe('Deleted branch "weg".');

      await store.announce(mark, text);

      expect(store.offerText()).toBe(text);
    });

    it('laat de tekst niet hangen aan een volgend aanbod', async () => {
      const mark = await store.mark();

      backend.undoList.mockResolvedValue([deleted, item('oud')]);
      await store.announce(mark, text);
      backend.undoList.mockResolvedValue([item('later'), deleted, item('oud')]);
      await store.load();

      expect(store.offerText()).toBe('Commit "later".');
    });

    it('wordt een gewone toast als de actie niets gaf dat terug kan', async () => {
      const mark = await store.mark();

      await store.announce(mark, 'Picked fix-2.');

      expect(store.offer()).toBeNull();
      expect(lastSuccessText()).toContain('Picked fix-2.');
    });

    it('wordt een gewone toast zonder mark, of als het nieuwe item al niet meer terug kan', async () => {
      backend.undoList.mockResolvedValue([deleted, item('oud')]);
      await store.announce(null, 'Zonder mark.');

      expect(lastSuccessText()).toContain('Zonder mark.');

      const mark = new Set(['oud']);

      backend.undoList.mockResolvedValue([item('vast', { blocked: 'head_moved' }), item('oud')]);
      await store.announce(mark, 'Al vast.');

      expect(lastSuccessText()).toContain('Al vast.');
      expect(store.offerText()).not.toBe('Al vast.');
    });
  });
});
