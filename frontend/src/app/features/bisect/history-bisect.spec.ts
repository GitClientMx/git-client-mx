import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { BisectPhase, BisectVerdict, OperationKind, RefKind } from '../../core/wails/backend';
import { bisectRun, bisectState } from '../../testing/bisect-fixture';
import { createFakeBackend, entry, FakeBackend, page, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { HistoryPage } from '../history/history-page';

const NEWEST = '9'.repeat(40);
const MIDDLE = '5'.repeat(40);
const OLDEST = '1'.repeat(40);

/** Het contextmenu van Historie en de markeringen in de lijst, tijdens en voor een bisect. */
describe('Bisect in History', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend = createFakeBackend();
    backend.log.mockResolvedValue(
      page([
        entry(NEWEST, { subject: 'commit 9', refs: [{ name: 'main', kind: RefKind.RefBranch, current: false }] }),
        entry('7'.repeat(40), { subject: 'commit 7' }),
        entry(MIDDLE, { subject: 'commit 5' }),
        entry('3'.repeat(40), { subject: 'commit 3' }),
        entry(OLDEST, { subject: 'commit 1' }),
      ]),
    );
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  function bisecting(): void {

    backend.status.mockResolvedValue(status([], undefined, runningOperation({ kind: OperationKind.OperationBisect, theirs: '', commit: MIDDLE, subject: 'commit 5' })));
    backend.bisectState.mockResolvedValue(bisectState());
  }

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function menuItem(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find((b) => b.textContent?.includes(label));
  }

  async function openMenu(root: HTMLElement, hash: string): Promise<void> {

    await vi.waitFor(() => expect(root.querySelector(`[data-hash="${hash}"]`)).not.toBeNull());
    root.querySelector(`[data-hash="${hash}"]`)?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
    await vi.waitFor(() => expect(menuItem('Copy hash')).toBeDefined());
  }

  async function confirmPrompt(label: string, value: string): Promise<void> {

    const input = document.querySelector<HTMLInputElement>('#prompt-input');

    if (input !== null) {
      input.value = value;
      input.dispatchEvent(new Event('input'));
    }

    const button = (): HTMLButtonElement | undefined => [...document.querySelectorAll<HTMLButtonElement>('.dialog button')].find((b) => b.textContent?.trim() === label);

    await vi.waitFor(() => expect(button()?.disabled).toBe(false));
    button()?.click();
  }

  it('begint met Mark as bad een bisect, met een goede commit uit de dialoog', async () => {
    const root = await render();

    await openMenu(root, NEWEST);
    expect(menuItem('Mark as good (start bisect)')?.disabled).toBe(false);
    expect(menuItem('Skip in bisect')).toBeUndefined();
    menuItem('Mark as bad (start bisect)')?.click();

    await vi.waitFor(() => expect(document.querySelector('#prompt-title')?.textContent).toBe('Start bisect: 9999999 is bad'));
    expect(document.querySelector('.dialog')?.textContent).toContain('Good commit (optional)');
    await confirmPrompt('Start bisect', 'v1.0');

    await vi.waitFor(() => expect(backend.startBisect).toHaveBeenCalledWith(REPOSITORY.root, NEWEST, 'v1.0'));
  });

  it('begint met Mark as good een bisect, met de huidige branch als foute kant', async () => {
    const root = await render();

    await openMenu(root, OLDEST);
    menuItem('Mark as good (start bisect)')?.click();

    // Vooraf ingevuld; leeg laten mag ook, dan markeer je de foute later in de lijst.
    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#prompt-input')?.value).toBe('main'));
    await confirmPrompt('Start bisect', '');

    await vi.waitFor(() => expect(backend.startBisect).toHaveBeenCalledWith(REPOSITORY.root, '', OLDEST));
  });

  it('biedt Replay last bisect alleen aan als er een bewaard logboek is, en speelt het af', async () => {
    let root = await render();

    await openMenu(root, NEWEST);
    expect(menuItem('Replay last bisect')).toBeUndefined();

    TestBed.resetTestingModule();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
    backend = createFakeBackend();
    backend.log.mockResolvedValue(page([entry(NEWEST, { subject: 'commit 9' })]));
    backend.bisectState.mockResolvedValue(bisectState({ phase: BisectPhase.BisectNone, savedLog: true }));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });

    root = await render();
    await vi.waitFor(() => expect(backend.bisectState).toHaveBeenCalled());
    await openMenu(root, NEWEST);
    await vi.waitFor(() => expect(menuItem('Replay last bisect')).toBeDefined());
    menuItem('Replay last bisect')?.click();

    await vi.waitFor(() => expect(backend.replayBisect).toHaveBeenCalledWith(REPOSITORY.root));
  });

  it('start niets als de dialoog geannuleerd wordt', async () => {
    const root = await render();

    await openMenu(root, NEWEST);
    menuItem('Mark as bad (start bisect)')?.click();
    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());
    [...document.querySelectorAll<HTMLButtonElement>('.dialog button')].find((b) => b.textContent?.trim() === 'Cancel')?.click();

    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).toBeNull());
    expect(backend.startBisect).not.toHaveBeenCalled();
  });

  it('markeert tijdens een bisect elke commit uit het menu', async () => {
    bisecting();

    const root = await render();

    await vi.waitFor(() => expect(backend.bisectState).toHaveBeenCalled());
    await openMenu(root, '7'.repeat(40));
    // Geen tweede bisect; wel een oordeel over deze commit. Andere acties wachten tot de bisect klaar is.
    expect(menuItem('start bisect')).toBeUndefined();
    expect(menuItem('Revert')?.disabled).toBe(true);
    menuItem('Mark as bad')?.click();
    await vi.waitFor(() => expect(backend.markBisect).toHaveBeenCalledWith(REPOSITORY.root, BisectVerdict.BisectBad, '7'.repeat(40)));

    await openMenu(root, '3'.repeat(40));
    menuItem('Skip in bisect')?.click();
    await vi.waitFor(() => expect(backend.markBisect).toHaveBeenLastCalledWith(REPOSITORY.root, BisectVerdict.BisectSkip, '3'.repeat(40)));
  });

  it('kan niet markeren terwijl het testcommando loopt', async () => {
    bisecting();
    backend.bisectState.mockResolvedValue(bisectState({ run: bisectRun() }));

    const root = await render();

    await vi.waitFor(() => expect(backend.bisectState).toHaveBeenCalled());
    await openMenu(root, '7'.repeat(40));

    await vi.waitFor(() => expect(menuItem('Mark as good')?.disabled).toBe(true));
    expect(menuItem('Mark as bad')?.disabled).toBe(true);
  });

  it('markeert in de lijst de huidige, de goede, de foute en de overgeslagen commits', async () => {
    bisecting();

    const root = await render();
    const mark = (hash: string): string | undefined => root.querySelector(`[data-hash="${hash}"] app-bisect-mark .mark`)?.textContent?.trim();

    await vi.waitFor(() => expect(mark(MIDDLE)).toBe('testing'));
    expect(mark(NEWEST)).toBe('bad');
    expect(mark(OLDEST)).toBe('good');
    expect(mark('3'.repeat(40))).toBe('skipped');
    expect(mark('7'.repeat(40))).toBeUndefined();
  });

  it('noemt de markeringen met de eigen termen van een bisect uit de terminal', async () => {
    bisecting();
    backend.bisectState.mockResolvedValue(bisectState({ termBad: 'new', termGood: 'old' }));

    const root = await render();
    const mark = (hash: string): string | undefined => root.querySelector(`[data-hash="${hash}"] app-bisect-mark .mark`)?.textContent?.trim();

    await vi.waitFor(() => expect(mark(NEWEST)).toBe('new'));
    expect(mark(OLDEST)).toBe('old');

    await openMenu(root, '7'.repeat(40));
    expect(menuItem('Mark as new')).toBeDefined();
    expect(menuItem('Mark as old')).toBeDefined();
  });

  it('markeert aan het eind de eerste foute commit', async () => {
    bisecting();
    backend.bisectState.mockResolvedValue(bisectState({ phase: BisectPhase.BisectFound, bad: '7'.repeat(40), firstBad: { hash: '7'.repeat(40), subject: 'commit 7' } }));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector(`[data-hash="${'7'.repeat(40)}"] .mark--first-bad`)?.textContent?.trim()).toBe('first bad'));
  });
});
