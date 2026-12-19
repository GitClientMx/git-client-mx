import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lfsLock, lfsLocks } from '../../testing/fake-lfs';
import { lastErrorText, lastToastText } from '../../testing/toasts';
import { ChangesPage } from './changes-page';

/** De lijst en de dialogen laden lazy (@defer), en de sloten komen na de status van LFS. */
const LATER = { timeout: 3000 };

const ROOT = REPOSITORY.root;

/** Git LFS locks in Changes: de groep onder de bestanden, ontgrendelen, en een slot leggen. */
describe('ChangesPage met LFS-locks', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.lfsStatus.mockResolvedValue({ used: true, installed: true, version: 'git-lfs/3.7.1' });
    backend.lfsLocks.mockResolvedValue(lfsLocks([lfsLock(), lfsLock({ id: '2', path: 'art/hero.psd', owner: 'Ander', mine: false })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(ROOT);

    const fixture = TestBed.createComponent(ChangesPage);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /**
   * Wacht tot `check` slaagt. Elke ronde laat de applicatie eerst tot rust komen: een dialoog hangt aan de
   * ApplicationRef, en zonder die ronde staan alleen de vaste teksten erin, nog niet de titel en het bericht.
   */
  function eventually<T>(check: () => T): Promise<T> {

    return vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();

      return check();
    }, LATER);
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function row(root: HTMLElement, path: string): HTMLElement {

    const found = root.querySelector<HTMLElement>(`.lock[data-path="${path}"]`);

    if (found === null) {
      throw new Error(`geen slot op ${path}`);
    }

    return found;
  }

  /** De dialoog die als laatste openging; die van een vorige kan nog sluiten. */
  function dialog(): HTMLElement {

    const containers = document.querySelectorAll<HTMLElement>('.cdk-dialog-container');

    if (containers.length === 0) {
      throw new Error('geen open dialoog');
    }

    return containers[containers.length - 1];
  }

  /** Een knop in de open dialoog; de pagina heeft er soms een met dezelfde naam. */
  function dialogButton(label: string): HTMLButtonElement {

    const found = button(dialog(), label);

    if (found === undefined) {
      throw new Error(`geen knop ${label} in de dialoog`);
    }

    return found;
  }

  async function locksShown(root: HTMLElement): Promise<void> {

    await eventually(() => expect(root.querySelectorAll('.lock[data-path]').length).toBeGreaterThan(0));
  }

  /** Typt in de prompt van "Lock file…" en bevestigt. */
  async function lockFile(root: HTMLElement, path: string): Promise<void> {

    button(root, 'Lock file…')?.click();

    const input = await eventually(() => {
      const field = dialog().querySelector<HTMLInputElement>('#prompt-input');

      expect(field).not.toBeNull();

      return field as HTMLInputElement;
    });

    input.value = path;
    input.dispatchEvent(new Event('input'));
    await TestBed.inject(ApplicationRef).whenStable();
    dialogButton('Lock').click();
  }

  it('toont de groep niet als de repository geen Git LFS gebruikt, en vraagt de server niets', async () => {
    backend.lfsStatus.mockResolvedValue({ used: false, installed: true, version: 'git-lfs/3.7.1' });

    const root = await render();

    await vi.waitFor(() => expect(backend.lfsStatus).toHaveBeenCalled());
    await TestBed.inject(ApplicationRef).whenStable();

    expect(root.textContent).not.toContain('LFS locks');
    expect(backend.lfsLocks).not.toHaveBeenCalled();
  });

  it('toont de groep niet zonder git-lfs: dan staat er alleen de melding', async () => {
    backend.lfsStatus.mockResolvedValue({ used: true, installed: false, version: '' });

    const root = await render();

    await eventually(() => expect(lastToastText('warning')).toContain('Git LFS is not installed'));

    expect(root.textContent).not.toContain('LFS locks');
    expect(backend.lfsLocks).not.toHaveBeenCalled();
  });

  it('haalt de LFS-bestanden op met Pull LFS files, en laat de knop zolang het duurt niet nog eens drukken', async () => {
    let finish: () => void = () => undefined;

    backend.lfsPull.mockReturnValue(new Promise<void>((resolve) => (finish = resolve)));

    const root = await render();

    await locksShown(root);
    button(root, 'Pull LFS files')?.click();

    await eventually(() => expect(backend.lfsPull).toHaveBeenCalledWith(ROOT));
    await eventually(() => expect(button(root, 'Working…')?.disabled).toBe(true));
    expect(button(root, 'Lock file…')?.disabled).toBe(true);

    finish();
    await eventually(() => expect(button(root, 'Pull LFS files')?.disabled).toBe(false));
    expect(backend.lfsPull).toHaveBeenCalledTimes(1);
  });

  it('toont waarom het ophalen mislukte', async () => {
    backend.lfsPull.mockRejectedValue(new AppError('lfs_missing', ''));

    const root = await render();

    await locksShown(root);
    button(root, 'Pull LFS files')?.click();

    await eventually(() => expect(lastErrorText()).toContain('git-lfs'));
  });

  it('toont de sloten met wie ze heeft, en vraagt de server één keer', async () => {
    const root = await render();

    await locksShown(root);

    const titles = [...root.querySelectorAll('.change-group__title')].map((title) => title.textContent?.replace(/\s+/g, ' ').trim());

    expect(titles).toContain('LFS locks 2');
    expect(row(root, 'art/logo.psd').querySelector('.lock__owner')?.textContent?.trim()).toBe('You');
    expect(row(root, 'art/hero.psd').querySelector('.lock__owner')?.textContent?.trim()).toBe('Ander');
    expect(button(row(root, 'art/logo.psd'), 'Unlock')).toBeDefined();
    expect(button(row(root, 'art/hero.psd'), 'Force unlock')).toBeDefined();
    expect(backend.lfsLocks).toHaveBeenCalledTimes(1);
    expect(backend.lfsLocks).toHaveBeenCalledWith(ROOT);
  });

  it('zegt dat er niets vast ligt, en weet zonder verify niet van wie een slot is', async () => {
    backend.lfsLocks.mockResolvedValue(lfsLocks([]));

    const root = await render();

    await eventually(() => expect(root.textContent).toContain('No files are locked.'));

    backend.lfsLocks.mockResolvedValue(lfsLocks([lfsLock({ mine: false, owner: 'Piet' })], false));
    button(root, 'Refresh')?.click();

    await locksShown(root);

    // Zonder te weten van wie het is, beslist de server: geen "You" en geen Force unlock.
    expect(row(root, 'art/logo.psd').querySelector('.lock__owner')?.textContent?.trim()).toBe('Piet');
    expect(button(row(root, 'art/logo.psd'), 'Unlock')).toBeDefined();
    expect(button(row(root, 'art/logo.psd'), 'Force unlock')).toBeUndefined();
  });

  it('heft een eigen slot op en ververst de lijst', async () => {
    const root = await render();

    await locksShown(root);
    button(row(root, 'art/logo.psd'), 'Unlock')?.click();

    await vi.waitFor(() => expect(backend.lfsUnlock).toHaveBeenCalledWith(ROOT, '1', false));
    await vi.waitFor(() => expect(backend.lfsLocks).toHaveBeenCalledTimes(2));
  });

  it('vraagt of het toch moet bij een bestand met ongecommitte wijzigingen, en meldt dat niet als fout', async () => {
    backend.lfsUnlock.mockRejectedValueOnce(new AppError('lfs_unlock_uncommitted', ''));

    const root = await render();

    await locksShown(root);
    button(row(root, 'art/logo.psd'), 'Unlock')?.click();

    await eventually(() => expect(dialog().textContent).toContain('has changes that are not committed yet'));

    expect(root.querySelector('.note--danger')).toBeNull();

    dialogButton('Unlock anyway').click();

    await vi.waitFor(() => expect(backend.lfsUnlock).toHaveBeenLastCalledWith(ROOT, '1', true));
    expect(backend.lfsUnlock).toHaveBeenCalledTimes(2);
  });

  it('laat een slot van een ander alleen met een bevestiging los', async () => {
    const root = await render();

    await locksShown(root);
    button(row(root, 'art/hero.psd'), 'Force unlock')?.click();

    await eventually(() => expect(dialog().textContent).toContain('Ander locked this file'));

    dialogButton('Cancel').click();
    await eventually(() => expect(document.querySelectorAll('.cdk-dialog-container').length).toBe(0));

    expect(backend.lfsUnlock).not.toHaveBeenCalled();

    button(row(root, 'art/hero.psd'), 'Force unlock')?.click();
    await eventually(() => expect(dialog().textContent).toContain('Ander locked this file'));
    dialogButton('Force unlock').click();

    await vi.waitFor(() => expect(backend.lfsUnlock).toHaveBeenCalledWith(ROOT, '2', true));
  });

  it('legt een slot op een bestand dat de gebruiker intypt', async () => {
    const root = await render();

    await locksShown(root);
    await lockFile(root, 'art/new.psd');

    await vi.waitFor(() => expect(backend.lfsLock).toHaveBeenCalledWith(ROOT, 'art/new.psd'));
    await vi.waitFor(() => expect(backend.lfsLocks).toHaveBeenCalledTimes(2));
  });

  it('toont lockable bestanden die alleen-lezen staan met een knop Lock', async () => {
    backend.lfsLockable.mockResolvedValue({ files: ['art/free.psd'], truncated: false });

    const root = await render();

    await eventually(() => expect(root.querySelector('.lock--free[data-path="art/free.psd"]')).not.toBeNull());

    button(root.querySelector<HTMLElement>('.lock--free') as HTMLElement, 'Lock')?.click();

    await vi.waitFor(() => expect(backend.lfsLock).toHaveBeenCalledWith(ROOT, 'art/free.psd'));
  });

  it('pusht de LFS-bestanden met Push LFS files', async () => {
    const root = await render();

    await locksShown(root);
    button(root, 'Push LFS files')?.click();

    await vi.waitFor(() => expect(backend.lfsPush).toHaveBeenCalledWith(ROOT));
  });

  it('vraagt met de naam van het slot of het toch moet als de server een slot weigert, en forceert dan', async () => {
    backend.lfsLocks.mockResolvedValue(lfsLocks([lfsLock({ id: '2', path: 'art/hero.psd', owner: 'Ander', mine: false })], false));
    backend.lfsUnlock.mockRejectedValueOnce(new AppError('lfs_unlock_refused', 'not your lock'));

    const root = await render();

    await locksShown(root);
    button(row(root, 'art/hero.psd'), 'Unlock')?.click();

    await eventually(() => expect(dialog().textContent).toContain('Ander'));

    expect(dialog().textContent).toContain('may belong to someone else');
    expect(backend.lfsUnlock).toHaveBeenCalledTimes(1);

    dialogButton('Force unlock').click();

    await vi.waitFor(() => expect(backend.lfsUnlock).toHaveBeenLastCalledWith(ROOT, '2', true));
  });

  it('meldt dat de server niet te lezen is in plaats van een lege lijst, en probeert opnieuw', async () => {
    backend.lfsLocks.mockRejectedValueOnce(new AppError('lfs_locks_failed', 'Error while retrieving locks: connection refused'));

    const root = await render();

    await eventually(() => expect(root.querySelector('.note--danger')?.textContent).toContain('connection refused'));

    expect(root.textContent).not.toContain('No files are locked.');

    button(root, 'Try again')?.click();

    await locksShown(root);

    expect(root.querySelector('.note--danger')).toBeNull();
  });

  it('toont wat er mis ging bij een slot dat niet te leggen is', async () => {
    backend.lfsLock.mockRejectedValueOnce(new AppError('lfs_locks_failed', 'Locking x.psd failed: already created lock'));

    const root = await render();

    await locksShown(root);
    await lockFile(root, 'x.psd');

    await eventually(() => expect(lastErrorText()).toContain('already created lock'));
  });
});
