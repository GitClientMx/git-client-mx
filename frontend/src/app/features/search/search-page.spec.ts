import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { FileSearchStore } from '../../core/state/file-search-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { FileSearch } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { SearchPage } from './search-page';

const RESULT: FileSearch = {
  searched: 2,
  skipped: ['verdwenen'],
  truncated: false,
  matches: [
    { repository: REPOSITORY.root, name: 'demo', path: 'src/main.go', line: 12, text: 'func Hello() {}' },
    { repository: REPOSITORY.root, name: 'demo', path: 'README.md', line: 3, text: 'Hello world' },
    { repository: '/work/ander', name: 'ander', path: 'lib/x.go', line: 7, text: 'return Hello' },
  ],
};

describe('SearchPage', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.searchFiles.mockReturnValue(operation(RESULT));
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(SearchPage);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  async function search(root: HTMLElement, text: string): Promise<void> {

    const input = root.querySelector<HTMLInputElement>('.search__query') as HTMLInputElement;

    input.value = text;
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(root.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(false));
    root.querySelector<HTMLFormElement>('form')?.requestSubmit();
  }

  it('zoekt in de repository van de tab met wat in het formulier staat', async () => {
    const root = await render();

    expect(root.querySelector<HTMLButtonElement>('button[type="submit"]')?.disabled).toBe(true);
    root.querySelectorAll<HTMLInputElement>('.options input[type="checkbox"]')[1].click();
    await search(root, 'Hello');

    await vi.waitFor(() => expect(backend.searchFiles).toHaveBeenCalledWith(REPOSITORY.root, { query: 'Hello', regex: true, caseSensitive: false, all: false }));
  });

  it('toont de treffers per repository, met het bestand en de regel', async () => {
    const root = await render();

    await search(root, 'Hello');
    await vi.waitFor(() => expect(root.querySelectorAll('.group').length).toBe(2));

    expect(root.querySelector('.summary')?.textContent).toContain('3 matches in 3 files');
    expect(root.querySelector('.summary')?.textContent).toContain('2 repositories');
    expect(root.querySelector('.summary')?.textContent).toContain('Could not search verdwenen');
    expect(Array.from(root.querySelectorAll('.file__title')).map((e) => e.textContent?.replace(/\s+/g, ' ').trim())).toEqual(['src/main.go1', 'README.md1', 'lib/x.go1']);
    expect(Array.from(root.querySelectorAll('.match__line')).map((e) => e.textContent)).toEqual(['12', '3', '7']);
    expect(Array.from(root.querySelectorAll('.match__hit')).map((e) => e.textContent)).toEqual(['Hello', 'Hello', 'Hello']);
    expect(root.querySelectorAll('.group')[1].textContent).toContain('ander');
  });

  it('opent een treffer in Blame op die regel, en opent eerst de repository als die niet de tab is', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const root = await render();

    await search(root, 'Hello');
    await vi.waitFor(() => expect(root.querySelectorAll('.match').length).toBe(3));

    root.querySelectorAll<HTMLButtonElement>('.match')[0].click();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/blame'], { queryParams: { path: 'src/main.go', line: '12', lines: null, fn: null, before: null } }));
    expect(backend.openRepository).toHaveBeenCalledTimes(1);

    root.querySelectorAll<HTMLButtonElement>('.match')[2].click();
    await vi.waitFor(() => expect(backend.openRepository).toHaveBeenCalledWith('/work/ander'));
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/blame'], { queryParams: { path: 'lib/x.go', line: '7', lines: null, fn: null, before: null } }));
  });

  it('zegt in gewone woorden dat de reguliere expressie niet klopt', async () => {
    backend.searchFiles.mockReturnValue(operation(RESULT, new AppError('invalid_regex', 'Unmatched ( or paren')));
    const root = await render();

    await search(root, '(');

    await vi.waitFor(() => expect(root.querySelector('app-error-banner')).not.toBeNull());
    expect(root.querySelector('.group')).toBeNull();
  });

  it('kan een lopende zoekopdracht annuleren, zonder fout', async () => {
    let fail: (error: AppError) => void = () => undefined;
    const result = new Promise<FileSearch>((_resolve, reject) => {
      fail = reject;
    });
    const cancel = vi.fn(() => fail(new AppError('cancelled', '')));

    backend.searchFiles.mockReturnValue({ result, cancel });
    const root = await render();

    await search(root, 'Hello');
    await vi.waitFor(() => expect(root.textContent).toContain('Searching…'));
    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Cancel')?.click();

    await vi.waitFor(() => expect(cancel).toHaveBeenCalled());
    await vi.waitFor(() => expect(TestBed.inject(FileSearchStore).running()).toBe(false));
    expect(root.querySelector('app-error-banner')).toBeNull();
  });
});
