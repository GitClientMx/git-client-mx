import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { PAGE_SIZE } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ChangeKind, LogPage } from '../../core/wails/backend';
import { createFakeBackend, details, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { HistoryPage } from './history-page';
import { allowHeavySpec } from '../../testing/heavy-spec';

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

/** Het vierde zoekveld in Historie: zoeken in de wijzigingen zelf, met tekst (-S) of regex (-G). */
describe('HistoryPage, Search changes', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    localStorage.clear();
    backend = createFakeBackend();
    backend.log.mockResolvedValue(page([entry('aaaaaaa1', { subject: 'Nieuwste' }), entry('bbbbbbb2', { subject: 'Daarvoor' })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function contentInput(root: HTMLElement): HTMLInputElement {

    // Zoeken in de wijzigingen staat onder Filters.
    if (root.querySelector('.filters') === null) {
      root.querySelector<HTMLButtonElement>('.search__filters')?.click();
      TestBed.inject(ApplicationRef).tick();
    }

    return root.querySelector<HTMLInputElement>('input[aria-label="Search the changes of commits"]') as HTMLInputElement;
  }

  function type(input: HTMLInputElement, value: string): void {

    input.value = value;
    input.dispatchEvent(new Event('input'));
  }

  function status(root: HTMLElement): string {

    return root.querySelector('.toolbar__status')?.textContent?.trim() ?? '';
  }

  it('zoekt na een pauze in het typen, met tekst als standaard', async () => {
    const root = await render();
    const input = contentInput(root);

    expect(input.placeholder).toBe('Search changes');
    expect(input.title).toContain('git log -S');

    type(input, 'alp');
    type(input, 'alpha ');

    await vi.waitFor(() =>
      expect(backend.log).toHaveBeenLastCalledWith(
        REPOSITORY.root,
        expect.objectContaining({ content: 'alpha', contentRegex: false }),
        0,
        PAGE_SIZE,
        expect.any(AbortSignal),
      ),
    );
    // Alleen de laatste: het tussenresultaat "alp" ging niet naar git.
    expect(backend.log.mock.calls.some(([, query]) => query.content === 'alp')).toBe(false);
  });

  it('kiest regex, en zoekt dan opnieuw', async () => {
    const root = await render();

    type(contentInput(root), 'alpha := [0-9]');
    await vi.waitFor(() => expect(backend.log).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ content: 'alpha := [0-9]' }), 0, PAGE_SIZE, expect.any(AbortSignal)));

    const regex = [...root.querySelectorAll<HTMLButtonElement>('[role="radiogroup"][aria-label="Search changes as"] [role="radio"]')].find((radio) => radio.textContent?.trim() === 'Regex');

    regex?.click();

    await vi.waitFor(() => expect(backend.log).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ contentRegex: true }), 0, PAGE_SIZE, expect.any(AbortSignal)));
    await vi.waitFor(() => expect(contentInput(root).title).toContain('git log -G'));
  });

  it('toont tijdens het zoeken hoe lang al, en breekt af met Stop', async () => {
    const root = await render();
    const signals: AbortSignal[] = [];

    backend.log.mockImplementation(
      (_root, _query, _offset, _limit, signal) =>
        new Promise<LogPage>((_resolve, reject) => {
          signals.push(signal as AbortSignal);
          signal?.addEventListener('abort', () => reject(new AppError('cancelled', '')));
        }),
    );

    type(contentInput(root), 'alpha');

    await vi.waitFor(() => expect(status(root)).toBe('Searching changes…'));
    expect(root.querySelector('.toolbar__elapsed')?.textContent?.trim()).toBe('0 s');
    // De klok loopt door.
    await vi.waitFor(() => expect(root.querySelector('.toolbar__elapsed')?.textContent?.trim()).toBe('1 s'), { timeout: 3000 });

    const cancel = [...root.querySelectorAll<HTMLButtonElement>('.toolbar button')].find((button) => button.textContent?.trim() === 'Stop');

    cancel?.click();

    await vi.waitFor(() => expect(status(root)).toBe('Search canceled: 0 commits found so far'));
    expect(signals[0].aborted).toBe(true);
    expect(root.querySelector('.toolbar__elapsed')).toBeNull();
    expect(root.textContent).toContain('Search canceled.');
    // Afbreken is geen fout.
    expect(root.querySelector('[role="alert"]')).toBeNull();
  });

  it('zet wat onder Filters aan staat als chips onder de balk, en haalt het met het kruisje weg', async () => {
    const root = await render();

    type(contentInput(root), 'alpha');
    await vi.waitFor(() => expect(root.querySelector('.chip')?.textContent).toContain('Changed'));
    expect(root.querySelector('.search__filters')?.textContent?.trim()).toBe('Filters · 1');

    // Een klik buiten het zoekveld sluit het paneel; de chip blijft.
    document.body.dispatchEvent(new MouseEvent('pointerdown', { bubbles: true }));
    await vi.waitFor(() => expect(root.querySelector('.filters')).toBeNull());
    expect(root.querySelectorAll('.chip').length).toBe(1);

    root.querySelector<HTMLButtonElement>('.chip__remove')?.click();
    await vi.waitFor(() => expect(backend.log).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ content: '' }), 0, PAGE_SIZE, expect.any(AbortSignal)));
    await vi.waitFor(() => expect(root.querySelector('.chip')).toBeNull());
  });

  it('legt een ongeldige regex uit', async () => {
    const root = await render();

    backend.log.mockRejectedValue(new AppError('invalid_regex', 'Unmatched ( or \\('));
    type(contentInput(root), 'alpha(');

    await vi.waitFor(() => expect(root.querySelector('[role="alert"]')?.textContent).toContain('That is not a valid regular expression.'));
    expect(root.querySelector('[role="alert"]')?.textContent).toContain('Unmatched ( or \\(');
  });

  it('zet in de details het bestand met de treffer bovenaan, gemarkeerd', async () => {
    backend.commitDetails.mockResolvedValue(
      details('bbbbbbb2', [
        { path: 'a.txt', origPath: '', change: ChangeKind.ChangeModified, lines: null },
        { path: 'src/b.ts', origPath: '', change: ChangeKind.ChangeAdded, lines: null },
      ]),
    );
    backend.contentMatches.mockResolvedValue(['src/b.ts']);

    const root = await render();

    type(contentInput(root), 'alpha');
    await vi.waitFor(() => expect(backend.log).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ content: 'alpha' }), 0, PAGE_SIZE, expect.any(AbortSignal)));
    await vi.waitFor(() => expect(root.querySelector('[data-hash="bbbbbbb2"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="bbbbbbb2"] .commit__subject')?.click();

    await vi.waitFor(() => expect(root.querySelector('.file__tag')).not.toBeNull());

    const files = [...root.querySelectorAll<HTMLElement>('.file')];

    expect(files.map((file) => file.dataset['path'])).toEqual(['src/b.ts', 'a.txt']);
    expect(files[0].querySelector('.file__tag')?.textContent?.trim()).toBe('match');
    expect(files[1].querySelector('.file__tag')).toBeNull();
    expect(root.querySelector('.files__title')?.textContent).toContain('1 matches the search');
    expect(backend.commitDiff).toHaveBeenLastCalledWith(REPOSITORY.root, 'bbbbbbb2', 'src/b.ts', '', false);
  });

  it('toont tijdens het zoeken hoeveel commits er al doorzocht zijn', async () => {
    const root = await render();

    backend.log.mockImplementation(
      (_root, _query, _offset, _limit, signal) =>
        new Promise<LogPage>((_resolve, reject) => {
          signal?.addEventListener('abort', () => reject(new AppError('cancelled', '')));
        }),
    );
    backend.searchProgress.mockResolvedValue({ checked: 1500, total: 20000 });

    type(contentInput(root), 'alpha');

    await vi.waitFor(() => expect(root.querySelector('.toolbar__progress')?.textContent?.trim()).toBe('1,500 of 20,000 commits checked'), { timeout: 3000 });

    const cancel = [...root.querySelectorAll<HTMLButtonElement>('.toolbar button')].find((button) => button.textContent?.trim() === 'Stop');

    cancel?.click();

    await vi.waitFor(() => expect(root.querySelector('.toolbar__progress')).toBeNull());
  });
});
