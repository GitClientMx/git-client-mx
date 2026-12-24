import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { App, GUIDE_URL } from './app';
import { routes } from './app.routes';
import { RepositoryStore } from './core/state/repository-store';
import { SyncStore } from './core/state/sync-store';
import { ToastStore } from './core/state/toast-store';
import { UndoStore } from './core/state/undo-store';
import { AppError } from './core/wails/app-error';
import { ChangeKind, UndoKind } from './core/wails/backend';
import { describeError } from './core/wails/error-messages';
import { createFakeBackend, FakeBackend, file, operation, provideFakeBackend, REPOSITORY, status } from './testing/fake-backend';
import { errorToasts, lastErrorText, lastSuccessText } from './testing/toasts';

describe('App', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter(routes), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(App);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  async function renderOpen(): Promise<HTMLElement> {

    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified }), file('b.txt', { staged: ChangeKind.ChangeAdded })]));

    const root = await render();

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await vi.waitFor(() => expect(root.querySelector('.tabs__link[href="/dossiers"] .tabs__count')?.textContent).toBe('1'));

    return root;
  }

  function trigger(root: HTMLElement, label: string): HTMLButtonElement {

    const found = [...root.querySelectorAll<HTMLButtonElement>('.trigger')].find((b) => b.querySelector('.trigger__label')?.textContent === label);

    if (found === undefined) {
      throw new Error(`geen knop ${label}`);
    }

    return found;
  }

  function button(scope: ParentNode, label: string): HTMLElement | undefined {

    return [...scope.querySelectorAll<HTMLElement>('button, [role="menuitem"]')].find((b) => b.textContent?.trim().startsWith(label));
  }

  /** De melding rechtsonder met de knop Undo, of `undefined` als die er niet is. */
  function undoToast(root: HTMLElement): HTMLElement | undefined {

    return [...root.querySelectorAll<HTMLElement>('app-toast-item')].find((item) => button(item, 'Undo') !== undefined);
  }

  it('toont geen knop om af te sluiten waar het kruisje de app al sluit', async () => {
    const root = await render();

    expect(root.querySelector('button[aria-label="Quit"]')).toBeNull();
  });

  it('sluit de app pas af na een bevestiging', async () => {
    backend.quitAvailable.mockResolvedValue(true);

    const root = await render();
    const quit = await vi.waitFor(() => {
      const found = root.querySelector<HTMLButtonElement>('button[aria-label="Quit"]');

      expect(found).not.toBeNull();

      return found as HTMLButtonElement;
    });
    const answer = async (label: string): Promise<void> => {

      quit.click();

      // Op de knop wachten, niet op de dialoog: die staat er al voordat zijn teksten getekend zijn.
      const choice = await vi.waitFor(() => {
        const found = [...document.querySelectorAll<HTMLButtonElement>('app-confirm-dialog button')].find((b) => b.textContent?.trim() === label);

        expect(found).toBeDefined();

        return found as HTMLButtonElement;
      });

      choice.click();
      await vi.waitFor(() => expect(document.querySelector('app-confirm-dialog')).toBeNull());
    };

    await answer('Cancel');
    expect(backend.quit).not.toHaveBeenCalled();

    await answer('Quit');
    await vi.waitFor(() => expect(backend.quit).toHaveBeenCalledOnce());
  });

  it('laadt de weergaven die niet in de eerste bundel zitten bij het eerste bezoek', async () => {
    const root = await renderOpen();
    const router = TestBed.inject(Router);

    // Een fout pad vangt TypeScript al; hier gaat het erom dat elke weergave via de echte route,
    // met guard en parameters, ook laadt en verschijnt.
    for (const [url, selector] of [
      ['/branches', 'app-branches-page'],
      ['/stashes', 'app-stashes-page'],
      ['/worktrees', 'app-worktrees-page'],
      ['/blame?path=a.txt', 'app-blame-page'],
      ['/settings', 'app-settings-page'],
    ]) {
      expect(await router.navigateByUrl(url)).toBe(true);
      await vi.waitFor(() => expect(root.querySelector(selector)).not.toBeNull());
    }
  // Vijf lazy chunks laden in één test; onder de belasting van de volledige suite haalt dat de standaard 5 s niet.
  }, 20_000);

  it('toont de git-versie en nog geen repository, zonder tabs', async () => {
    const root = await render();

    expect(root.querySelector('.statusbar')?.textContent).toContain('git 2.54.0.windows.1');
    expect(trigger(root, 'Repository').textContent).toContain('No repository');
    expect(trigger(root, 'Repository').disabled).toBe(false);
    expect(root.querySelector('.tabs')).toBeNull();
    expect(root.querySelector('app-branch-menu')).toBeNull();
  });

  it('toont het adres van de remote in de statusbalk als er een repository open is', async () => {
    backend.remoteUrl.mockResolvedValue('https://github.com/team/repo.git');

    const root = await renderOpen();

    await vi.waitFor(() => expect(root.querySelector('.statusbar__item--remote')?.textContent).toBe('https://github.com/team/repo.git'));
    expect(backend.remoteUrl).toHaveBeenCalledWith(REPOSITORY.root);
  });

  it('opent de projectpagina op de forge met de knop in de top bar', async () => {
    backend.remoteUrl.mockResolvedValue('git@codeberg.org:team/repo.git');

    const root = await renderOpen();
    const button = await vi.waitFor(() => {
      const found = root.querySelector<HTMLButtonElement>('.topbar button[aria-label="Open team/repo on Codeberg"]');

      expect(found).not.toBeNull();

      return found;
    });

    button?.click();
    await vi.waitFor(() => expect(backend.openUrl).toHaveBeenCalledWith('https://codeberg.org/team/repo'));
  });

  it('toont geen knop voor de projectpagina zonder remote', async () => {
    const root = await renderOpen();

    expect(root.querySelector('.topbar button[aria-label^="Open "]')).toBeNull();
  });

  it('toont geen adres in de statusbalk zonder remote', async () => {
    const root = await renderOpen();

    expect(root.querySelector('.statusbar__item--remote')).toBeNull();
  });

  it('kan niet openen zonder git', async () => {
    backend.gitInfo.mockRejectedValue(new AppError('git_not_found', ''));

    const root = await render();

    expect(root.querySelector('.statusbar')?.textContent).toContain('git not found');
    expect(trigger(root, 'Repository').disabled).toBe(true);
  });

  it('toont Dossiers, Worktrees, Changes, History, Repository en Look up als tabs, en de branch, als er een repository open is', async () => {
    const root = await renderOpen();
    const tabs = (): (string | undefined)[] => [...root.querySelectorAll('.tabs__link')].map((a) => a.textContent?.trim().replace(/\s+/g, ' '));

    await vi.waitFor(() => expect(tabs()).toEqual(['Dossiers 1', 'Worktrees', 'Changes 2', 'History', 'Repository', 'Look up']));
    expect(trigger(root, 'Repository').textContent).toContain('demo');
    expect(trigger(root, 'Branch').textContent).toContain('main');

    await TestBed.inject(Router).navigateByUrl('/changes');
    await vi.waitFor(() => expect(root.querySelector('.tabs__link--active')?.textContent).toContain('Changes'));
    expect(tabs()).toEqual(['Dossiers 1', 'Worktrees', 'Changes 2', 'History', 'Repository', 'Look up']);
  });

  it('opent een weergave uit het menu van Look up als tab naast Dossiers', async () => {
    const root = await renderOpen();
    const router = TestBed.inject(Router);
    const tabs = (): (string | undefined)[] => [...root.querySelectorAll('.tabs__link')].map((a) => a.textContent?.trim().replace(/\s+/g, ' '));

    await router.navigateByUrl('/dossiers');
    button(root, 'Look up')?.click();

    await vi.waitFor(() => expect(button(document, 'Branches')).toBeDefined());
    // Worktrees, Changes, History en Repository zijn vaste tabs en staan dus niet in het menu.
    expect([...document.querySelectorAll('.cdk-overlay-container .menu__item > span:first-of-type')].map((span) => span.textContent)).toEqual([
      'Branches',
      'Parked work',
      'Search',
      'Browse files',
      'Compare',
      'Lost & found',
      'Command log',
      'Get something back',
    ]);
    button(document, 'Branches')?.click();

    await vi.waitFor(() => expect(router.url).toBe('/branches'));
    await vi.waitFor(() => expect(tabs()).toEqual(['Dossiers 1', 'Worktrees', 'Changes 2', 'History', 'Repository', 'Branches', 'Look up']));
    expect(root.querySelector('.tabs__link--active')?.textContent).toContain('Branches');
  });

  it('opent een recente repository uit het repository-menu', async () => {
    backend.recentRepositories.mockResolvedValue([
      { path: 'C:\\projects\\ander', name: 'ander', openedAt: new Date('2026-11-13T12:00:00Z'), exists: true },
      { path: 'C:\\projects\\weg', name: 'weg', openedAt: new Date('2026-11-12T12:00:00Z'), exists: false },
    ]);
    const root = await render();

    trigger(root, 'Repository').click();

    const option = (name: string): HTMLElement | null => document.querySelector<HTMLElement>(`[role="option"][aria-label="${name}"]`);

    await vi.waitFor(() => expect(option('ander')).not.toBeNull());
    expect(button(document, 'Open folder')).toBeDefined();
    // Een map die er niet meer is, staat niet in het menu; op het startscherm wel.
    expect(option('weg')).toBeNull();
    option('ander')?.click();

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('C:\\projects\\ander'));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/dossiers'));
  });

  it('wisselt van branch via het zoekveld in het branch-menu', async () => {
    const root = await renderOpen();

    trigger(root, 'Branch').click();

    const search = await vi.waitFor(() => {
      const input = document.querySelector<HTMLInputElement>('.branch-panel__search');

      expect(input).not.toBeNull();

      return input as HTMLInputElement;
    });

    // Eén regel per branch: main staat bovenaan als kaart, dus alleen feature.
    await vi.waitFor(() => expect(document.querySelectorAll('.branch-panel [role="option"]')).toHaveLength(1));
    search.value = 'feat';
    search.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(document.querySelectorAll('.branch-panel [role="option"]')).toHaveLength(1));
    search.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));

    await vi.waitFor(() => expect(backend.switchBranch).toHaveBeenCalledWith(REPOSITORY.root, 'feature'));
    await vi.waitFor(() => expect(document.querySelector('.branch-panel')).toBeNull());
  });

  it('wisselt het thema met de knop in de top bar', async () => {
    const root = await render();
    const theme = root.querySelector<HTMLButtonElement>('.topbar button[aria-label^="Theme"]');
    const before = theme?.getAttribute('aria-label');

    theme?.click();
    await vi.waitFor(() => expect(theme?.getAttribute('aria-label')).not.toBe(before));
    expect(theme?.getAttribute('aria-label')).toMatch(/^Theme: /);
  });
  it('opent de handleiding in de browser met de knop links in de top bar', async () => {
    const root = await render();
    const topbar = root.querySelector('.topbar');
    const guide = topbar?.querySelector<HTMLButtonElement>('button[aria-label="User guide"]');

    expect(topbar?.firstElementChild).toBe(guide);

    guide?.click();
    await vi.waitFor(() => expect(backend.openUrl).toHaveBeenCalledWith(GUIDE_URL));
  });

  it('opent en sluit het paneel van Claude met de knop in de top bar', async () => {
    const root = await render();
    const claude = root.querySelector<HTMLButtonElement>('.topbar button[aria-label="AI assistance"]');

    claude?.click();
    await vi.waitFor(() => expect(root.querySelector('app-assistant-panel')).not.toBeNull());
    expect(claude?.getAttribute('aria-pressed')).toBe('true');

    claude?.click();
    await vi.waitFor(() => expect(root.querySelector('app-assistant-panel')).toBeNull());
  });

  it('toont de knop New agent alleen met een repository open', async () => {
    const root = await render();

    expect(root.querySelector('.topbar button[aria-label="New agent"]')).toBeNull();
  });

  it('opent de dialoog New agent in de cockpit met de knop na Settings in de top bar', async () => {
    const root = await renderOpen();
    const agent = root.querySelector<HTMLButtonElement>('.topbar button[aria-label="New agent"]');

    expect(agent?.previousElementSibling?.getAttribute('aria-label')).toBe('Settings');
    // Alleen een icoon: de naam staat in het aria-label en de tooltip.
    expect(agent?.textContent?.trim()).toBe('');

    agent?.click();

    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/worktrees'));
    await vi.waitFor(() => expect(document.querySelector('app-new-agent-dialog')).not.toBeNull());
  }, 20_000);

  it('laat Claude een mislukte push oplossen', async () => {
    backend.push.mockReturnValue(operation(undefined, new AppError('push_rejected', 'rejected: fetch first')));

    const root = await renderOpen();

    await TestBed.inject(SyncStore).push();
    await vi.waitFor(() => expect(button(root, 'Let Claude fix this')).toBeDefined());
    button(root, 'Let Claude fix this')?.click();

    await vi.waitFor(() =>
      expect(backend.startAssistant).toHaveBeenCalledWith(REPOSITORY.root, { title: describeError(new AppError('push_rejected', '')), code: 'push_rejected', detail: 'rejected: fetch first' }),
    );
    expect(backend.askAssistant).toHaveBeenCalledWith('gesprek-1', expect.stringContaining('Find out what is going on'));
    await vi.waitFor(() => expect(root.querySelector('app-assistant-panel .question')).not.toBeNull());
  });
  it('biedt aan een nieuwe actie ongedaan te maken, en heeft een menu met de laatste acties', async () => {
    const root = await renderOpen();
    const commit = { id: 'c1', kind: UndoKind.UndoCommit, title: 'Commit "Eerste"', at: new Date(), blocked: '' };

    backend.undoList.mockResolvedValue([commit, { ...commit, id: 'c0', title: 'Commit "Ouder"', blocked: 'head_moved' }]);
    backend.emitRepositoryChanged(REPOSITORY.root);

    // Het aanbod staat rechtsonder als melding, niet meer als balk onder de tabs.
    const offer = await vi.waitFor(() => {
      const found = undoToast(root);

      expect(found?.textContent).toContain('Commit "Eerste".');

      return found as HTMLElement;
    });

    expect(root.querySelector('app-undo-offer')?.textContent?.trim()).toBe('');
    button(offer, 'Undo')?.click();
    await vi.waitFor(() => expect(backend.undo).toHaveBeenCalledWith(REPOSITORY.root, 'c1'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Undone: Commit "Eerste".'));
    await vi.waitFor(() => expect(undoToast(root)).toBeUndefined());

    root.querySelector<HTMLButtonElement>('.topbar button[aria-label="Undo"]')?.click();
    await vi.waitFor(() => expect(document.querySelectorAll('.cdk-overlay-container .menu__item')).toHaveLength(3));

    const older = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')][1];

    expect(older.disabled).toBe(true);
    expect(older.textContent).toContain('another commit was made');
  });

  it('vergeet het aanbod om ongedaan te maken bij het kruisje, zonder het in de statusbalk te bewaren', async () => {
    const root = await renderOpen();

    backend.undoList.mockResolvedValue([{ id: 'd1', kind: UndoKind.UndoDeleteBranch, title: 'Deleted branch "oud"', at: new Date(), blocked: '' }]);
    backend.emitRepositoryChanged(REPOSITORY.root);

    const offer = await vi.waitFor(() => {
      const found = undoToast(root);

      expect(found?.textContent).toContain('Deleted branch "oud".');

      return found as HTMLElement;
    });

    offer.querySelector<HTMLButtonElement>('button[aria-label="Close"]')?.click();

    await vi.waitFor(() => expect(undoToast(root)).toBeUndefined());
    expect(TestBed.inject(UndoStore).offer()).toBeNull();
    expect(TestBed.inject(ToastStore).kept()).toHaveLength(0);
  });

  it('toont bij het starten dat het instellingenbestand kapot was', async () => {
    backend.takeSettingsWarning.mockResolvedValueOnce('The settings file was damaged. A copy is in settings.json.corrupt-1.');

    await render();

    await vi.waitFor(() => expect(lastErrorText()).toContain('A copy is in settings.json.corrupt-1.'));
    expect(lastErrorText()).toContain('Settings were reset');
  });

  it('toont een kapot instellingenbestand terwijl de app draait, één keer', async () => {
    await render();
    await vi.waitFor(() => expect(backend.takeSettingsWarning).toHaveBeenCalledTimes(1));
    backend.takeSettingsWarning.mockResolvedValueOnce('The settings file was damaged.').mockResolvedValue('');

    backend.emitSettingsQuarantined();
    await vi.waitFor(() => expect(lastErrorText()).toContain('The settings file was damaged.'));

    backend.emitSettingsQuarantined();
    await vi.waitFor(() => expect(backend.takeSettingsWarning).toHaveBeenCalledTimes(3));
    expect(errorToasts()).toHaveLength(1);
  });

  it('opent de map uit de commandoregel bij het starten als tab', async () => {
    backend.takeLaunchPath.mockResolvedValueOnce('/work/uit-de-terminal');
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]));

    await render();

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('/work/uit-de-terminal'));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/dossiers'));
  });

  it('opent een map uit de commandoregel terwijl de app al draait, één keer', async () => {
    const launched = (): void => backend.emitLaunchOpen();

    await render();
    backend.openRepository.mockClear();
    backend.takeLaunchPath.mockResolvedValueOnce('/work/tweede').mockResolvedValue('');

    launched();

    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('/work/tweede'));

    launched();
    await vi.waitFor(() => expect(backend.takeLaunchPath).toHaveBeenCalledTimes(3));
    expect(backend.openRepository).toHaveBeenCalledTimes(1);
  });

  it('opent niets als er geen map uit de commandoregel is', async () => {
    await render();
    await vi.waitFor(() => expect(backend.takeLaunchPath).toHaveBeenCalled());

    expect(backend.openRepository).not.toHaveBeenCalled();
  });
});
