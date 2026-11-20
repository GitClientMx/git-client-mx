import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { RELEASE_POLL_MS } from '../../core/state/release-store';
import { BranchesPage } from './branches-page';

/** Release… op de pagina Branches: het plan, de waarschuwingen, en tag maken en pushen. */
describe('Release… in BranchesPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(BranchesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.row__name').length).toBeGreaterThan(0));

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  async function openDialog(root: HTMLElement): Promise<HTMLElement> {

    button(root, 'Release…')?.click();

    return vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.cdk-dialog-container');

      expect(found).not.toBeNull();

      return found as HTMLElement;
    });
  }

  it('toont het plan: de volgende versies, de notes en dat CI geslaagd is, met de minor als voorstel', async () => {
    const dialog = await openDialog(await render());

    expect(dialog.textContent).toContain('2 commits since v1.0.0');
    expect(dialog.textContent).toContain('CI passed on this commit');
    expect([...dialog.querySelectorAll('.release__bump')].map((option) => option.textContent?.replace(/\s+/g, ' ').trim())).toEqual([
      'patch v1.0.1',
      'minor v1.1.0',
      'major v2.0.0',
    ]);
    expect(dialog.querySelector<HTMLInputElement>('#release-tag')?.value).toBe('v1.1.0');
    expect(dialog.querySelector<HTMLTextAreaElement>('#release-message')?.value).toBe('Release v1.1.0');
    expect(dialog.querySelector('.release__notes')?.textContent).toContain('- Add retries');
  });

  it('volgt het bericht de gekozen versie, tot de gebruiker het zelf schrijft', async () => {
    const dialog = await openDialog(await render());

    dialog.querySelectorAll<HTMLInputElement>('.release__bump input')[2].click();
    await vi.waitFor(() => expect(dialog.querySelector<HTMLInputElement>('#release-tag')?.value).toBe('v2.0.0'));
    expect(dialog.querySelector<HTMLTextAreaElement>('#release-message')?.value).toBe('Release v2.0.0');

    const message = dialog.querySelector<HTMLTextAreaElement>('#release-message') as HTMLTextAreaElement;

    message.value = 'Big one';
    message.dispatchEvent(new Event('input'));
    dialog.querySelectorAll<HTMLInputElement>('.release__bump input')[0].click();
    await vi.waitFor(() => expect(dialog.querySelector<HTMLInputElement>('#release-tag')?.value).toBe('v1.0.1'));
    expect(dialog.querySelector<HTMLTextAreaElement>('#release-message')?.value).toBe('Big one');
  });

  it('waarschuwt als CI faalt, en maakt de tag als de gebruiker het toch wil', async () => {
    backend.releasePlan.mockResolvedValue({ ...(await backend.releasePlan('')), ci: 'failed', dirty: true });

    const root = await render();
    const dialog = await openDialog(root);

    expect(dialog.textContent).toContain('CI failed on this commit');
    expect(dialog.textContent).toContain('uncommitted changes');

    button(dialog, 'Create tag and push')?.click();
    await vi.waitFor(() =>
      expect(backend.createRelease).toHaveBeenCalledWith(REPOSITORY.root, { tag: 'v1.1.0', message: 'Release v1.1.0', sign: false }),
    );
    await vi.waitFor(() => expect(root.querySelector('.release-status')?.textContent).toContain('Release v1.1.0 is pushed. Waiting for CI to start'));
  });

  it('toont de release op de forge zodra de workflow hem maakte, met een knop naar de pagina', async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    backend.releasePage.mockResolvedValue({ found: true, url: 'https://forge.example/r/v1.1.0', name: 'v1.1.0', assets: 4, draft: false, prerelease: false });

    try {
      const root = await render();
      const dialog = await openDialog(root);

      button(dialog, 'Create tag and push')?.click();
      await vi.waitFor(() => expect(root.querySelector('.release-status')).not.toBeNull());
      expect(root.querySelector('.release-status')?.textContent).not.toContain('Open release page');

      await vi.advanceTimersByTimeAsync(RELEASE_POLL_MS);
      await vi.waitFor(() => expect(root.querySelector('.release-status')?.textContent).toContain('The release is on the forge with 4 files.'));

      button(root, 'Open release page')?.click();
      await vi.waitFor(() => expect(backend.openUrl).toHaveBeenCalledWith('https://forge.example/r/v1.1.0'));
    } finally {
      vi.useRealTimers();
    }
  });

  it('zegt dat de commit nog niet op de remote staat', async () => {
    backend.releasePlan.mockResolvedValue({ ...(await backend.releasePlan('')), published: false, ci: '' });

    const dialog = await openDialog(await render());

    expect(dialog.textContent).toContain('not on the remote yet');
  });

  it('toont waarom er geen release te maken is, en opent dan geen dialoog', async () => {
    backend.releasePlan.mockRejectedValue(new AppError('detached', ''));

    const root = await render();

    button(root, 'Release…')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-error-banner')).not.toBeNull());
    expect(document.querySelector('.cdk-dialog-container')).toBeNull();
  });

  it('toont een mislukte push als fout, en laat geen balk van een release achter', async () => {
    backend.createRelease.mockRejectedValue(new AppError('push_rejected', ''));

    const root = await render();
    const dialog = await openDialog(root);

    button(dialog, 'Create tag and push')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-error-banner')).not.toBeNull());
    expect(root.querySelector('.release-status')).toBeNull();
  });
});
