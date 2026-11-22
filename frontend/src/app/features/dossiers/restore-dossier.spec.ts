import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';

import { RepositoryStore } from '../../core/state/repository-store';
import { SnapshotReason, UndoKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { reflogEntry } from '../../testing/fake-reflog';
import { snapshot } from '../../testing/fake-snapshot';
import { RestoreDossier } from './restore-dossier';

describe('RestoreDossier', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    const today = new Date();

    backend = createFakeBackend();
    backend.undoList.mockResolvedValue([{ id: 'u1', kind: UndoKind.UndoDiscard, title: 'Discard changes in ranking.ts', at: today, blocked: '' }]);
    backend.snapshots.mockResolvedValue([snapshot('s1', { time: new Date(today.getTime() - 60_000), reason: SnapshotReason.SnapshotReset })]);
    backend.reflog.mockResolvedValue({
      entries: [reflogEntry('c1', { lost: true, subject: 'Try a faster ranking', time: new Date(today.getTime() - 120_000) })],
      limited: false,
    });
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(RestoreDossier);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** De tekst van elk element, zonder extra witruimte. */
  function text(root: ParentNode, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((el) => el.textContent?.trim().replace(/\s+/g, ' ') ?? '');
  }

  function moment(root: HTMLElement, title: string): HTMLButtonElement {

    return [...root.querySelectorAll<HTMLButtonElement>('.moment')].find((button) => button.textContent?.includes(title))!;
  }

  it('legt undo, snapshots en verloren commits op één tijdlijn', async () => {
    const root = await render();

    await vi.waitFor(() => expect(text(root, '.moment__title')).toEqual(['Discard changes in ranking.ts', 'Before a reset', 'Lost commit: Try a faster ranking']));

    expect(text(root, '.order__group')).toEqual(['Today']);
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Find');
    expect(root.querySelector('.decision .button--primary')).toBeNull();
  });

  it('filtert de tijdlijn op soort', async () => {
    const root = await render();

    await vi.waitFor(() => expect(text(root, '.moment__title')).toHaveLength(3));
    [...root.querySelectorAll<HTMLButtonElement>('.filters__button')].find((button) => button.textContent?.includes('Lost commits'))?.click();

    await vi.waitFor(() => expect(text(root, '.moment__title')).toEqual(['Lost commit: Try a faster ranking']));
  });

  it('maakt een actie ongedaan vanuit het dossier', async () => {
    const root = await render();

    await vi.waitFor(() => expect(moment(root, 'Discard changes')).toBeTruthy());
    moment(root, 'Discard changes').click();

    await vi.waitFor(() => expect(text(root, '.decision .button--primary')).toEqual(['Undo this']));
    expect(text(root, 'app-evidence-card .heading')).toEqual(['Can be undone']);
    expect(root.querySelector('[aria-current="step"]')?.textContent).toContain('Compare');

    root.querySelector<HTMLButtonElement>('.decision .button--primary')?.click();

    await vi.waitFor(() => expect(backend.undo).toHaveBeenCalledWith(REPOSITORY.root, 'u1'));
  });

  it('toont de bestanden van een snapshot en zet ze terug', async () => {
    const root = await render();

    await vi.waitFor(() => expect(moment(root, 'Before a reset')).toBeTruthy());
    moment(root, 'Before a reset').click();

    await vi.waitFor(() => expect(root.querySelectorAll('.files__tab').length).toBeGreaterThan(0));
    expect(text(root, '.decision .button--primary')).toEqual(['Restore these files']);

    root.querySelector<HTMLButtonElement>('.decision .button--primary')?.click();

    await vi.waitFor(() => expect(backend.restoreSnapshot).toHaveBeenCalled());
  });

  it('zet een verloren commit terug als branch met de naam die je kiest', async () => {
    const dialog = TestBed.inject(Dialog);

    vi.spyOn(dialog, 'open').mockReturnValue({ closed: of({ value: 'faster-ranking', checked: false }) } as never);

    const root = await render();

    await vi.waitFor(() => expect(moment(root, 'Try a faster ranking')).toBeTruthy());
    moment(root, 'Try a faster ranking').click();

    await vi.waitFor(() => expect(text(root, '.decision .button--primary')).toEqual(['Restore as a branch…']));
    expect(text(root, 'app-evidence-card .heading')[0]).toBe('On no branch anymore');

    root.querySelector<HTMLButtonElement>('.decision .button--primary')?.click();

    await vi.waitFor(() => expect(backend.createBranch).toHaveBeenCalledWith(REPOSITORY.root, 'faster-ranking', reflogEntry('c1').hash, false));
  });
});
