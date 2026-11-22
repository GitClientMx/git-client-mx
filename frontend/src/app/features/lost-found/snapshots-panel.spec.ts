import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { SnapshotReason } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { snapshot } from '../../testing/fake-snapshot';
import { SnapshotsPanel } from './snapshots-panel';

describe('SnapshotsPanel', () => {
  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  let backend: FakeBackend;

  // Vóór een harde reset in de app, en eerder op de vaste tijd; daarnaast een van een agent-worktree.
  const beforeReset = snapshot('aaaaaaa', {
    reason: SnapshotReason.SnapshotReset,
    time: new Date('2026-11-19T10:30:00Z'),
    files: ['src/app.ts', 'src/nieuw.ts', 'notities.md', 'weg.txt'],
    fileCount: 4,
  });
  const automatic = snapshot('bbbbbbb', { time: new Date('2026-11-19T10:00:00Z') });
  const agent = snapshot('ccccccc', {
    reason: SnapshotReason.SnapshotRemoveWorktree,
    time: new Date('2026-11-19T09:00:00Z'),
    worktree: 'C:\\projects\\demo\\.claude\\worktrees\\agent-one',
    current: false,
    branch: 'agent/one',
    files: ['agent.txt'],
  });

  beforeEach(() => {
    backend = createFakeBackend();
    backend.snapshots.mockResolvedValue([beforeReset, automatic, agent]);
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(SnapshotsPanel);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.snapshot')).not.toBeNull());
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function rows(root: HTMLElement): string[] {

    return [...root.querySelectorAll('.snapshot')].map((row) => row.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  function row(root: HTMLElement, index: number): HTMLButtonElement {

    return root.querySelectorAll<HTMLButtonElement>('.snapshot')[index];
  }

  it('toont per snapshot waarom, wanneer, van welke worktree en welke bestanden', async () => {
    const root = await render();

    expect(backend.snapshots).toHaveBeenCalledWith(REPOSITORY.root);
    expect(rows(root)).toHaveLength(3);
    expect(rows(root)[0]).toMatch(/^\d\d:30 Before a hard reset this worktree · main 4 files: app\.ts, nieuw\.ts, notities\.md \+1$/);
    expect(rows(root)[1]).toContain('Automatic, every 10 minutes');
    expect(rows(root)[2]).toContain('Before removing the worktree');
    expect(rows(root)[2]).toContain('agent-one · agent/one');
    expect(root.querySelector('.snapshot__worktree--other')?.getAttribute('title')).toBe(agent.worktree);
    expect(root.querySelector('.toolbar__status')?.textContent?.replace(/\s+/g, ' ')).toContain('3 snapshots · every 10 minutes while open · kept 7 days');
  });

  it('filtert op de geopende worktree als er snapshots van meer worktrees zijn', async () => {
    const root = await render();

    button(root, 'Only this worktree')?.click();

    await vi.waitFor(() => expect(rows(root)).toHaveLength(2));
    expect(button(root, 'Only this worktree')?.getAttribute('aria-pressed')).toBe('true');
  });

  it('heeft geen filter op worktree als alle snapshots van deze worktree zijn', async () => {
    backend.snapshots.mockResolvedValue([beforeReset, automatic]);

    const root = await render();

    expect(button(root, 'Only this worktree')).toBeUndefined();
  });

  it('legt uit wat het vangnet doet als er nog geen snapshots zijn', async () => {
    backend.snapshots.mockResolvedValue([]);
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(SnapshotsPanel);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).toContain('No snapshots of uncommitted work in the last 7 days.'));
    expect(root.textContent?.replace(/\s+/g, ' ')).toContain('even a reset --hard or clean in the terminal can be undone here');
  });

  /** Een knop in de bevestigingsdialoog, die los naast het paneel staat. */
  async function clickConfirm(label: string): Promise<void> {

    const find = (): HTMLButtonElement | undefined =>
      [...document.querySelectorAll<HTMLButtonElement>('app-confirm-dialog button')].find((b) => b.textContent?.trim() === label);

    await vi.waitFor(() => expect(find(), `knop ${label}`).toBeDefined());

    const target = find();

    target?.click();
  }

  it('gooit één snapshot weg na een bevestiging, en ververst de lijst', async () => {
    const root = await render();

    row(root, 0).click();
    await vi.waitFor(() => expect(row(root, 0).getAttribute('aria-current')).toBe('true'));
    backend.snapshots.mockResolvedValue([automatic, agent]);

    button(root, 'Delete…')?.click();
    await clickConfirm('Delete');

    await vi.waitFor(() => expect(backend.deleteSnapshot).toHaveBeenCalledWith(REPOSITORY.root, beforeReset.hash));
    await vi.waitFor(() => expect(root.querySelector('.notice')?.textContent).toContain('The snapshot was deleted.'));
    await vi.waitFor(() => expect(root.querySelectorAll('.snapshot')).toHaveLength(2));
  });

  it('gooit niets weg als de bevestiging geannuleerd wordt', async () => {
    const root = await render();

    row(root, 0).click();
    await vi.waitFor(() => expect(row(root, 0).getAttribute('aria-current')).toBe('true'));

    button(root, 'Delete…')?.click();
    await clickConfirm('Cancel');
    await vi.waitFor(() => expect(document.querySelector('app-confirm-dialog')).toBeNull());

    expect(backend.deleteSnapshot).not.toHaveBeenCalled();
  });

  it('toont bij een snapshot zijn bestanden en diff, en zet hem terug met Restore', async () => {
    backend.restoreSnapshot.mockResolvedValue(['notities.md', 'src/app.ts', 'src/nieuw.ts', 'weg.txt']);
    const root = await render();

    row(root, 0).click();

    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenCalledWith(REPOSITORY.root, beforeReset.hash));
    await vi.waitFor(() => expect(backend.commitDiff).toHaveBeenCalledWith(REPOSITORY.root, beforeReset.hash, 'a.txt', '', false));
    await vi.waitFor(() => expect(row(root, 0).getAttribute('aria-current')).toBe('true'));
    expect(root.querySelector('.step')?.textContent).toContain(REPOSITORY.root);

    const statusCalls = backend.status.mock.calls.length;

    button(root, 'Restore these files')?.click();

    await vi.waitFor(() => expect(backend.restoreSnapshot).toHaveBeenCalledWith(REPOSITORY.root, beforeReset.hash));
    await vi.waitFor(() => expect(root.querySelector('.notice')?.textContent).toContain('Restored 4 files. Undo puts back what was there before.'));
    // De werkmap is veranderd: de status ververst (en daarmee biedt Undo het terugdraaien aan).
    expect(backend.status.mock.calls.length).toBeGreaterThan(statusCalls);
    expect(backend.snapshots).toHaveBeenCalledTimes(2);
  });

  it('weigert met de paden als Restore eigen werk zou overschrijven', async () => {
    backend.restoreSnapshot.mockRejectedValue(new AppError('snapshot_conflict', 'src/app.ts\nnotities.md'));
    const root = await render();

    row(root, 0).click();
    await vi.waitFor(() => expect(button(root, 'Restore these files')).toBeDefined());
    button(root, 'Restore these files')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-error-banner')).not.toBeNull());
    const banner = root.querySelector('app-error-banner')?.textContent ?? '';

    expect(banner).toContain('These files have changed since the snapshot');
    expect(banner).toContain('src/app.ts');
    expect(banner).toContain('notities.md');
    expect(root.querySelector('.notice')).toBeNull();
  });

  it('zegt het als er niets terug te zetten was', async () => {
    const root = await render();

    row(root, 1).click();
    await vi.waitFor(() => expect(button(root, 'Restore these files')).toBeDefined());
    button(root, 'Restore these files')?.click();

    await vi.waitFor(() => expect(root.querySelector('.notice')?.textContent).toContain('Nothing to restore'));
  });

  it('waarschuwt bij een snapshot op een andere commit en noemt te grote bestanden', async () => {
    backend.snapshots.mockResolvedValue([snapshot('ddddddd', { base: 'eeeeeee'.padEnd(40, '0'), skipped: ['video.mp4'] })]);
    const root = await render();

    row(root, 0).click();

    await vi.waitFor(() => expect(root.querySelector('.step')?.textContent).toContain('Taken on another commit (eeeeeee)'));
    expect(root.querySelector('.step__skipped')?.textContent).toContain('video.mp4');
  });

  it('maakt met de hand een snapshot', async () => {
    const root = await render();

    button(root, 'Take snapshot')?.click();

    await vi.waitFor(() => expect(backend.takeSnapshot).toHaveBeenCalledWith(REPOSITORY.root));
    await vi.waitFor(() => expect(root.querySelector('.notice')?.textContent).toContain('Snapshot taken.'));

    backend.takeSnapshot.mockResolvedValue(false);
    button(root, 'Take snapshot')?.click();

    await vi.waitFor(() => expect(root.querySelector('.notice')?.textContent).toContain('Nothing new to save'));
  });

  it('kan Restore niet tijdens een merge of rebase', async () => {
    backend.status.mockResolvedValue(status([], undefined, runningOperation()));
    const root = await render();

    row(root, 0).click();

    await vi.waitFor(() => expect(button(root, 'Restore these files')?.disabled).toBe(true));
  });
});
