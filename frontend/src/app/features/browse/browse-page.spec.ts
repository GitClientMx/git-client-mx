import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { ChangesStore } from '../../core/state/changes-store';
import { EditorPreference } from '../../core/state/editor-preference';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { BrowseInfo, FileContent, ImageContent, RiskLevel, TreeListing } from '../../core/wails/backend';
import { CodeViewer } from '../../shared/code-viewer/code-viewer';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { hotspot, hotspotReport } from '../../testing/fake-hotspots';
import { createFakeMonaco, FakeMonaco, provideFakeMonaco } from '../../testing/fake-monaco';
import { menuItem } from '../../testing/worktrees-page';
import { lastErrorText, lastSuccessText } from '../../testing/toasts';
import { BrowsePage } from './browse-page';
import { Commands } from '../palette/commands';
import { SAVE_DELAY } from './file-drafts';

const HASH = 'a'.repeat(40);
const OTHER = 'C:\\projects\\ander';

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
  let monaco: FakeMonaco;

  beforeEach(async () => {
    backend = createFakeBackend();
    monaco = createFakeMonaco();
    // De boom links vraagt per map; elke map geeft zijn eigen inhoud, en een map zonder inhoud is leeg.
    backend.browseTree.mockImplementation((_root, _rev, dir) => {
      const listing = dir === '' ? ROOT : dir === 'src' ? SRC : { hash: HASH, dir, entries: [] };

      return Promise.resolve(listing);
    });
    backend.browseFile.mockResolvedValue(FILE);
    // Standaard niet te bewerken: dan staat de tekst van de commit er, alleen-lezen.
    backend.workingFile.mockRejectedValue(new AppError('not_found', FILE.path));
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: 'browse', component: BrowsePage }]), provideFakeBackend(backend), provideFakeMonaco(monaco)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    harness = await RouterTestingHarness.create();
  });

  async function show(query: string): Promise<HTMLElement> {

    await harness.navigateByUrl('/browse' + query);

    return harness.routeNativeElement as HTMLElement;
  }

  /** De inputs van de weergave van het bestand. */
  function viewer(): CodeViewer {

    return harness.fixture.debugElement.query(By.directive(CodeViewer)).componentInstance as CodeViewer;
  }

  /** Wacht tot de tekst van een bestand in de editor staat. */
  async function opened(text = FILE.text): Promise<void> {

    await vi.waitFor(() => expect(monaco.editors.at(-1)?.model?.value).toBe(text));
  }

  /** Een knop in het dossier rechts, op zijn tekst. */
  function dossierButton(root: HTMLElement, label: string): HTMLButtonElement | undefined {

    return Array.from(root.querySelectorAll<HTMLButtonElement>('app-browse-dossier .dossier__actions button')).find((b) => b.textContent?.trim() === label);
  }

  /** Het bestand op de nieuwste commit, zoals het in de werkmap staat. */
  function editable(): void {

    backend.browseInfo.mockResolvedValue({ latest: true, branch: 'main', behind: 0, commit: { hash: HASH, subject: 's', when: new Date() }, commits: [], total: 0, since: 0, added: 0, deleted: 0 });
    // Zoals Go: wat opgeslagen is, staat daarna op schijf, met de versie die saveFile teruggaf.
    let disk = { path: FILE.path, text: 'op schijf\n', version: 'v1', binary: false, tooLarge: false };

    backend.workingFile.mockImplementation(() => Promise.resolve(disk));
    backend.saveFile.mockImplementation((_root, path, text) => {
      disk = { ...disk, path, text, version: 'v2' };

      return Promise.resolve({ path, text: '', version: 'v2', binary: false, tooLarge: false });
    });
  }

  /** De balk boven de editor als opslaan niet lukte, en anders de stand voor een schermlezer. */
  function editbar(root: HTMLElement): string {

    return root.querySelector('.editbar, .save-status')?.textContent ?? '';
  }

  /** Kiest boven het bestand hoe het in beeld staat: Image of Preview, of Source. */
  async function chooseView(root: HTMLElement, label: string): Promise<void> {

    await vi.waitFor(() => expect(root.querySelector('.view-switch')).not.toBeNull());
    Array.from(root.querySelectorAll<HTMLButtonElement>('.view-switch button')).find((b) => b.textContent?.trim() === label)!.click();
  }

  it('bewerkt het bestand uit de werkmap op de nieuwste commit, en slaat vanzelf op', async () => {
    editable();
    const root = await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await opened('op schijf\n');
    await vi.waitFor(() => expect(monaco.editors.at(-1)?.options['readOnly']).toBe(false));
    await vi.waitFor(() => expect(backend.watchFile).toHaveBeenCalledWith(REPOSITORY.root, 'src/main.go'));

    const model = monaco.editors.at(-1)!.model!;

    model.type('nieuw\n');
    await vi.waitFor(() => expect(editbar(root)).toContain('Saving'));
    // Backspace is hier om te typen, niet om een map omhoog te gaan.
    root.querySelector('.fake-monaco')!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Backspace', bubbles: true, cancelable: true }));
    expect(backend.saveFile).not.toHaveBeenCalled();

    await vi.waitFor(() => expect(backend.saveFile).toHaveBeenCalledWith(REPOSITORY.root, 'src/main.go', 'nieuw\n', 'v1'), { timeout: 3000 });
    await vi.waitFor(() => expect(editbar(root)).toBe('Saved'));
    // Hetzelfde model: de cursor en Ctrl+Z blijven.
    expect(monaco.editors.at(-1)?.model).toBe(model);
    expect(TestBed.inject(Router).url).toContain('path=');
  });

  it('slaat meteen op met Ctrl+S en als je wegklikt', async () => {
    editable();
    const root = await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await opened('op schijf\n');
    monaco.editors.at(-1)!.model!.type('een\n');
    root.querySelector('.fake-monaco')!.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true, cancelable: true }));
    expect(backend.saveFile).toHaveBeenCalledWith(REPOSITORY.root, 'src/main.go', 'een\n', 'v1');
    await vi.waitFor(() => expect(editbar(root)).toBe('Saved'));

    monaco.editors.at(-1)!.model!.type('twee\n');
    await show(`?rev=${HASH}&dir=src`);
    await vi.waitFor(() => expect(backend.saveFile).toHaveBeenCalledWith(REPOSITORY.root, 'src/main.go', 'twee\n', 'v2'));
    await vi.waitFor(() => expect(backend.unwatchFile).toHaveBeenCalledWith(REPOSITORY.root, 'src/main.go'));
  });

  it('toont wat anderen aan het open bestand veranderen', async () => {
    editable();
    await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await opened('op schijf\n');
    await vi.waitFor(() => expect(backend.watchFile).toHaveBeenCalled());
    backend.workingFile.mockResolvedValue({ path: FILE.path, text: 'van elders\n', version: 'v9', binary: false, tooLarge: false });
    backend.emitFileChanged(REPOSITORY.root, 'src/main.go');

    await opened('van elders\n');
    expect(backend.saveFile).not.toHaveBeenCalled();
  });

  it('overschrijft niet wat op schijf intussen anders is, en biedt opnieuw laden aan', async () => {
    editable();
    backend.saveFile.mockRejectedValue(new AppError('stale_file', FILE.path));
    const root = await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await opened('op schijf\n');
    monaco.editors.at(-1)!.model!.type('eigen werk\n');
    backend.workingFile.mockResolvedValue({ path: FILE.path, text: 'van elders\n', version: 'v2', binary: false, tooLarge: false });
    await vi.waitFor(() => expect(editbar(root)).toContain('Not saved'), { timeout: 3000 });
    // De eigen tekst blijft staan tot de gebruiker kiest.
    await opened('eigen werk\n');
    root.querySelector<HTMLButtonElement>('.editbar button')!.click();

    await opened('van elders\n');
    expect(backend.saveFile).toHaveBeenCalledTimes(1);
  });

  it('toont de map van de commit, met de mappen eerst zoals de backend ze geeft', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));

    expect(backend.browseTree).toHaveBeenCalledWith(REPOSITORY.root, HASH, '');
    expect(Array.from(root.querySelectorAll('.entry__name')).map((e) => e.textContent)).toEqual(['src', 'README.md']);
    expect(root.querySelector('.head__hash')?.textContent).toContain('aaaaaaa');
    expect(root.querySelectorAll('.entry__size')[1].textContent).toContain('2');
  });

  it('kiest een regel met een klik en opent hem met dubbelklikken, en zet de plek in de URL', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    root.querySelectorAll<HTMLElement>('.entry')[0].click();
    await vi.waitFor(() => expect(root.querySelector('.entry--selected')?.textContent).toContain('src'));
    // Rechts staat wat gekozen is, als dossier.
    await vi.waitFor(() => expect(root.querySelector('.dossier__title')?.textContent).toBe('src'));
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
      root.querySelector<HTMLElement>('.list, .fake-monaco')!.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init }));
    };

    press('ArrowDown');
    await vi.waitFor(() => expect(root.querySelector('.entry--selected')?.textContent).toContain('inner'));
    press('ArrowDown');
    await vi.waitFor(() => expect(root.querySelector('.entry--selected')?.textContent).toContain('main.go'));
    press('ArrowDown');
    expect(root.querySelector('.entry--selected')?.textContent).toContain('main.go');

    press('Enter');
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('path=src%2Fmain.go'));
    await opened();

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

  it('toont links een boom met mappen en bestanden, die opengaat en naar een map leidt', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('[role=treeitem]').length).toBe(3));
    const rows = (): string[] => Array.from(root.querySelectorAll('[role=treeitem]')).map((row) => row.textContent?.trim() ?? '');

    // De repository bovenaan, dan de map src en het bestand.
    expect(rows()).toEqual(['demo', 'src', 'README.md']);

    root.querySelector<HTMLButtonElement>('[aria-label="Expand src"]')?.click();
    await vi.waitFor(() => expect(rows()).toEqual(['demo', 'src', 'inner', 'main.go', 'README.md']));
    expect(backend.browseTree).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src');

    root.querySelectorAll<HTMLElement>('[role=treeitem]')[1].click();
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('dir=src'));
    await vi.waitFor(() => expect(root.querySelector('.tree__row--current')?.textContent).toContain('src'));
  });

  it('klapt de mappen boven de map open waar de pagina staat', async () => {
    const root = await show(`?rev=${HASH}&dir=src`);

    await vi.waitFor(() => expect(Array.from(root.querySelectorAll('[role=treeitem]')).map((row) => row.textContent?.trim())).toEqual(['demo', 'src', 'inner', 'main.go', 'README.md']));
    expect(root.querySelector('.tree__row--current')?.textContent).toContain('src');
  });

  /** Een regel van de boom links, op zijn naam. */
  function treeRow(root: HTMLElement, name: string): HTMLElement | undefined {

    return Array.from(root.querySelectorAll<HTMLElement>('[role=treeitem]')).find((row) => row.textContent?.trim() === name);
  }

  it('opent een bestand met een klik in de boom, en zet het in de URL', async () => {
    const root = await show(`?rev=${HASH}&dir=src`);

    await vi.waitFor(() => expect(treeRow(root, 'main.go')).toBeDefined());
    treeRow(root, 'main.go')!.click();

    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('path=src%2Fmain.go'));
    expect(TestBed.inject(Router).url).not.toContain('dir=');
    await opened();
    await vi.waitFor(() => expect(treeRow(root, 'main.go')?.getAttribute('aria-selected')).toBe('true'));
    expect(treeRow(root, 'src')?.getAttribute('aria-selected')).toBe('false');
  });

  it('klapt de boom open tot het bestand uit de URL', async () => {
    const root = await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await vi.waitFor(() => expect(treeRow(root, 'main.go')?.getAttribute('aria-selected')).toBe('true'));
    expect(treeRow(root, 'src')?.getAttribute('aria-expanded')).toBe('true');
  });

  it('slaat op wat getypt is als je in de boom een ander bestand kiest', async () => {
    editable();
    const root = await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await opened('op schijf\n');
    await vi.waitFor(() => expect(treeRow(root, 'README.md')).toBeDefined());
    monaco.editors.at(-1)!.model!.type('getypt\n');
    backend.browseFile.mockResolvedValue({ ...FILE, path: 'README.md', text: '# Demo\n' });
    backend.workingFile.mockResolvedValue({ path: 'README.md', text: '# Demo\n', version: 'r1', binary: false, tooLarge: false });
    treeRow(root, 'README.md')!.click();

    // Korter dan de pauze na het typen: het is het wisselen dat opslaat.
    await vi.waitFor(() => expect(backend.saveFile).toHaveBeenCalledWith(REPOSITORY.root, 'src/main.go', 'getypt\n', 'v1'), { timeout: SAVE_DELAY / 2 });
    await chooseView(root, 'Source');
    await opened('# Demo\n');
    expect(backend.saveFile).toHaveBeenCalledTimes(1);
  });

  it('geeft de tekst en het pad van een bestand aan de editor, en gaat vandaar naar Blame op deze commit', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate');
    navigate.mockResolvedValue(true);
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await opened();
    expect([viewer().text(), viewer().path(), viewer().found().size]).toEqual([FILE.text, 'src/main.go', 0]);
    expect(root.textContent).toContain('3 lines');
    expect(root.querySelector('.crumbs__current')?.textContent).toBe('main.go');

    dossierButton(root, 'Blame')?.click();
    await vi.waitFor(() => expect(navigate.mock.calls.some(([commands]) => commands[0] === '/blame')).toBe(true));
    const [commands, extras] = navigate.mock.calls.find(([target]) => target[0] === '/blame')!;

    expect(commands).toEqual(['/blame']);
    expect(extras?.queryParams).toMatchObject({ path: 'src/main.go', rev: HASH });
  });

  it('opent het verhaal van het bestand met de commit van deze weergave als einde', async () => {
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await opened();
    root.querySelector<HTMLButtonElement>('.dossier__more')?.click();
    (await menuItem('Story')).click();
    await vi.waitFor(() => expect(document.querySelector('.story')).not.toBeNull());

    await vi.waitFor(() => expect(document.querySelector('#story-title')?.textContent).toContain('src/main.go'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('gaat met Backspace en Alt+pijl vanuit het bestand terug en omhoog, ook al houdt de editor de toets voor zich', async () => {
    const root = await show(`?rev=${HASH}&dir=src`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    root.querySelectorAll<HTMLElement>('.entry')[1].dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await opened();
    const inside = root.querySelector<HTMLElement>('.fake-monaco')!;
    // Zoals Monaco: een toets die hij kent, borrelt niet verder.
    inside.addEventListener('keydown', (event) => event.stopPropagation());
    const press = (key: string, init: KeyboardEventInit = {}): KeyboardEvent => {

      const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init });

      inside.dispatchEvent(event);

      return event;
    };

    // De pijltjes zonder Alt zijn van de editor.
    expect(press('ArrowDown').defaultPrevented).toBe(false);

    expect(press('ArrowLeft', { altKey: true }).defaultPrevented).toBe(true);
    await vi.waitFor(() => expect(TestBed.inject(Router).url).not.toContain('path='));
    expect(TestBed.inject(Router).url).toContain('dir=src');
  });

  it('opent het bestand van de commit in de editor uit de instellingen, en toont een fout erbij', async () => {
    TestBed.inject(EditorPreference).command.set('code --reuse-window');
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await opened();
    const open = (): HTMLButtonElement | undefined => dossierButton(root, 'Open in editor');

    open()?.click();
    await vi.waitFor(() => expect(backend.openInEditor).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src/main.go', 'code --reuse-window'));

    backend.openInEditor.mockRejectedValue(new AppError('editor_not_found', 'code'));
    open()?.click();
    await vi.waitFor(() => expect(lastErrorText()).toContain('editor was not found'));
    expect(root.querySelector('app-code-viewer')).not.toBeNull();
  });

  it('biedt Open in editor niet aan voor een binair bestand', async () => {
    backend.browseFile.mockResolvedValue({ ...FILE, text: '', binary: true, size: 4096 });
    const root = await show(`?rev=${HASH}&path=a.bin`);

    await vi.waitFor(() => expect(root.textContent).toContain('binary file'));
    // De backend geeft het pad van FILE terug; rechts staat dat bestand.
    await vi.waitFor(() => expect(root.querySelector('.dossier__title')?.textContent).toBe('main.go'));
    expect(root.textContent).not.toContain('Open in editor');
  });

  it('zegt waarom een bestand geen tekst heeft', async () => {
    backend.browseFile.mockResolvedValue({ ...FILE, text: '', binary: true, size: 4096 });
    const binary = await show(`?rev=${HASH}&path=a.bin`);

    await vi.waitFor(() => expect(binary.textContent).toContain('binary file'));
    expect(binary.querySelector('app-code-viewer')).toBeNull();

    backend.browseFile.mockResolvedValue({ ...FILE, text: '', tooLarge: true });
    const large = await show(`?rev=${HASH}&path=groot.txt`);

    await vi.waitFor(() => expect(large.textContent).toContain('too large'));
    expect(large.querySelector('app-code-viewer')).toBeNull();
    expect(monaco.editors).toHaveLength(0);
  });

  it('geeft een sneltoets van de app vanuit het bestand aan de app, en de rest aan de editor', async () => {
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await opened();
    const handle = vi.spyOn(TestBed.inject(Commands), 'handleKey').mockImplementation((event) => event.key === 'k');
    const inside = root.querySelector<HTMLElement>('.fake-monaco')!;
    const reached: string[] = [];

    inside.addEventListener('keydown', (event) => reached.push(event.key));

    for (const key of ['k', 'c']) {
      inside.dispatchEvent(new KeyboardEvent('keydown', { key, ctrlKey: true, bubbles: true, cancelable: true }));
    }

    expect(handle).toHaveBeenCalledTimes(2);
    expect(reached).toEqual(['c']);
  });

  it('houdt bij een ander bestand dezelfde editor', async () => {
    await show(`?rev=${HASH}&path=src/main.go`);
    await opened();

    backend.browseFile.mockResolvedValue({ ...FILE, path: 'notes.txt', text: '# Demo\n' });
    await show(`?rev=${HASH}&path=notes.txt`);
    await opened('# Demo\n');

    expect(monaco.editors).toHaveLength(1);
    expect(viewer().path()).toBe('notes.txt');
  });

  it('toont een fout in gewone woorden, en vraagt niets zonder commit', async () => {
    backend.browseTree.mockRejectedValue(new AppError('not_found', 'bestaat-niet'));
    const root = await show(`?rev=${HASH}&dir=bestaat-niet`);

    await vi.waitFor(() => expect(root.querySelector('app-error-banner')).not.toBeNull());

  });

  it('laat een bestand dat te laat mislukt liggen als er intussen een ander gevraagd is', async () => {
    let fail: (error: unknown) => void = () => undefined;
    let answer: (file: FileContent) => void = () => undefined;

    backend.browseFile.mockImplementation((_root, _rev, path) =>
      path === 'traag.go'
        ? new Promise<FileContent>((_resolve, reject) => (fail = reject))
        : new Promise<FileContent>((resolve) => (answer = resolve)),
    );
    await show(`?rev=${HASH}&path=traag.go`);
    await vi.waitFor(() => expect(backend.browseFile).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'traag.go'));

    const root = await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await vi.waitFor(() => expect(backend.browseFile).toHaveBeenCalledWith(REPOSITORY.root, HASH, FILE.path));
    // Het vorige bestand faalt terwijl het nieuwe nog laadt: dat zegt niets over wat er nu gevraagd is.
    fail(new AppError('not_found', 'traag.go'));
    await harness.fixture.whenStable();
    expect(root.querySelector('app-error-banner')).toBeNull();

    answer(FILE);
    await opened();
  });

  it('opent zonder commit in de URL op de commit van HEAD, zoals de tab Browse files doet', async () => {
    const root = await show('');

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    expect(backend.browseTree).toHaveBeenCalledWith(REPOSITORY.root, REPOSITORY.head.commit, '');
    expect(root.querySelector('.head__hash')?.textContent).toContain(REPOSITORY.head.commit.slice(0, 7));
  });

  it('vraagt niets en legt uit waarom als de branch nog geen commits heeft', async () => {
    TestBed.inject(RepositoryStore).updateHead(TestBed.inject(RepositoryStore).repository()!.root, { branch: 'main', commit: '', detached: false, unborn: true });
    const root = await show('');

    expect(root.textContent).toContain('no commits yet');
    expect(backend.browseTree).not.toHaveBeenCalled();
  });

  it('zegt in de kop welke commit het is, en gaat van een oudere terug naar de nieuwste', async () => {
    backend.browseInfo.mockResolvedValue({
      latest: false,
      branch: 'main',
      behind: 31,
      commit: { hash: HASH, subject: 'Sync: retry a fetch', when: new Date('2026-11-21T10:00:00Z') },
      commits: [],
      total: 0,
      since: 0,
      added: 0,
      deleted: 0,
    });
    const root = await show(`?rev=${HASH}&dir=src`);

    await vi.waitFor(() => expect(root.querySelector('.head__summary')?.textContent).toContain('31 commits behind'));
    expect(root.querySelector('.head')?.classList).toContain('head--old');
    expect(root.querySelector('.head__summary')?.textContent).toContain('“Sync: retry a fetch”');
    expect(backend.browseInfo).toHaveBeenCalledWith(REPOSITORY.root, HASH, '');

    Array.from(root.querySelectorAll<HTMLButtonElement>('.head button')).find((b) => b.textContent?.trim() === 'Back to the latest')?.click();
    await vi.waitFor(() => expect(TestBed.inject(Router).url).not.toContain('rev='));
    expect(TestBed.inject(Router).url).toContain('dir=src');
  });

  it('filtert de map op naam, en vindt regels in een bestand', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    const filter = root.querySelector<HTMLInputElement>('input[aria-label="Filter this folder"]')!;

    filter.value = 'read';
    filter.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(Array.from(root.querySelectorAll('.entry__name')).map((e) => e.textContent)).toEqual(['README.md']));

    const file = await show(`?rev=${HASH}&path=src/main.go`);

    await opened();
    const find = file.querySelector<HTMLInputElement>('input[aria-label="Find in this file"]')!;

    find.value = 'MAIN';
    find.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect([...viewer().found()]).toEqual([0, 2]));
    expect(monaco.editors.at(-1)?.decorations.map((decoration) => decoration.range.startLineNumber)).toEqual([1, 3]);
    expect(file.querySelector('.search__count')?.textContent).toContain('2 lines');
  });

  it('zet een hotspot als chip in de lijst, en de heetste bestanden bij de map', async () => {
    backend.hotspots.mockImplementation(() =>
      operation(
        hotspotReport({
          files: [
            hotspot({ path: 'README.md', risk: RiskLevel.RiskHigh, reasons: ['changed in 30 commits'] }),
            hotspot({ path: 'src/main.go', risk: RiskLevel.RiskMedium, reasons: ['changed in 10 commits'] }),
          ],
        }),
      ),
    );
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelector('.heat')?.textContent).toBe('Hot'));
    expect(root.querySelector('.heat')?.getAttribute('title')).toBe('changed in 30 commits');
    // Niets gekozen: rechts staat de repository, met de heetste bestanden erin.
    await vi.waitFor(() => expect(Array.from(root.querySelectorAll('.hot__path')).map((e) => e.textContent)).toEqual(['README.md', 'src/main.go']));
    expect(root.querySelector('.dossier__sub')?.textContent).toContain('1 folder, 1 file');
  });

  it('zegt bij een bestand wat er sindsdien veranderde, en toont de laatste commits', async () => {
    backend.browseInfo.mockImplementation((_root, _rev, item) =>
      Promise.resolve({
        latest: false,
        branch: 'main',
        behind: 5,
        commit: { hash: HASH, subject: 'Oud', when: new Date('2026-11-20T10:00:00Z') },
        commits: item === '' ? [] : [{ hash: 'b'.repeat(40), subject: 'Main toegevoegd', when: new Date('2026-11-19T10:00:00Z') }],
        total: item === '' ? 0 : 4,
        since: item === '' ? 0 : 2,
        added: 7,
        deleted: 3,
      }),
    );
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await vi.waitFor(() => expect(root.querySelector('.card--since')?.textContent).toContain('2 commits changed this'));
    expect(backend.browseInfo).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src/main.go');
    expect(root.querySelector('.dossier__sub')?.textContent).toContain('changed 2 times since this commit');
    expect(root.querySelector('.commit__subject')?.textContent).toBe('Main toegevoegd');
    expect(root.textContent).toContain('All 4 commits in History');

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate');

    navigate.mockResolvedValue(true);
    dossierButton(root, 'Changes since then')?.click();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/compare'], { queryParams: { a: HASH, b: 'main', diff: 'direct' } }));
  });

  it('zet een versie terug na een vraag, en slaat een kopie op', async () => {
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await vi.waitFor(() => expect(root.querySelector('.dossier__title')?.textContent).toBe('main.go'));
    root.querySelector<HTMLButtonElement>('.dossier__more')?.click();
    (await menuItem('Restore this version…')).click();
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')?.textContent).toContain('Restore this version?'));
    Array.from(document.querySelectorAll<HTMLButtonElement>('.confirm button')).find((b) => b.textContent?.trim() === 'Restore')?.click();
    await vi.waitFor(() => expect(backend.restoreFile).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src/main.go'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Restored main.go from aaaaaaa'));

    backend.chooseSaveFile.mockResolvedValue('C:\\tmp\\main.go');
    root.querySelector<HTMLButtonElement>('.dossier__more')?.click();
    (await menuItem('Save a copy…')).click();
    await vi.waitFor(() => expect(backend.saveFileCopy).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src/main.go', 'C:\\tmp\\main.go'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Saved a copy of main.go'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('kopieert de link naar deze versie, en zegt het als de forge onbekend is', async () => {
    const root = await show(`?rev=${HASH}&path=src/main.go`);

    await vi.waitFor(() => expect(root.querySelector('.dossier__title')?.textContent).toBe('main.go'));
    root.querySelector<HTMLButtonElement>('.dossier__more')?.click();
    (await menuItem('Copy link to this version')).click();
    await vi.waitFor(() => expect(backend.fileUrl).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'src/main.go', false));
    await vi.waitFor(() => expect(lastErrorText()).toContain('no link'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  /** Een afbeelding zoals de backend haar geeft. */
  function picture(data = 'cGxhYXRqZQ==', extra: Partial<ImageContent> = {}): ImageContent {

    return { dataUrl: `data:image/png;base64,${data}`, mime: 'image/png', size: 136_192, tooLarge: false, lfsMissing: false, ...extra };
  }

  /** Het open bestand is `path`; zonder tekst is het binair. */
  function opening(path: string, text = ''): void {

    backend.browseFile.mockResolvedValue({ hash: HASH, path, size: 136_192, text, binary: text === '', tooLarge: false });
  }

  /** Zoals de browser na het laden: de afmetingen staan in het element. */
  function loaded(img: HTMLImageElement, width: number, height: number): void {

    Object.defineProperties(img, { naturalWidth: { value: width, configurable: true }, naturalHeight: { value: height, configurable: true } });
    img.dispatchEvent(new Event('load'));
  }

  /** Een oudere commit: wat er getoond wordt, komt uit die commit en niet uit de werkmap. */
  function older(): void {

    backend.browseInfo.mockResolvedValue({ latest: false, branch: 'main', behind: 2, commit: { hash: HASH, subject: 's', when: new Date() }, commits: [], total: 0, since: 0, added: 0, deleted: 0 });
  }

  const shownImage = (root: HTMLElement): HTMLImageElement | null => root.querySelector<HTMLImageElement>('app-browse-image img');

  /** Opent het contextmenu van een regel in de lijst. */
  function contextMenu(root: HTMLElement, name: string): void {

    const row = Array.from(root.querySelectorAll<HTMLElement>('.entry')).find((entry) => entry.querySelector('.entry__name')?.textContent === name);

    row?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
  }

  function latest(): void {

    backend.browseInfo.mockResolvedValue({ latest: true, branch: 'main', behind: 0, commit: { hash: HASH, subject: 's', when: new Date() }, commits: [], total: 0, since: 0, added: 0, deleted: 0 });
  }

  it('opent vanuit het contextmenu een terminal in de app, een terminalvenster en Verkenner op de plek van de regel', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));

    contextMenu(root, 'src');
    (await menuItem('Open terminal here')).click();
    await vi.waitFor(() => expect(backend.openTerminalInApp).toHaveBeenCalledWith(REPOSITORY.root, 'src'));

    contextMenu(root, 'README.md');
    (await menuItem('Open terminal window here')).click();
    await vi.waitFor(() => expect(backend.openTerminalWindow).toHaveBeenCalledWith(REPOSITORY.root, 'README.md'));

    contextMenu(root, 'src');
    (await menuItem('Show in Explorer')).click();
    await vi.waitFor(() => expect(backend.showInExplorer).toHaveBeenCalledWith(REPOSITORY.root, 'src'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('meldt een fout als Verkenner niet opent', async () => {
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    backend.showInExplorer.mockRejectedValue(new AppError('unsupported', 'only possible in the desktop app'));
    contextMenu(root, 'src');
    (await menuItem('Show in Explorer')).click();
    await vi.waitFor(() => expect(lastErrorText()).not.toBe(''));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('zet een bestand in de prullenbak na een vraag, en zegt dat Changes het toont', async () => {
    latest();
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));

    contextMenu(root, 'README.md');
    (await menuItem('Delete…')).click();
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')?.textContent).toContain('Delete file'));
    Array.from(document.querySelectorAll<HTMLButtonElement>('.confirm button')).find((b) => b.textContent?.trim() === 'Delete')?.click();
    await vi.waitFor(() => expect(backend.deleteWorkingPath).toHaveBeenCalledWith(REPOSITORY.root, 'README.md'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Moved README.md to the trash'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('verwijdert niets als je de vraag annuleert', async () => {
    latest();
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    contextMenu(root, 'README.md');
    (await menuItem('Delete…')).click();
    const cancel = await vi.waitFor(() => {
      const found = Array.from(document.querySelectorAll<HTMLButtonElement>('.confirm button')).find((b) => b.textContent?.trim() === 'Cancel');
      expect(found).toBeDefined();

      return found as HTMLButtonElement;
    });
    cancel.click();
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')).toBeNull());

    expect(backend.deleteWorkingPath).not.toHaveBeenCalled();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('gaat eerst uit een map weg die verwijderd wordt, zodat opslaan het bestand niet terugschrijft', async () => {
    latest();
    const root = await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await vi.waitFor(() => expect(root.querySelector('.dossier__title')?.textContent).toBe('main.go'));
    const tree = root.querySelector('app-browse-tree') as HTMLElement;

    await vi.waitFor(() => expect(Array.from(tree.querySelectorAll('.tree__name')).some((name) => name.textContent === 'src')).toBe(true));
    Array.from(tree.querySelectorAll<HTMLElement>('.tree__row'))
      .find((row) => row.querySelector('.tree__name')?.textContent === 'src')
      ?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
    (await menuItem('Delete…')).click();
    await vi.waitFor(() => expect(document.querySelector('#confirm-title')?.textContent).toContain('Delete folder'));
    Array.from(document.querySelectorAll<HTMLButtonElement>('.confirm button')).find((b) => b.textContent?.trim() === 'Delete')?.click();

    await vi.waitFor(() => expect(backend.deleteWorkingPath).toHaveBeenCalledWith(REPOSITORY.root, 'src'));
    expect(TestBed.inject(Router).url).not.toContain('path=');
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('biedt verwijderen niet aan op een oudere commit en niet voor de root van de boom', async () => {
    backend.browseInfo.mockResolvedValue({ latest: false, branch: 'main', behind: 2, commit: { hash: HASH, subject: 's', when: new Date() }, commits: [], total: 0, since: 0, added: 0, deleted: 0 });
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    await vi.waitFor(() => expect(root.querySelector('.head__summary')?.textContent).toContain('As they were in'));

    contextMenu(root, 'README.md');
    expect((await menuItem('Delete…')).disabled).toBe(true);
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));

    latest();
    await show(`?rev=${HASH}&dir=src`);
    const tree = root.querySelector('app-browse-tree') as HTMLElement;

    tree.querySelector<HTMLElement>('.tree__row')?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
    expect((await menuItem('Delete…')).disabled).toBe(true);
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('maakt een nieuw bestand via het contextmenu, in de map van de regel', async () => {
    latest();
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));

    contextMenu(root, 'src');
    (await menuItem('New file…')).click();
    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());
    const input = document.querySelector<HTMLInputElement>('#prompt-input');

    if (input !== null) {
      input.value = 'nieuw.txt';
      input.dispatchEvent(new Event('input'));
    }

    await vi.waitFor(() => {
      const create = Array.from(document.querySelectorAll<HTMLButtonElement>('.prompt button')).find((b) => b.textContent?.trim() === 'Create');
      expect(create?.disabled).toBe(false);

      return create as HTMLButtonElement;
    }).then((create) => create.click());
    await vi.waitFor(() => expect(backend.createFile).toHaveBeenCalledWith(REPOSITORY.root, 'src', 'nieuw.txt'));
    await vi.waitFor(() => expect(lastSuccessText()).toContain('Created nieuw.txt'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));

    // Bij een bestand in de map ervan, niet in de root.
    contextMenu(root, 'README.md');
    (await menuItem('New file…')).click();
    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).not.toBeNull());
    const sibling = document.querySelector<HTMLInputElement>('#prompt-input');

    if (sibling !== null) {
      sibling.value = 'notes.txt';
      sibling.dispatchEvent(new Event('input'));
    }

    await vi.waitFor(() => {
      const create = Array.from(document.querySelectorAll<HTMLButtonElement>('.prompt button')).find((b) => b.textContent?.trim() === 'Create');
      expect(create?.disabled).toBe(false);

      return create as HTMLButtonElement;
    }).then((create) => create.click());
    await vi.waitFor(() => expect(backend.createFile).toHaveBeenCalledWith(REPOSITORY.root, '', 'notes.txt'));
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('maakt niets als je de naam annuleert', async () => {
    latest();
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));

    contextMenu(root, 'src');
    (await menuItem('New file…')).click();
    const cancel = await vi.waitFor(() => {
      const found = Array.from(document.querySelectorAll<HTMLButtonElement>('.prompt button')).find((b) => b.textContent?.trim() === 'Cancel');
      expect(found).toBeDefined();

      return found as HTMLButtonElement;
    });
    cancel.click();
    await vi.waitFor(() => expect(document.querySelector('#prompt-input')).toBeNull());
    expect(backend.createFile).not.toHaveBeenCalled();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('biedt New file niet aan op een oudere commit', async () => {
    backend.browseInfo.mockResolvedValue({ latest: false, branch: 'main', behind: 2, commit: { hash: HASH, subject: 's', when: new Date() }, commits: [], total: 0, since: 0, added: 0, deleted: 0 });
    const root = await show(`?rev=${HASH}`);

    await vi.waitFor(() => expect(root.querySelectorAll('.entry').length).toBe(2));
    await vi.waitFor(() => expect(root.querySelector('.head__summary')?.textContent).toContain('As they were in'));

    contextMenu(root, 'src');
    expect((await menuItem('New file…')).disabled).toBe(true);
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  it('toont een png als afbeelding, met de afmetingen en 1:1 op verzoek', async () => {
    older();
    opening('art/logo.png');
    backend.browseImage.mockResolvedValue(picture());
    const root = await show(`?rev=${HASH}&path=art%2Flogo.png`);

    await vi.waitFor(() => expect(shownImage(root)?.getAttribute('src')).toBe('data:image/png;base64,cGxhYXRqZQ=='));
    expect(backend.browseImage).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'art/logo.png');
    expect(shownImage(root)?.alt).toBe('logo.png');
    expect(root.textContent).not.toContain('binary file');
    expect(root.querySelector('.view-switch')).toBeNull();
    expect(root.querySelector('[aria-label="Find in this file"]')).toBeNull();

    loaded(shownImage(root)!, 640, 480);
    await vi.waitFor(() => expect(root.querySelector('.foot__facts')?.textContent).toContain('640 × 480'));
    expect(root.querySelector('app-browse-dossier .facts')?.textContent).toContain('640 × 480');
    expect(root.querySelector('.dossier__sub')?.textContent).not.toContain('line');

    const zoom = root.querySelector<HTMLButtonElement>('.foot button')!;

    expect(zoom.textContent?.trim()).toBe('Actual size');
    zoom.click();
    await vi.waitFor(() => expect(root.querySelector('.stage--actual')).not.toBeNull());
    expect(zoom.textContent?.trim()).toBe('Fit');
  });

  it('toont een svg als afbeelding, met een wissel naar de bron', async () => {
    older();
    const source = '<svg xmlns="http://www.w3.org/2000/svg"/>\n';

    opening('icon.svg', source);
    backend.browseImage.mockResolvedValue(picture('PHN2Zy8+', { dataUrl: 'data:image/svg+xml;base64,PHN2Zy8+', mime: 'image/svg+xml' }));
    const root = await show(`?rev=${HASH}&path=icon.svg`);

    await vi.waitFor(() => expect(shownImage(root)?.getAttribute('src')).toBe('data:image/svg+xml;base64,PHN2Zy8+'));
    expect(root.querySelector('app-code-viewer')).toBeNull();
    expect(root.querySelector('svg[xmlns] , object')).toBeNull();
    const choose = (label: string): void => {

      Array.from(root.querySelectorAll<HTMLButtonElement>('.view-switch button')).find((b) => b.textContent?.trim() === label)!.click();
    };

    choose('Source');
    await opened(source);
    expect(shownImage(root)).toBeNull();
    expect(root.querySelector('.dossier__sub')?.textContent).not.toContain('line');

    choose('Image');
    await vi.waitFor(() => expect(shownImage(root)).not.toBeNull());
    expect(root.querySelector('app-code-viewer')).toBeNull();
  });

  it('toont Markdown gerenderd, met een wissel naar de bron om te bewerken', async () => {
    older();
    opening('docs/README.md', '# Gids\n\nZie ![schema](img/schema.png) en ![badge](https://example.org/b.svg).\n');
    backend.browseImage.mockResolvedValue(picture('U0NIRU1B'));
    const root = await show(`?rev=${HASH}&path=docs%2FREADME.md`);

    await vi.waitFor(() => expect(root.querySelector('app-markdown-view [role=heading]')?.textContent?.trim()).toBe('Gids'));
    expect(root.querySelector('app-code-viewer')).toBeNull();
    // Zoeken in het bestand hoort bij de bron.
    expect(root.querySelector('.search')).toBeNull();
    await vi.waitFor(() => expect(root.querySelector('app-markdown-view img')?.getAttribute('src')).toBe('data:image/png;base64,U0NIRU1B'));
    expect(backend.browseImage).toHaveBeenCalledTimes(1);
    expect(backend.browseImage).toHaveBeenCalledWith(REPOSITORY.root, HASH, 'docs/img/schema.png');
    expect(root.querySelector('.md__missing')?.textContent).toBe('badge');

    await chooseView(root, 'Source');
    await opened('# Gids\n\nZie ![schema](img/schema.png) en ![badge](https://example.org/b.svg).\n');
    expect(root.querySelector('app-markdown-view')).toBeNull();

    await chooseView(root, 'Preview');
    await vi.waitFor(() => expect(root.querySelector('app-markdown-view')).not.toBeNull());
    expect(root.querySelector('app-code-viewer')).toBeNull();
  });

  it('volgt links uit Markdown: een bestand of map hier, een webadres in de browser', async () => {
    opening('README.md', '[code](src/main.go) [map](src/) [web](https://example.org) [weg](nergens.md) [mail](mailto:a@b.c)\n');
    const root = await show(`?rev=${HASH}&path=README.md`);
    const link = async (label: string): Promise<void> => {

      await vi.waitFor(() => expect(root.querySelector('.md__link')).not.toBeNull());
      Array.from(root.querySelectorAll<HTMLElement>('.md__link')).find((element) => element.textContent === label)!.click();
    };

    await link('web');
    expect(backend.openUrl).toHaveBeenCalledWith('https://example.org');

    await link('weg');
    await vi.waitFor(() => expect(lastErrorText()).toContain('nergens.md is not in this commit'));

    await link('mail');
    expect(lastErrorText()).toContain('This link does not open here');
    expect(backend.openUrl).toHaveBeenCalledTimes(1);

    await link('map');
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('dir=src'));

    opening('README.md', '[code](src/main.go)\n');
    await show(`?rev=${HASH}&path=README.md`);
    await link('code');
    await vi.waitFor(() => expect(TestBed.inject(Router).url).toContain('path=src%2Fmain.go'));
  });

  it('houdt bij een zip de melding over een binair bestand', async () => {
    opening('dist.zip');
    const root = await show(`?rev=${HASH}&path=dist.zip`);

    await vi.waitFor(() => expect(root.textContent).toContain('This is a binary file'));
    expect(root.querySelector('app-browse-image')).toBeNull();
    expect(backend.browseImage).not.toHaveBeenCalled();
  });

  it('zegt waarom een afbeelding er niet is: te groot, of niet uit Git LFS gehaald', async () => {
    older();
    opening('groot.png');
    backend.browseImage.mockResolvedValue(picture('', { dataUrl: '', tooLarge: true }));
    const large = await show(`?rev=${HASH}&path=groot.png`);

    await vi.waitFor(() => expect(large.textContent).toContain('This image is too large to show here'));
    expect(shownImage(large)).toBeNull();

    opening('lfs.png');
    backend.browseImage.mockResolvedValue(picture('', { dataUrl: '', lfsMissing: true }));
    const lfs = await show(`?rev=${HASH}&path=lfs.png`);

    await vi.waitFor(() => expect(lfs.textContent).toContain('Use Pull LFS files in Changes'));
    expect(shownImage(lfs)).toBeNull();
  });

  it('haalt een afbeelding één keer: wacht op de kop, en laadt uit een oudere commit niet opnieuw bij een nieuwe status', async () => {
    const waiting: ((info: BrowseInfo) => void)[] = [];

    backend.browseInfo.mockImplementation(() => new Promise<BrowseInfo>((resolve) => waiting.push(resolve)));
    opening('logo.png');
    backend.workingImage.mockResolvedValue(picture('ZWVu'));
    const root = await show(`?rev=${HASH}&path=logo.png`);

    await vi.waitFor(() => expect(backend.browseFile).toHaveBeenCalled());
    await new Promise((resolve) => setTimeout(resolve, 50));
    expect(backend.browseImage).not.toHaveBeenCalled();
    expect(backend.workingImage).not.toHaveBeenCalled();

    waiting.forEach((answer) =>
      answer({ latest: true, branch: 'main', behind: 0, commit: { hash: HASH, subject: 's', when: new Date() }, commits: [], total: 0, since: 0, added: 0, deleted: 0 }),
    );
    await vi.waitFor(() => expect(shownImage(root)?.src).toContain('ZWVu'));
    expect(backend.workingImage).toHaveBeenCalledTimes(1);
    expect(backend.browseImage).not.toHaveBeenCalled();

    // Een oudere commit: na het laden doet een nieuwe status niets meer.
    older();
    backend.browseImage.mockResolvedValue(picture('dHdlZQ=='));
    await show(`?rev=${'b'.repeat(40)}&path=logo.png`);
    await vi.waitFor(() => expect(backend.browseImage).toHaveBeenCalledTimes(1));
    // Go geeft bij elke status een nieuw object; de nep-backend standaard steeds hetzelfde.
    const status = await backend.status(REPOSITORY.root);

    backend.status.mockImplementation(() => Promise.resolve(structuredClone(status)));
    await TestBed.inject(ChangesStore).refresh();
    await harness.fixture.whenStable();
    expect(backend.browseImage).toHaveBeenCalledTimes(1);
  });

  it('laadt de afbeelding opnieuw bij een andere commit', async () => {
    older();
    const other = 'b'.repeat(40);

    backend.browseFile.mockImplementation((_root, hash, path) => Promise.resolve({ hash, path, size: 7, text: '', binary: true, tooLarge: false }));
    backend.browseImage.mockImplementation((_root, hash) => Promise.resolve(picture(hash === HASH ? 'ZWVu' : 'dHdlZQ==')));
    const root = await show(`?rev=${HASH}&path=logo.png`);

    await vi.waitFor(() => expect(shownImage(root)?.src).toContain('ZWVu'));
    await show(`?rev=${other}&path=logo.png`);
    await vi.waitFor(() => expect(shownImage(root)?.src).toContain('dHdlZQ=='));
  });

  it('toont op de nieuwste commit de afbeelding uit de werkmap, en volgt wat anderen eraan veranderen', async () => {
    editable();
    opening('logo.png');
    backend.workingImage.mockResolvedValue(picture('ZWVu'));
    const root = await show(`?rev=${HASH}&path=logo.png`);

    await vi.waitFor(() => expect(shownImage(root)?.src).toContain('ZWVu'));
    await vi.waitFor(() => expect(backend.watchFile).toHaveBeenCalledWith(REPOSITORY.root, 'logo.png'));

    backend.workingImage.mockResolvedValue(picture('dHdlZQ=='));
    backend.emitFileChanged(REPOSITORY.root, 'logo.png');
    await vi.waitFor(() => expect(shownImage(root)?.src).toContain('dHdlZQ=='));
    // Er is niets te bewerken.
    expect(backend.workingFile).not.toHaveBeenCalled();
  });
  /** Een tweede repository in een eigen tab, die meteen de actieve wordt. */
  async function openOther(): Promise<void> {

    backend.openRepository.mockImplementation((path) => Promise.resolve({ ...REPOSITORY, root: path, name: 'ander' }));
    await TestBed.inject(RepositoryStore).open(OTHER);
  }

  it('wist bij het wisselen van repository het bestand en de commit uit de URL, zonder iets te verwijderen', async () => {
    const root = await show(`?rev=${HASH}&path=src%2Fmain.go`);

    await opened();
    await openOther();

    await vi.waitFor(() => expect(TestBed.inject(Router).url).toBe('/browse'));
    await vi.waitFor(() => expect(backend.browseTree).toHaveBeenCalledWith(OTHER, REPOSITORY.head.commit, ''));
    expect(backend.browseFile).not.toHaveBeenCalledWith(OTHER, expect.anything(), expect.anything());
    expect(root.querySelector('app-code-viewer')).toBeNull();
    expect(backend.deleteWorkingPath).not.toHaveBeenCalled();
  });
});
