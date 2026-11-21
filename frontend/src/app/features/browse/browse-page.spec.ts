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

const FILE: FileContent = { hash: HASH, path: 'src/main.go', size: 30, text: 'package main\n\nfunc main() {}\n', binary: false, tooLarge: false };

describe('BrowsePage', () => {
  let backend: FakeBackend;
  let harness: RouterTestingHarness;

  beforeEach(async () => {
    backend = createFakeBackend();
    backend.browseTree.mockResolvedValue(ROOT);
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
    expect(root.querySelectorAll('.entry__size')[0].textContent).toContain('2');
  });

  it('opent een map en een bestand met een klik, en zet ze in de URL', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    root.querySelectorAll<HTMLButtonElement>('.entry')[0].click();
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('dir=src'));
    await vi.waitFor(() => expect(backend.browseTree).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src'));

    root.querySelectorAll<HTMLButtonElement>('.entry')[1].click();
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('path=README.md'));
    await vi.waitFor(() => expect(backend.browseFile).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'README.md'));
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
