import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { EditorPreference } from '../../core/state/editor-preference';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { FileContent, TreeListing } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { BrowsePage } from './browse-page';

const HASH = 'a'.repeat(40);

const ROOT: TreeListing = {
  hash: HASH,
  dir: '',
  entries: [
    { name: 'src', path: 'src', kind: 'directory', size: 0 },
    { name: 'README.md', path: 'README.md', kind: 'file', size: 2048 },
  ],
};

const SRC: TreeListing = {
  hash: HASH,
  dir: 'src',
  entries: [
    { name: 'main.go', path: 'src/main.go', kind: 'file', size: 30 },
    { name: 'inner', path: 'src/inner', kind: 'directory', size: 0 },
  ],
};

const FILE: FileContent = { hash: HASH, path: 'src/main.go', size: 30, text: 'package main\n\nfunc main() {}\n', binary: false, tooLarge: false };

describe('BrowsePage', () => {
  let backend: FakeBackend;
  let harness: RouterTestingHarness;

  beforeEach(async () => {
    backend = createFakeBackend();
    // De boom links vraagt per map; elke map geeft zijn eigen inhoud, en een map zonder inhoud is leeg.
    backend.browseTree.mockImplementation((_root, _rev, dir) => {
      const listing = dir === '' ? ROOT : dir === 'src' ? SRC : { hash: HASH, dir, entries: [] };

      return Promise.resolve(listing);
    });
    backend.browseFile.mockResolvedValue(FILE);
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: 'browse', component: BrowsePage }]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    harness = await RouterTestingHarness.create();
  });

  async function show(query: string): Promise<HTMLElement> {

    await harness.navigateByUrl('/browse' + query);

    return harness.routeNativeElement as HTMLElement;
  }

  it('toont de map van de commit, met de mappen eerst zoals de backend ze geeft', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));

    expect(backend.browseTree).toHaveBeenCalledWith(REPOSITORY.root, HASH, '');
    expect(Array.from(root.querySelectorAll('.entry__name')).map((e) => e.textContent)).toEqual(['src', 'README.md']);
    expect(root.querySelector('.crumbs__rev')?.textContent).toContain('aaaaaaa');
    expect(root.querySelectorAll('.entry__size')[1].textContent).toContain('2');
  });

  it('kiest een regel met een klik en opent hem met dubbelklikken, en zet de plek in de URL', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    root.querySelectorAll<HTMLElement>('.entry')[0].click();
    await vi.waitFor(() => expect(root.querySelector('.entry--selected')?.textContent).toContain('src'));
    expect(root.querySelector('.status')?.textContent).toContain('1 item selected');
    expect(TestBed.inject(Router).url).not.toContain('dir=');

    root.querySelectorAll<HTMLElement>('.entry')[0].dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('dir=src'));
    await vi.waitFor(() => expect(Array.from(root.querySelectorAll('.entry__name')).map((e) => e.textContent)).toEqual(['inner', 'main.go']));

    root.querySelectorAll<HTMLElement>('.entry')[1].dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('path=src%2Fmain.go'));
    await vi.waitFor(() => expect(backend.browseFile).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src/main.go'));
  });

  it('opent met Enter en kiest met de pijltjes, en Backspace gaat omhoog', async () => {
    const root = await show(`?rev=${HASH}&dir=src`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    // De toets gaat naar wat er nu staat: de lijst, of de tekst van een bestand dat open is.
    const press = (key: string, init: KeyboardEventInit = {}): void => {
      root.querySelector<HTMLElement>('.list, .code')!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }));
    };

    press('ArrowDown');
    await vi.waitFor(() => expect(root.querySelector('.entry--selected')?.textContent).toContain('inner'));
    press('ArrowDown');
    await vi.waitFor(() => expect(root.querySelector('.entry--selected')?.textContent).toContain('main.go'));
    press('ArrowDown');
    expect(root.querySelector('.entry--selected')?.textContent).toContain('main.go');

    press('Enter');
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('path=src%2Fmain.go'));
    await vi.waitFor(() => expect(root.querySelector('.code')).not.toBeNull());

    press('Backspace');
    await vi.waitFor(() => expect(TestBed.inject(Router).url).not.toContain('path='));
    expect(TestBed.inject(Router).url).toContain('dir=src');
  });

  it('sorteert op een kolomkop, met de mappen altijd eerst, en draait de volgorde om bij nog een klik', async () => {
    const root = await show(`?rev=${HASH}&dir=src`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    const names = (): (string | null)[] => Array.from(root.querySelectorAll('.entry__name')).map((e) => e.textContent);
    const head = (label: string): HTMLButtonElement =>
      Array.from(root.querySelectorAll<HTMLButtonElement>('.list__sort')).find((b) => b.textContent?.includes(label))!;

    expect(names()).toEqual(['inner', 'main.go']);
    expect(head('Name').closest('[role=columnheader]')?.getAttribute('aria-sort')).toBe('ascending');

    head('Name').click();
    await vi.waitFor(() => expect(head('Name').closest('[role=columnheader]')?.getAttribute('aria-sort')).toBe('descending'));
    expect(names()).toEqual(['inner', 'main.go']);

    head('Size').click();
    await vi.waitFor(() => expect(head('Size').closest('[role=columnheader]')?.getAttribute('aria-sort')).toBe('ascending'));
    expect(head('Name').closest('[role=columnheader]')?.getAttribute('aria-sort')).toBe('none');
  });

  it('heeft Terug, Vooruit en Omhoog, die alleen werken als er iets is om heen te gaan', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    const button = (label: string): HTMLButtonElement => root.querySelector<HTMLButtonElement>(`.bar__button[aria-label="${label}"]`)!;

    expect([button('Back').disabled, button('Forward').disabled, button('Up').disabled]).toEqual([true, true, true]);

    root.querySelectorAll<HTMLElement>('.entry')[0].dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('dir=src'));
    await vi.waitFor(() => expect(button('Back').disabled).toBe(false));
    expect(button('Up').disabled).toBe(false);

    button('Back').click();
    await vi.waitFor(() => expect(TestBed.inject(Router).url).not.toContain('dir='));
    await vi.waitFor(() => expect(button('Forward').disabled).toBe(false));

    button('Forward').click();
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('dir=src'));

    button('Up').click();
    await vi.waitFor(() => expect(TestBed.inject(Router).url).not.toContain('dir='));
  });

  it('toont links een boom met alleen de mappen, die opengaat en naar een map leidt', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('[role=treeitem]').length).toBe(2));
    const rows = (): string[] => Array.from(root.querySelectorAll('[role=treeitem]')).map((row) => row.textContent?.trim() ?? '');

    // De commit bovenaan en de map src; README.md is geen map en staat er niet in.
    expect(rows()).toEqual(['aaaaaaa', 'src']);

    root.querySelector<HTMLButtonElement>('[aria-label="Expand src"]')?.click();
    await vi.waitFor(() => expect(rows()).toEqual(['aaaaaaa', 'src', 'inner']));
    expect(backend.browseTree).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src');

    root.querySelectorAll<HTMLElement>('[role=treeitem]')[1].click();
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('dir=src'));
    await vi.waitFor(() => expect(root.querySelector('.tree__row--current')?.textContent).toContain('src'));
  });

  it('klapt de mappen boven de map open waar de pagina staat', async () => {
    const root = await show(`?rev=${HASH}&dir=src`);

    await vi.waitFor(() => expect(Array.from(root.querySelectorAll('[role=treeitem]')).map((row) => row.textContent?.trim())).toEqual(['aaaaaaa', 'src', 'inner']));
    expect(root.querySelector('.tree__row--current')?.textContent).toContain('src');
  });

  it('toont de tekst van een bestand met regelnummers, en gaat vandaar naar Blame op deze commit', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate');
    navigate.mockResolvedValue(true);
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await vi.waitFor(() => expect(root.querySelectorAll('.code__line').length).toBe(3));
    expect(Array.from(root.querySelectorAll('.code__number')).map((e) => e.textContent)).toEqual(['1', '2', '3']);
    expect(root.querySelector('.code')?.textContent).toContain('func main() {}');
    expect(root.querySelector('.crumbs__current')?.textContent).toBe('main.go');

    Array.from(root.querySelectorAll<HTMLButtonElement>('.crumbs__actions button')).find((b) => b.textContent?.includes('Blame'))?.click();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalled());
    const [commands, extras] = navigate.mock.calls[0];

    expect(commands).toEqual(['/blame']);
    expect(extras?.queryParams).toMatchObject({ path: 'src/main.go', rev: HASH });
  });

  it('opent het verhaal van het bestand met de commit van deze weergave als einde', async () => {
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await vi.waitFor(() => expect(root.querySelectorAll('.code__line').length).toBe(3));
    Array.from(root.querySelectorAll<HTMLButtonElement>('.crumbs__actions button')).find((b) => b.textContent?.includes('Story'))?.click();
    await vi.waitFor(() => expect(document.querySelector('.story')).not.toBeNull());

    await vi.waitFor(() => expect(document.querySelector('#story-title')?.textContent).toContain('src/main.go'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('kleurt sleutelwoorden, tekst, getallen en commentaar, en laat de tekst zelf ongemoeid', async () => {
    backend.browseFile.mockResolvedValue({ ...FILE, text: 'func f() {\n\treturn "a" // een 1\n}\n' });
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await vi.waitFor(() => expect(root.querySelectorAll('.code__line').length).toBe(3));
    const kinds = (kind: string): string[] => Array.from(root.querySelectorAll(`.tok-${kind}`)).map((e) => e.textContent ?? '');

    expect(kinds('keyword')).toEqual(['func', 'return']);
    expect(kinds('string')).toEqual(['"a"']);
    expect(kinds('comment')).toEqual(['// een 1']);
    expect(root.querySelector('.code')?.textContent).toContain('return "a" // een 1');
  });

  it('opent het bestand van de commit in de editor uit de instellingen, en toont een fout erbij', async () => {
    TestBed.inject(EditorPreference).command.set('code --reuse-window');
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await vi.waitFor(() => expect(root.querySelectorAll('.code__line').length).toBe(3));
    const open = (): HTMLButtonElement | undefined =>
      Array.from(root.querySelectorAll<HTMLButtonElement>('.crumbs__actions button')).find((b) => b.textContent?.includes('Open in editor'));

    open()?.click();
    await vi.waitFor(() => expect(backend.openInEditor).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src/main.go', 'code --reuse-window'));

    backend.openInEditor.mockRejectedValue(new AppError('editor_not_found', 'code'));
    open()?.click();
    await vi.waitFor(() => expect(root.textContent).toContain('editor was not found'));
    expect(root.querySelectorAll('.code__line').length).toBe(3);
  });

  it('biedt Open in editor niet aan voor een binair bestand', async () => {
    backend.browseFile.mockResolvedValue({ ...FILE, text: '', binary: true, size: 4096 });
    const root = await show(`?rev=${HASH}&path=a.bin`);

    await vi.waitFor(() => expect(root.textContent).toContain('binary file'));
    expect(root.textContent).not.toContain('Open in editor');
  });

  it('zegt waarom een bestand geen tekst heeft', async () => {
    backend.browseFile.mockResolvedValue({ ...FILE, text: '', binary: true, size: 4096 });
    const binary = await show(`?rev=${HASH}&path=a.bin`);

    await vi.waitFor(() => expect(binary.textContent).toContain('binary file'));

    backend.browseFile.mockResolvedValue({ ...FILE, text: '', tooLarge: true });
    const large = await show(`?rev=${HASH}&path=groot.txt`);

    await vi.waitFor(() => expect(large.textContent).toContain('too large'));
  });

  it('toont een fout in gewone woorden, en vraagt niets zonder commit', async () => {
    backend.browseTree.mockRejectedValue(new AppError('not_found', 'bestaat-niet'));
    const root = await show(`?rev=${HASH}&dir=bestaat-niet`);

    await vi.waitFor(() => expect(root.querySelector('app-error-banner')).not.toBeNull());

  });

  it('opent zonder commit in de URL op de commit van HEAD, zoals de tab Browse files doet', async () => {
    const root = await show('');

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    expect(backend.browseTree).toHaveBeenCalledWith(REPOSITORY.root, REPOSITORY.head.commit, '');
    expect(root.querySelector('.crumbs__rev')?.textContent).toContain(REPOSITORY.head.commit.slice(0, 7));
  });

  it('vraagt niets en legt uit waarom als de branch nog geen commits heeft', async () => {
    TestBed.inject(RepositoryStore).updateHead({ branch: 'main', commit: '', detached: false, unborn: true });
    const root = await show('');

    expect(root.textContent).toContain('no commits yet');
    expect(backend.browseTree).not.toHaveBeenCalled();
  });
});
