import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { FileSearchStore } from '../../core/state/file-search-store';
import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { FileSearch } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, HEAD, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { SearchPage } from './search-page';

const ROOT = REPOSITORY.root;
const OTHER = '/work/ander';

/** README.md heeft vijf treffers, waarvan de lijst er vier gaf; daarnaast een Go-bestand en een in een andere repository. */
const RESULT: FileSearch = {
  searched: 2,
  skipped: ['verdwenen'],
  truncated: false,
  matches: [
    { repository: ROOT, name: 'demo', path: 'docs/README.md', line: 3, text: '  Hello world' },
    { repository: ROOT, name: 'demo', path: 'docs/README.md', line: 9, text: 'Say Hello' },
    { repository: ROOT, name: 'demo', path: 'docs/README.md', line: 12, text: 'Hello again' },
    { repository: ROOT, name: 'demo', path: 'docs/README.md', line: 20, text: 'last Hello' },
    { repository: ROOT, name: 'demo', path: 'src/main.go', line: 12, text: 'func Hello() {}' },
    { repository: OTHER, name: 'ander', path: 'lib/x.go', line: 7, text: 'return Hello' },
  ],
  files: [
    { repository: ROOT, path: 'docs/README.md', count: 5 },
    { repository: ROOT, path: 'src/main.go', count: 1 },
    { repository: OTHER, path: 'lib/x.go', count: 1 },
  ],
};

const NOTHING: FileSearch = { searched: 1, skipped: [], truncated: false, matches: [], files: [] };

describe('SearchPage', () => {
  let backend: FakeBackend;

  afterEach(() => {
    localStorage.clear();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    backend.searchFiles.mockReturnValue(operation(RESULT));
    backend.searchContext.mockResolvedValue({
      lines: [
        { line: 2, text: 'title' },
        { line: 3, text: '  Hello world' },
        { line: 4, text: 'end' },
      ],
      last: { hash: 'b'.repeat(40), author: 'Martijn Schimmel', when: new Date(Date.now() - 3 * 86_400_000), summary: 'Groet de wereld' },
      uncommitted: false,
    });
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(ROOT);

    const fixture = TestBed.createComponent(SearchPage);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function type(input: HTMLInputElement | null, text: string): void {

    if (input === null) {
      throw new Error('geen invoerveld');
    }

    input.value = text;
    input.dispatchEvent(new Event('input'));
  }

  function key(target: Element | null, name: string, init: KeyboardEventInit = {}): void {

    target?.dispatchEvent(new KeyboardEvent('keydown', { key: name, bubbles: true, ...init }));
  }

  it('pakt Ctrl+F voor het veld, maar laat Ctrl+Shift+F aan de app', async () => {
    await render();
    const press = (shiftKey: boolean): boolean => {
      const event = new KeyboardEvent('keydown', { key: 'f', ctrlKey: true, shiftKey, cancelable: true });

      return !document.dispatchEvent(event);
    };

    expect(press(false)).toBe(true);
    expect(press(true)).toBe(false);
  });

  function button(root: HTMLElement, label: string): HTMLButtonElement {

    const found = [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label || b.getAttribute('aria-label') === label);

    if (found === undefined) {
      throw new Error(`geen knop ${label}`);
    }

    return found;
  }

  function texts(root: HTMLElement, selector: string): string[] {

    return [...root.querySelectorAll(selector)].map((e) => e.textContent?.replace(/\s+/g, ' ').trim() ?? '');
  }

  async function searchFor(root: HTMLElement, text: string): Promise<void> {

    type(root.querySelector<HTMLInputElement>('.search__query'), text);
    await vi.waitFor(() => expect(root.querySelector('.match')).not.toBeNull());
  }

  it('zoekt terwijl je typt, met de knopjes in het veld, In en het bereik', async () => {
    const root = await render();

    button(root, 'Match case').click();
    button(root, 'Whole words').click();
    type(root.querySelector<HTMLInputElement>('.in__input'), 'src/, !*.spec.ts');
    type(root.querySelector<HTMLInputElement>('.search__query'), 'Hello');

    await vi.waitFor(() =>
      expect(backend.searchFiles).toHaveBeenLastCalledWith(ROOT, {
        query: 'Hello',
        regex: false,
        caseSensitive: true,
        wholeWord: true,
        paths: ['src/', '!*.spec.ts'],
        all: false,
      }),
    );
    expect(button(root, 'Match case').getAttribute('aria-pressed')).toBe('true');

    // Het bereik zoekt meteen opnieuw.
    root.querySelector<HTMLButtonElement>('.scope')?.click();
    await vi.waitFor(() => expect(document.querySelector('.menu')).not.toBeNull());
    [...document.querySelectorAll<HTMLButtonElement>('.menu__item')].find((item) => item.textContent?.includes('All repositories'))?.click();
    await vi.waitFor(() => expect(backend.searchFiles).toHaveBeenLastCalledWith(ROOT, expect.objectContaining({ all: true })));
    await vi.waitFor(() => expect(root.querySelector('.scope')?.textContent).toContain('All repositories'));
  });

  it('toont per bestand de eerste treffers met het echte aantal, en knoppen per map en soort', async () => {
    const root = await render();

    await searchFor(root, 'Hello');

    expect(texts(root, '.summary')).toEqual(['7 matches in 3 files in 2 repositories']);
    expect(texts(root, '.note')).toEqual(['Could not search verdwenen.']);
    expect(texts(root, '.file__name')).toEqual(['README.md', 'main.go', 'x.go']);
    expect(texts(root, '.file__count')).toEqual(['5 matches', '1 match', '1 match']);
    expect(texts(root, '.match__line')).toEqual(['3', '9', '12', '12', '7']);
    expect(texts(root, '.match__text mark').slice(0, 2)).toEqual(['Hello', 'Hello']);
    expect(texts(root, '.group__title')[1]).toContain('ander');

    // De vierde regel van README.md komt na "and 2 more"; de vijfde gaf git niet (de grens), dus dan zoekt het alleen dat bestand.
    button(root, 'and 2 more in this file').click();
    await vi.waitFor(() => expect(texts(root, '.match__line')).toEqual(['3', '9', '12', '20', '12', '7']));
    expect(root.querySelector('.file__more--note')?.textContent).toContain('1 more');
    button(root, 'Search only this file').click();
    await vi.waitFor(() => expect(backend.searchFiles).toHaveBeenLastCalledWith(ROOT, expect.objectContaining({ paths: ['docs/README.md'] })));
  });

  it('houdt met een knop alleen een map of een soort bestand over', async () => {
    const root = await render();

    await searchFor(root, 'Hello');

    expect(texts(root, '.chip')).toEqual(['All 7', 'docs/5', 'lib/1', 'src/1', '.md5', '.go2']);
    button(root, '.go2').click();
    await vi.waitFor(() => expect(texts(root, '.file__name')).toEqual(['main.go', 'x.go']));
    button(root, 'All 7').click();
    await vi.waitFor(() => expect(texts(root, '.file__name')).toHaveLength(3));

    // Inklappen per bestand, en alles tegelijk.
    root.querySelector<HTMLButtonElement>('.file__title')?.click();
    await vi.waitFor(() => expect(texts(root, '.match__line')).toEqual(['12', '7']));
    button(root, 'Collapse files').click();
    await vi.waitFor(() => expect(root.querySelector('.match')).toBeNull());
    button(root, 'Expand files').click();
    await vi.waitFor(() => expect(root.querySelectorAll('.match')).toHaveLength(5));
  });

  it('kiest de eerste treffer en toont hem in zijn bestand, met wie de regel het laatst veranderde', async () => {
    const root = await render();

    await searchFor(root, 'Hello');

    await vi.waitFor(() => expect(backend.searchContext).toHaveBeenCalledWith(ROOT, ROOT, 'docs/README.md', 3));
    await vi.waitFor(() => expect(root.querySelectorAll('.code__line')).toHaveLength(3));
    expect(root.querySelector('.code__line--current')?.textContent).toContain('Hello world');
    expect(texts(root, '.preview__name')).toEqual(['README.md · line 3']);
    expect(texts(root, '.preview__position')[0]).toContain('Match 1 of 5 in this file');
    expect(texts(root, '.preview__who-text')[0]).toBe('Line 3 last changed by Martijn Schimmel, 3 days ago, in bbbbbbb Groet de wereld');
    expect(root.querySelector('.match--selected .match__line')?.textContent).toBe('3');

    // Pijltjes lopen door de treffers; in het bestand met ↓.
    key(root.querySelector('.search__query'), 'ArrowDown');
    await vi.waitFor(() => expect(root.querySelector('.match--selected .match__line')?.textContent).toBe('9'));
    await vi.waitFor(() => expect(backend.searchContext).toHaveBeenLastCalledWith(ROOT, ROOT, 'docs/README.md', 9));
    button(root, 'Next match in this file').click();
    await vi.waitFor(() => expect(root.querySelector('.match--selected .match__line')?.textContent).toBe('12'));

    // Een klik kiest een andere treffer.
    root.querySelectorAll<HTMLButtonElement>('.match')[3].click();
    await vi.waitFor(() => expect(backend.searchContext).toHaveBeenLastCalledWith(ROOT, ROOT, 'src/main.go', 12));
  });

  it('zegt het als een regel nog niet gecommit is', async () => {
    backend.searchContext.mockResolvedValue({ lines: [{ line: 3, text: 'Hello world' }], last: null, uncommitted: true });
    const root = await render();

    await searchFor(root, 'Hello');

    await vi.waitFor(() => expect(texts(root, '.preview__who-text')).toEqual(['Line 3 is not committed yet: you changed it in the working tree.']));
  });

  it('opent de gekozen treffer met Enter in Blame, en eerst zijn repository als die niet de tab is', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();

    await searchFor(root, 'Hello');
    await vi.waitFor(() => expect(TestBed.inject(FileSearchStore).searched()).toBe('Hello'));

    key(root.querySelector('.search__query'), 'Enter');
    await vi.waitFor(() =>
      expect(navigate).toHaveBeenCalledWith(['/blame'], { queryParams: { path: 'docs/README.md', line: '3', lines: null, fn: null, before: null } }),
    );
    expect(backend.openRepository).toHaveBeenCalledTimes(1);

    // Dubbelklik op een treffer in de andere repository.
    root.querySelectorAll<HTMLButtonElement>('.match')[4].dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith(OTHER));
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/blame'], { queryParams: { path: 'lib/x.go', line: '7', lines: null, fn: null, before: null } }));
  });

  it('opent de gekozen treffer in de editor, in Browse en in History, en kopieert pad en regel', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const navigateByUrl = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();

    await searchFor(root, 'Hello');

    button(root, 'Open in editor').click();
    await vi.waitFor(() => expect(backend.openWorkingFile).toHaveBeenCalledWith(ROOT, 'docs/README.md', ''));

    button(root, 'Show in Browse files').click();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/browse'], { queryParams: { rev: HEAD.commit, dir: null, path: 'docs/README.md' } }));

    button(root, 'History of this file').click();
    await vi.waitFor(() => expect(navigateByUrl).toHaveBeenCalledWith('/history'));
    expect(TestBed.inject(HistoryStore).query().path).toBe('docs/README.md');

    button(root, 'Copy path').click();
    expect(copy).toHaveBeenLastCalledWith('docs/README.md');
    await vi.waitFor(() => expect(button(root, 'Copied')).toBeTruthy());
    button(root, 'Copy line').click();
    expect(copy).toHaveBeenLastCalledWith('  Hello world');
  });

  it('zegt bij niets gevonden wat de zoekopdracht beperkte, met een knop die het verruimt', async () => {
    backend.searchFiles.mockReturnValue(operation(NOTHING));
    const root = await render();

    button(root, 'Match case').click();
    type(root.querySelector<HTMLInputElement>('.in__input'), 'docs/');
    type(root.querySelector<HTMLInputElement>('.search__query'), 'mergeQueue');

    await vi.waitFor(() => expect(root.querySelector('.nothing__title')?.textContent?.replace(/\s+/g, ' ')).toContain('No matches for mergeQueue in docs/'));
    expect(texts(root, '.way button')).toEqual(['Clear In', 'Turn off Aa', 'All repositories']);

    button(root, 'Turn off Aa').click();
    await vi.waitFor(() => expect(backend.searchFiles).toHaveBeenLastCalledWith(ROOT, expect.objectContaining({ caseSensitive: false, paths: ['docs/'] })));
    button(root, 'Clear In').click();
    await vi.waitFor(() => expect(backend.searchFiles).toHaveBeenLastCalledWith(ROOT, expect.objectContaining({ paths: [] })));
  });

  it('onthoudt een zoekopdracht waar je iets mee deed, en doet hem met een klik opnieuw', async () => {
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();

    expect(root.querySelector('.start')?.textContent).toContain('Searches you open a match from show up here.');
    await searchFor(root, 'Hello');
    button(root, 'Open in Blame at line 3').click();
    await vi.waitFor(() => expect(JSON.parse(localStorage.getItem('search-recent') ?? '[]')).toEqual([{ query: 'Hello', paths: '', all: false }]));

    // Het veld leeg: weer het begin, met Recent.
    button(root, 'Clear').click();
    await vi.waitFor(() => expect(texts(root, '.recent__query')).toEqual(['Hello']));
    root.querySelector<HTMLButtonElement>('.recent__item')?.click();
    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('.search__query')?.value).toBe('Hello'));
    await vi.waitFor(() => expect(root.querySelector('.match')).not.toBeNull());
  });

  it('zegt in gewone woorden dat de reguliere expressie niet klopt', async () => {
    backend.searchFiles.mockReturnValue(operation(RESULT, new AppError('invalid_regex', 'Unmatched ( or paren')));
    const root = await render();

    type(root.querySelector<HTMLInputElement>('.search__query'), '(');

    await vi.waitFor(() => expect(root.querySelector('app-error-banner')).not.toBeNull());
    expect(root.querySelector('.match')).toBeNull();
  });

  it('kan een lopende zoekopdracht annuleren, zonder fout', async () => {
    let fail: (error: AppError) => void = () => undefined;
    const result = new Promise<FileSearch>((_resolve, reject) => {
      fail = reject;
    });
    const cancel = vi.fn(() => fail(new AppError('cancelled', '')));

    backend.searchFiles.mockReturnValue({ result, cancel });
    const root = await render();

    type(root.querySelector<HTMLInputElement>('.search__query'), 'Hello');
    await vi.waitFor(() => expect(button(root, 'Cancel')).toBeTruthy());
    button(root, 'Cancel').click();

    await vi.waitFor(() => expect(cancel).toHaveBeenCalled());
    await vi.waitFor(() => expect(TestBed.inject(FileSearchStore).running()).toBe(false));
    expect(root.querySelector('app-error-banner')).toBeNull();
  });
});
