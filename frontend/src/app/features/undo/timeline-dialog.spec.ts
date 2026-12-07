import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { UndoItem, UndoKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { openTimeline } from './timeline-dialog';

function item(id: string, blocked = ''): UndoItem {

  return { id, kind: UndoKind.UndoCommit, title: `Actie ${id}`, at: new Date(), blocked };
}

describe('TimelineDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    // De laatst ongedaan gemaakte eerst, zoals de backend het geeft.
    backend.redoList.mockResolvedValue([item('b'), item('c', 'head_moved')]);
    backend.undoList.mockResolvedValue([item('a')]);
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => TestBed.inject(Dialog).closeAll());

  it('zet de acties op volgorde rond Now en doet opnieuw wat kan', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    void openTimeline(TestBed.inject(Dialog));

    const rows = (): HTMLElement[] => [...document.querySelectorAll<HTMLElement>('.timeline__list li')];

    await vi.waitFor(() => expect(rows().length).toBe(4));

    expect(rows().map((row) => row.querySelector('.timeline__text span')?.textContent ?? row.textContent?.trim())).toEqual(['Actie c', 'Actie b', 'Now', 'Actie a']);
    expect(rows()[0].querySelector('button')?.disabled).toBe(true);

    rows()[1].querySelector('button')?.click();

    await vi.waitFor(() => expect(backend.redo).toHaveBeenCalledWith(REPOSITORY.root, 'b'));
  });
});
