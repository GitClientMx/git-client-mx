import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { CIState, RebaseAction, RefKind } from '../../core/wails/backend';
import { createFakeBackend, details, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { rebaseCommit, rebasePlan } from '../../testing/rebase-fixture';
import { lastErrorText } from '../../testing/toasts';
import { HistoryPage } from './history-page';

describe('HistoryPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend = createFakeBackend();
    backend.log.mockResolvedValue(
      page([
        entry('aaaaaaa1', { subject: 'Nieuwste', refs: [{ name: 'main', kind: RefKind.RefBranch, current: true }] }),
        entry('bbbbbbb2', { subject: 'Daarvoor' }),
      ]),
    );
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('toont de commits met refs en graph', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('[role="option"]').length).toBeGreaterThan(0));

    expect(root.textContent).toContain('Nieuwste');
    expect(root.querySelector('.ref--current')?.textContent?.trim()).toBe('main');
    expect(root.querySelector('app-graph-cell svg circle')).not.toBeNull();
    expect(root.textContent).toContain('2 commits');
  });

  it('telt een enkele commit in het enkelvoud', async () => {
    backend.log.mockResolvedValue(page([entry('aaaaaaa1', { subject: 'Eerste' })]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.toolbar__status')?.textContent?.trim()).toBe('1 commit'));
  });

  it('toont de CI-status bij commits en tags in beeld, en niets zonder status', async () => {
    backend.log.mockResolvedValue(
      page([
        entry('aaaaaaa1', { subject: 'Nieuwste', refs: [{ name: 'v1.0', kind: RefKind.RefTag, current: false }] }),
        entry('bbbbbbb2', { subject: 'Daarvoor' }),
        entry('ccccccc3', { subject: 'Eerste' }),
      ]),
    );
    backend.ciStatuses.mockResolvedValue({ aaaaaaa1: CIState.CIFailed, bbbbbbb2: CIState.CIRunning });

    const root = await render();
    const status = (hash: string): Element | null => root.querySelector(`[data-hash="${hash}"] app-ci-status`);

    await vi.waitFor(() => expect(backend.ciStatuses).toHaveBeenCalledWith(REPOSITORY.root, ['aaaaaaa1', 'bbbbbbb2', 'ccccccc3']));
    await vi.waitFor(() => expect(status('aaaaaaa1')?.getAttribute('aria-label')).toBe('CI failed'));

    // Bij de tag, in dezelfde rij.
    expect(root.querySelector('[data-hash="aaaaaaa1"] .ref--tag')).not.toBeNull();
    expect(status('aaaaaaa1')?.classList).toContain('ci--failed');
    expect(status('bbbbbbb2')?.getAttribute('title')).toBe('CI running (click to open)');
    expect(status('ccccccc3')).toBeNull();
    // Neutrale woorden: geen naam van een forge.
    expect(root.textContent).not.toMatch(/GitHub|GitLab|Forgejo|Gitea|Bitbucket|Azure/);
  });

  it('houdt de details onderaan in beeld, hoe ver de lijst ook omlaag gaat', async () => {
    // jsdom heeft geen layout: de hoogtes en de ResizeObserver zijn hier met de hand.
    const observers: { callback: ResizeObserverCallback; targets: Element[] }[] = [];
    const heights = { list: 300, details: 296 };

    vi.stubGlobal(
      'ResizeObserver',
      class {

        private readonly observer: { callback: ResizeObserverCallback; targets: Element[] };

        constructor(callback: ResizeObserverCallback) {

          this.observer = { callback, targets: [] };
          observers.push(this.observer);
        }

        observe(target: Element): void {

          this.observer.targets.push(target);
        }

        unobserve(): void {}

        disconnect(): void {}
      },
    );
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function (this: HTMLElement) {
      return this.classList.contains('list') ? heights.list : this.classList.contains('details') ? heights.details : 0;
    });

    const root = await render();
    const splitter = root.querySelector('[aria-label="Height of the commit list"]') as HTMLElement;
    const resize = (list: number, details: number): void => {
      heights.list = list;
      heights.details = details;
      observers.find((observer) => observer.targets.some((target) => target.classList.contains('list')))?.callback([], {} as ResizeObserver);
    };

    await vi.waitFor(() => expect(observers.some((observer) => observer.targets.some((target) => target.classList.contains('list')))).toBe(true));

    // 600px voor lijst, splitter en details: de lijst mag 600 - 4 - 240 = 356 hoog, niet de 360 die hij wilde.
    resize(300, 296);
    await vi.waitFor(() => expect(splitter.getAttribute('aria-valuemax')).toBe('356'));
    expect(splitter.getAttribute('aria-valuenow')).toBe('356');
    expect(root.style.getPropertyValue('--list-height')).toBe('356px');
    expect(root.style.getPropertyValue('--details-min-height')).toBe('240px');

    // Een groter venster geeft de lijst zijn eigen hoogte terug.
    resize(360, 436);
    await vi.waitFor(() => expect(splitter.getAttribute('aria-valuenow')).toBe('360'));

    // Weer kleiner, en dan omhoog: de lijst krimpt meteen, zonder eerst de te grote hoogte terug te lopen.
    resize(300, 296);
    await vi.waitFor(() => expect(splitter.getAttribute('aria-valuenow')).toBe('356'));
    splitter.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowUp' }));
    await vi.waitFor(() => expect(root.style.getPropertyValue('--list-height')).toBe('340px'));
  });

  it('kiest een commit met een klik en laadt de details', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="bbbbbbb2"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="bbbbbbb2"] .commit__subject')?.click();

    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenCalledWith(REPOSITORY.root, 'bbbbbbb2'));
  });

  it('toont bij een commit van een agent op welke vraag hij die schreef', async () => {
    backend.commitDetails.mockImplementation((_root, hash) =>
      Promise.resolve({ ...details(hash), intent: hash === 'bbbbbbb2' ? 'Request: Maak het laden sneller\nApproach: Een cache per bestand.' : '' }),
    );

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="bbbbbbb2"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="bbbbbbb2"] .commit__subject')?.click();
    await vi.waitFor(() => expect(root.querySelector('.intent__text')?.textContent).toBe('Request: Maak het laden sneller\nApproach: Een cache per bestand.'));
    expect(root.querySelector('.intent__title')?.textContent?.trim()).toBe('Why this commit');

    // Een commit zonder vraag heeft het blok niet.
    root.querySelector<HTMLElement>('[data-hash="aaaaaaa1"] .commit__subject')?.click();
    await vi.waitFor(() => expect(root.querySelector('.meta__subject')?.textContent).toContain('aaaaaaa1'));
    expect(root.querySelector('.intent')).toBeNull();
  });

  it('zet Actions boven de titel van de commit, en Copy hash zit in dat menu', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="bbbbbbb2"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="bbbbbbb2"] .commit__subject')?.click();

    const toolbar = await vi.waitFor(() => {
      const found = root.querySelector<HTMLElement>('app-commit-details [role="toolbar"]');

      expect(found).not.toBeNull();

      return found as HTMLElement;
    });
    const title = root.querySelector('app-commit-details .meta__subject');
    const buttons = [...toolbar.querySelectorAll('button')];

    expect(title !== null && toolbar.compareDocumentPosition(title) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(buttons.map((button) => button.textContent?.trim())).toEqual(['Actions']);
    expect(buttons[0].querySelector('app-icon')?.getAttribute('data-icon')).toBe('menu');

    buttons[0].click();

    const item = await vi.waitFor(() => {
      const found = [...document.querySelectorAll<HTMLElement>('[cdkmenuitem]')].find((entry) => entry.textContent?.trim() === 'Copy hash');

      expect(found).toBeDefined();

      return found as HTMLElement;
    });

    item.click();

    expect(copy).toHaveBeenCalledWith(expect.stringMatching(/^bbbbbbb2/));
  });

  it('opent de details op het tabblad Files, met de gegevens van de commit in het tabblad Details', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="bbbbbbb2"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="bbbbbbb2"] .commit__subject')?.click();

    const tab = (id: string): HTMLElement => root.querySelector<HTMLElement>(`#commit-tab-${id}`)!;
    const panel = (id: string): HTMLElement => root.querySelector<HTMLElement>(`#commit-panel-${id}`)!;

    await vi.waitFor(() => expect(root.querySelector('#commit-tab-files')).not.toBeNull());

    // Files staat open: de lijst met bestanden is er, de gegevens zijn verborgen.
    expect(tab('files').getAttribute('aria-selected')).toBe('true');
    expect(tab('details').getAttribute('aria-selected')).toBe('false');
    expect(panel('files').hidden).toBe(false);
    expect(panel('details').hidden).toBe(true);
    expect(tab('files').textContent).toMatch(/Files\s+\d+/);

    tab('details').click();
    await vi.waitFor(() => expect(panel('details').hidden).toBe(false));
    expect(panel('files').hidden).toBe(true);
    expect(panel('details').querySelector('.meta__facts')?.textContent).toContain('Author');

    // Pijltjes wisselen van tabblad, en de keuze is bij Files ook terug te vinden.
    tab('details').dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true, cancelable: true }));
    await vi.waitFor(() => expect(tab('files').getAttribute('aria-selected')).toBe('true'));
    expect(panel('files').hidden).toBe(false);
  });

  it('kiest met de pijltjes de volgende commit', async () => {
    const root = await render();
    const list = root.querySelector<HTMLElement>('app-commit-list');

    await vi.waitFor(() => expect(root.querySelector('[data-hash]')).not.toBeNull());
    list?.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenLastCalledWith(REPOSITORY.root, 'aaaaaaa1'));
    // In de app zit er altijd een render tussen twee toetsaanslagen; die moet de nieuwe selectie doorgeven.
    await vi.waitFor(() => expect(root.querySelector('[role="option"][aria-selected="true"]')?.getAttribute('data-hash')).toBe('aaaaaaa1'));

    list?.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenLastCalledWith(REPOSITORY.root, 'bbbbbbb2'));
  });
  function menuItem(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find((b) => b.textContent?.includes(label));
  }

  async function openMenu(root: HTMLElement, hash: string): Promise<void> {

    await vi.waitFor(() => expect(root.querySelector(`[data-hash="${hash}"]`)).not.toBeNull());
    root.querySelector(`[data-hash="${hash}"]`)?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
    await vi.waitFor(() => expect(menuItem('Copy hash')).toBeDefined());
  }

  it('opent met een rechtsklik het menu op die commit, en revert hem', async () => {
    const root = await render();

    await openMenu(root, 'bbbbbbb2');

    expect(document.querySelector('.cdk-overlay-container .menu__heading')?.textContent).toContain('bbbbbbb');
    menuItem('Revert')?.click();
    await vi.waitFor(() => expect(backend.revert).toHaveBeenCalledWith(REPOSITORY.root, 'bbbbbbb2'));
  });

  it('vraagt hoe ver een reset gaat', async () => {
    const root = await render();

    await openMenu(root, 'bbbbbbb2');
    menuItem('to this commit')?.click();

    await vi.waitFor(() => expect(document.querySelector('#reset-title')?.textContent).toContain('to bbbbbbb'));
    // Mixed is de standaard; kies hard.
    expect(document.querySelector<HTMLInputElement>('input[value="mixed"]')?.checked).toBe(true);
    document.querySelector<HTMLInputElement>('input[value="hard"]')?.click();
    [...document.querySelectorAll<HTMLButtonElement>('.reset button')].find((b) => b.textContent?.trim() === 'Reset')?.click();

    await vi.waitFor(() => expect(backend.reset).toHaveBeenCalledWith(REPOSITORY.root, 'bbbbbbb2', 'hard'));
  });

  it('opent vanaf een commit de editor voor een interactieve rebase, en start hem', async () => {
    const plan = rebasePlan({ commits: [rebaseCommit({ hash: 'bbbbbbb2', subject: 'Daarvoor' }), rebaseCommit({ hash: 'aaaaaaa1', subject: 'Nieuwste' })] });

    backend.rebasePlan.mockResolvedValue(plan);

    const root = await render();

    await openMenu(root, 'bbbbbbb2');
    menuItem('Interactive rebase from here')?.click();

    await vi.waitFor(() => expect(document.querySelector('#rebase-title')?.textContent).toBe('Interactive rebase of main'));
    expect(backend.rebasePlan).toHaveBeenCalledWith(REPOSITORY.root, 'bbbbbbb2');

    const select = document.querySelectorAll<HTMLSelectElement>('.rebase__action')[1];

    select.value = RebaseAction.RebaseDrop;
    select.dispatchEvent(new Event('change'));
    await vi.waitFor(() => expect(document.querySelector<HTMLButtonElement>('.rebase button[type="submit"]')?.disabled).toBe(false));
    document.querySelector<HTMLButtonElement>('.rebase button[type="submit"]')?.click();

    await vi.waitFor(() =>
      expect(backend.interactiveRebase).toHaveBeenCalledWith(REPOSITORY.root, {
        from: 'bbbbbbb2',
        head: 'aaaaaaa1',
        allowPushed: false,
        moveBranches: [],
        steps: [
          { hash: 'bbbbbbb2', action: RebaseAction.RebasePick, message: '' },
          { hash: 'aaaaaaa1', action: RebaseAction.RebaseDrop, message: '' },
        ],
      }),
    );
  });

  it('legt uit waarom een interactieve rebase niet kan', async () => {
    backend.rebasePlan.mockRejectedValue(new AppError('rebase_merge', ''));

    const root = await render();

    await openMenu(root, 'bbbbbbb2');
    menuItem('Interactive rebase from here')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('There is a merge commit between this commit and HEAD.'));
    expect(document.querySelector('#rebase-title')).toBeNull();
  });

  it('vraagt bij een merge-commit tegenover welke ouder gereverted wordt', async () => {
    backend.log.mockResolvedValue(page([entry('ccccccc3', { subject: 'Merge', parents: ['aaaaaaa1', 'bbbbbbb2'] })]));

    const root = await render();

    await openMenu(root, 'ccccccc3');
    menuItem('Revert merge')?.click();
    await vi.waitFor(() => expect(document.querySelector('#merge-parent-title')).not.toBeNull());

    const radios = document.querySelectorAll<HTMLInputElement>('.cdk-overlay-container input[type="radio"]');

    expect(radios).toHaveLength(2);
    expect(radios[0].checked).toBe(true);
    radios[1].click();
    document.querySelector<HTMLButtonElement>('.cdk-overlay-container button.button--primary')?.click();

    await vi.waitFor(() => expect(backend.revertMerge).toHaveBeenCalledWith(expect.any(String), 'ccccccc3', 2));
    expect(backend.revert).not.toHaveBeenCalled();
  });

  it('cherry-pickt een merge-commit tegenover de eerste ouder, en niet na annuleren', async () => {
    backend.log.mockResolvedValue(page([entry('ccccccc3', { subject: 'Merge', parents: ['aaaaaaa1', 'bbbbbbb2'] })]));

    const root = await render();
    const dialogButton = (selector: string) => document.querySelector<HTMLButtonElement>(`.cdk-overlay-container .dialog__actions ${selector}`);

    await openMenu(root, 'ccccccc3');
    menuItem('Cherry-pick merge')?.click();
    await vi.waitFor(() => expect(dialogButton('button')).not.toBeNull());
    dialogButton('button:not(.button--primary)')?.click();
    await vi.waitFor(() => expect(document.querySelector('#merge-parent-title')).toBeNull());
    expect(backend.cherryPickMerge).not.toHaveBeenCalled();

    await openMenu(root, 'ccccccc3');
    menuItem('Cherry-pick merge')?.click();
    await vi.waitFor(() => expect(dialogButton('button.button--primary')).not.toBeNull());
    dialogButton('button.button--primary')?.click();

    await vi.waitFor(() => expect(backend.cherryPickMerge).toHaveBeenCalledWith(expect.any(String), 'ccccccc3', 1));
  });

  /** De gekozen rijen in de lijst met commits. */
  function selectedRows(root: HTMLElement): (string | null)[] {

    return [...root.querySelectorAll('app-commit-list [aria-selected="true"]')].map((row) => row.getAttribute('data-hash'));
  }

  function ctrlClick(root: HTMLElement, hash: string): void {

    root.querySelector(`[data-hash="${hash}"] .commit__subject`)?.dispatchEvent(new MouseEvent('click', { bubbles: true, ctrlKey: true }));
  }

  it('vergelijkt twee commits: Ctrl+klik kiest de tweede, en Compare neemt de oudste als A', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="aaaaaaa1"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="aaaaaaa1"] .commit__subject')?.click();
    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenCalledWith(REPOSITORY.root, 'aaaaaaa1'));
    ctrlClick(root, 'bbbbbbb2');

    // Beide gekozen; de details blijven bij de eerste.
    await vi.waitFor(() => expect(selectedRows(root)).toEqual(['aaaaaaa1', 'bbbbbbb2']));
    expect(root.querySelector('app-commit-list')?.getAttribute('aria-multiselectable')).toBe('true');
    expect(backend.commitDetails).not.toHaveBeenCalledWith(REPOSITORY.root, 'bbbbbbb2');

    // Een rechtsklik op de tweede houdt het paar; het menu hoort bij de eerste, waarvan de details er staan.
    await openMenu(root, 'bbbbbbb2');
    expect(selectedRows(root)).toEqual(['aaaaaaa1', 'bbbbbbb2']);
    expect(document.querySelector('.cdk-overlay-container .menu__heading')?.textContent).toContain('aaaaaaa');
    menuItem('Compare bbbbbbb with aaaaaaa')?.click();

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: 'bbbbbbb2', b: 'aaaaaaa1', diff: null } }));
  });

  it('laat de tweede commit los met nog een Ctrl+klik, en vergeet hem bij een gewone klik', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="aaaaaaa1"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="aaaaaaa1"] .commit__subject')?.click();
    await vi.waitFor(() => expect(selectedRows(root)).toEqual(['aaaaaaa1']));

    ctrlClick(root, 'bbbbbbb2');
    await vi.waitFor(() => expect(selectedRows(root)).toEqual(['aaaaaaa1', 'bbbbbbb2']));
    ctrlClick(root, 'bbbbbbb2');
    await vi.waitFor(() => expect(selectedRows(root)).toEqual(['aaaaaaa1']));
    expect(root.querySelector('app-commit-list')?.hasAttribute('aria-multiselectable')).toBe(false);

    ctrlClick(root, 'bbbbbbb2');
    await vi.waitFor(() => expect(selectedRows(root)).toEqual(['aaaaaaa1', 'bbbbbbb2']));
    root.querySelector<HTMLElement>('[data-hash="bbbbbbb2"] .commit__subject')?.click();
    await vi.waitFor(() => expect(selectedRows(root)).toEqual(['bbbbbbb2']));
  });

  it('vergelijkt één commit met de huidige branch', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();

    await openMenu(root, 'bbbbbbb2');

    const item = menuItem('Compare with');
    const branch = item?.querySelector(':scope > span')?.textContent?.trim().replace('Compare with ', '');

    expect(item?.querySelector('.menu__hint')?.textContent).toContain('Ctrl+click a second commit');
    item?.click();

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: 'bbbbbbb2', b: branch, diff: null } }));
  });
});
