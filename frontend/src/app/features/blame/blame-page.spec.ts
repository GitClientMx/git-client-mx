import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Blame, BlameMoves } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { BlamePage } from './blame-page';

const A = 'a'.repeat(40);
const B = 'b'.repeat(40);

/** Een Go-functie: regel 1 en 3 uit commit A, regel 2 veranderd in B (op regel 2, toen in oud.go), regel 4 niet gecommit. */
const BLAME: Blame = {
  path: 'src/a.txt',
  rev: '',
  lines: [
    { commit: A, line: 1, text: 'func Een() {', origLine: 1 },
    { commit: A, line: 2, text: '\treturn 1', origLine: 2 },
    { commit: B, line: 3, text: '}', origLine: 2, previousPath: 'src/oud.txt' },
    { commit: '0'.repeat(40), line: 4, text: 'vier', origLine: 4 },
  ],
  commits: [
    { hash: A, authorName: 'Ann', authorEmail: 'ann@example.invalid', authorTime: new Date('2026-11-01T10:00:00Z'), summary: 'Eerste', intent: '', previous: '' },
    {
      hash: B,
      authorName: 'Bob',
      authorEmail: 'bob@example.invalid',
      authorTime: new Date('2026-11-10T10:00:00Z'),
      summary: 'Tweede',
      intent: 'Request: Maak het laden sneller\nApproach: Een cache per bestand.',
      previous: A,
    },
  ],
  ignoreRevsFile: false,
  ignoredRevs: false,
  ignoreRevsProblem: '',
};

describe('BlamePage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    localStorage.clear();
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend = createFakeBackend();
    backend.blame.mockResolvedValue(BLAME);
    TestBed.configureTestingModule({
      providers: [provideRouter([{ path: 'blame', component: BlamePage }, { path: 'history', children: [] }]), provideFakeBackend(backend)],
    });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  /** Een rechtsklik, zoals de webview hem doorgeeft. */
  function rightClick(target: Element | null | undefined): void {

    target?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
  }

  /** De labels in het open menu, zonder de uitleg eronder. */
  function menuLabels(): string[] {

    return [...document.querySelectorAll('.cdk-overlay-container .menu__item')].map((b) => b.querySelector(':scope > span')?.textContent?.trim() ?? '');
  }

  function menuItem(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find(
      (b) => b.querySelector(':scope > span')?.textContent?.trim() === label,
    );
  }

  /** De uitleg onder een item in het open menu. */
  function menuHint(label: string): string {

    return menuItem(label)?.querySelector('.menu__hint')?.textContent?.trim() ?? '';
  }

  /** Een klik op het nummer van regel `line` (vanaf 1). */
  function clickNumber(root: HTMLElement, line: number, shiftKey = false): void {

    root.querySelectorAll('.row__number')[line - 1].dispatchEvent(new MouseEvent('click', { bubbles: true, shiftKey }));
  }

  function selectedLines(root: HTMLElement): number[] {

    return [...root.querySelectorAll('.row')].flatMap((row, i) => (row.classList.contains('row--selected') ? [i + 1] : []));
  }

  async function render(url = '/blame?path=src%2Fa.txt'): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(Router).navigateByUrl(url);

    const fixture = TestBed.createComponent(BlamePage);

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(backend.blame).toHaveBeenCalled());
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.row').length).toBe(4));

    return root;
  }

  it('toont per regel wie hem veranderde, alleen bij het begin van een reeks', async () => {
    const root = await render();

    expect(backend.blame).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.txt', '', { ignoreRevs: true, moves: BlameMoves.BlameMovesOff });
    expect(root.querySelector('.toolbar__where')?.textContent?.trim()).toBe('working tree');

    const rows = [...root.querySelectorAll('.row')];

    expect(rows[0].querySelector('.who__hash')?.textContent).toBe('aaaaaaa');
    expect(rows[0].querySelector('.who__author')?.textContent).toBe('Ann');
    expect(rows[1].querySelector('.row__who')?.textContent?.trim()).toBe('');
    expect(rows[2].querySelector('.who__author')?.textContent).toBe('Bob');
    expect(rows[3].querySelector('.row__who')?.textContent?.trim()).toBe('Not committed yet');
    expect(root.querySelectorAll('.row__text')[2].textContent).toBe('}');
  });

  it('laat zien op welke vraag een agent een regel schreef', async () => {
    const root = await render();
    const [ann, bob] = [...root.querySelectorAll<HTMLButtonElement>('.who:not(.who--uncommitted)')];

    expect(ann.querySelector('.who__intent')).toBeNull();
    expect(ann.title).toBe('Eerste — ann@example.invalid');
    expect(bob.querySelector('.who__intent')).not.toBeNull();
    expect(bob.title).toBe('Tweede — bob@example.invalid\n\nRequest: Maak het laden sneller\nApproach: Een cache per bestand.');
  });

  it('opent een commit in Historie met een klik', async () => {
    const select = vi.spyOn(TestBed.inject(HistoryStore), 'select').mockResolvedValue(undefined);
    const root = await render('/blame?path=src%2Fa.txt&rev=' + B);

    expect(backend.blame).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.txt', B, { ignoreRevs: true, moves: BlameMoves.BlameMovesOff });
    root.querySelectorAll<HTMLButtonElement>('.who')[1].click();

    await vi.waitFor(() => expect(select).toHaveBeenCalledWith(B));
    expect(TestBed.inject(Router).url).toBe('/history');
  });

  it('legt uit waarom een binair bestand niet kan', async () => {
    const { AppError } = await import('../../core/wails/app-error');

    backend.blame.mockRejectedValue(new AppError('unsupported', 'binary'));
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(Router).navigateByUrl('/blame?path=plaatje.png');

    const fixture = TestBed.createComponent(BlamePage);

    await vi.waitFor(() => expect((fixture.nativeElement as HTMLElement).querySelector('.message--error')?.textContent).toContain('binary file'));
  });

  it('opent met een rechtsklik op een regel een menu met de commit en de historie', async () => {
    const root = await render();
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);

    rightClick(root.querySelectorAll('.row')[2]);
    await vi.waitFor(() =>
      expect(menuLabels()).toEqual([
        'Copy',
        'Show commit',
        'Why: Maak het laden sneller',
        'Copy hash',
        'Blame before this change',
        'History of this line',
        'History of this function',
        'File history',
      ]),
    );
    expect(menuHint('History of this line')).toBe('Line 3');
    expect(menuHint('History of this function')).toBe('Een');
    menuItem('Copy hash')?.click();
    expect(copy).toHaveBeenCalledWith(B);

    // Een regel die nog niet gecommit is, heeft geen commit; en "vier" staat in geen functie.
    rightClick(root.querySelectorAll('.row')[3]);
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Copy', 'History of this line', 'History of a function…', 'File history']));
  });

  it('kiest regels met een klik op hun nummer, en met Shift een reeks', async () => {
    const root = await render();

    clickNumber(root, 1);
    await vi.waitFor(() => expect(selectedLines(root)).toEqual([1]));
    clickNumber(root, 3, true);
    await vi.waitFor(() => expect(selectedLines(root)).toEqual([1, 2, 3]));

    // Een rechtsklik binnen de gekozen regels houdt ze; erbuiten kiest de regel daar.
    rightClick(root.querySelectorAll('.row')[1]);
    await vi.waitFor(() => expect(menuHint('History of these lines')).toBe('Lines 1–3'));
    rightClick(root.querySelectorAll('.row')[3]);
    await vi.waitFor(() => expect(selectedLines(root)).toEqual([4]));
  });

  it('kiest de regels van een geselecteerde tekst bij een rechtsklik erop', async () => {
    const root = await render();
    const texts = root.querySelectorAll('.row__text');

    // jsdom heeft geen layout, en daarom geen getClientRects op een Range (selectedTextAt).
    Range.prototype.getClientRects = (): DOMRectList => [] as unknown as DOMRectList;
    window.getSelection()?.setBaseAndExtent(texts[0].firstChild as Node, 2, texts[1].firstChild as Node, 3);
    rightClick(texts[1]);

    await vi.waitFor(() => expect(selectedLines(root)).toEqual([1, 2]));
    expect(menuHint('History of these lines')).toBe('Lines 1–2');
    window.getSelection()?.removeAllRanges();
    delete (Range.prototype as Partial<Range>).getClientRects;
  });

  it('toont de geschiedenis van de gekozen regels in een paneel ernaast', async () => {
    const root = await render();

    clickNumber(root, 1);
    clickNumber(root, 2, true);
    rightClick(root.querySelectorAll('.row')[0]);
    await vi.waitFor(() => expect(menuItem('History of these lines')).toBeDefined());
    menuItem('History of these lines')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-line-history-panel')).not.toBeNull());
    expect(TestBed.inject(Router).url).toBe('/blame?path=src%2Fa.txt&lines=1-2');
    expect(backend.lineHistory).toHaveBeenCalledWith(REPOSITORY.root, { path: 'src/a.txt', rev: '', start: 1, end: 2, function: '' });
    expect(selectedLines(root)).toEqual([1, 2]);

    // Sluiten haalt het paneel en de regels uit de URL.
    root.querySelector<HTMLButtonElement>('.head__close')?.click();
    await vi.waitFor(() => expect(root.querySelector('app-line-history-panel')).toBeNull());
    expect(TestBed.inject(Router).url).toBe('/blame?path=src%2Fa.txt');
  });

  it('toont de geschiedenis van de functie rond een regel', async () => {
    const root = await render();

    rightClick(root.querySelectorAll('.row')[1]);
    await vi.waitFor(() => expect(menuItem('History of this function')).toBeDefined());
    menuItem('History of this function')?.click();

    await vi.waitFor(() =>
      expect(backend.lineHistory).toHaveBeenCalledWith(REPOSITORY.root, { path: 'src/a.txt', rev: '', start: 0, end: 0, function: 'func Een() {' }),
    );
    expect(root.querySelector('.head__title')?.textContent).toBe('History of Een');
  });

  it('opent met regels in de URL het paneel en kiest die regels', async () => {
    const root = await render('/blame?path=src%2Fa.txt&rev=' + B + '&lines=2-3');

    expect(selectedLines(root)).toEqual([2, 3]);
    await vi.waitFor(() => expect(backend.lineHistory).toHaveBeenCalledWith(REPOSITORY.root, { path: 'src/a.txt', rev: B, start: 2, end: 3, function: '' }));
  });

  it('gaat met Blame before this change naar de versie vóór de commit, en terug', async () => {
    const root = await render();
    const router = TestBed.inject(Router);

    rightClick(root.querySelectorAll('.row')[2]);
    await vi.waitFor(() => expect(menuHint('Blame before this change')).toBe('Line 2 at aaaaaaa in src/oud.txt'));
    menuItem('Blame before this change')?.click();

    await vi.waitFor(() => expect(router.url).toBe(`/blame?path=src%2Foud.txt&rev=${A}&line=2&before=${B}`));
    await vi.waitFor(() => expect(backend.blame).toHaveBeenCalledWith(REPOSITORY.root, 'src/oud.txt', A, { ignoreRevs: true, moves: BlameMoves.BlameMovesOff }));
    await vi.waitFor(() => expect(root.querySelector('.toolbar__where')?.textContent).toContain('before bbbbbbb'));
    expect(selectedLines(root)).toEqual([2]);

    // Een commit die het bestand toevoegde, heeft geen versie ervoor.
    rightClick(root.querySelectorAll('.row')[0]);
    await vi.waitFor(() => expect(menuItem('Blame before this change')?.disabled).toBe(true));
    expect(menuHint('Blame before this change')).toBe('This commit added the file');
  });

  it('slaat de commits uit .git-blame-ignore-revs over, aan en uit in de toolbar', async () => {
    backend.blame.mockResolvedValue({ ...BLAME, ignoreRevsFile: true, ignoredRevs: true });
    const root = await render();
    const toggle = [...root.querySelectorAll<HTMLButtonElement>('.toolbar .button')].find((b) => b.textContent?.includes('Ignore listed commits'));

    expect(toggle?.getAttribute('aria-pressed')).toBe('true');
    toggle?.click();

    await vi.waitFor(() => expect(backend.blame).toHaveBeenLastCalledWith(REPOSITORY.root, 'src/a.txt', '', { ignoreRevs: false, moves: BlameMoves.BlameMovesOff }));
    expect(localStorage.getItem('blame-ignore-revs')).toBe('false');
  });

  it('zegt waarom .git-blame-ignore-revs niet te gebruiken was, en toont de knop niet zonder dat bestand', async () => {
    backend.blame.mockResolvedValue({ ...BLAME, ignoreRevsFile: true, ignoreRevsProblem: 'line 3 is not a full commit hash: abc1234' });
    let root = await render();

    expect(root.querySelector('.notice')?.textContent).toBe(".git-blame-ignore-revs isn't used: line 3 is not a full commit hash: abc1234");

    TestBed.resetTestingModule();
    backend = createFakeBackend();
    backend.blame.mockResolvedValue(BLAME);
    TestBed.configureTestingModule({ providers: [provideRouter([{ path: 'blame', component: BlamePage }]), provideFakeBackend(backend)] });
    root = await render();

    expect(root.querySelector('.notice')).toBeNull();
    expect(root.textContent).not.toContain('Ignore listed commits');
  });

  it('volgt verplaatste regels als keuze in de toolbar, en onthoudt die', async () => {
    const root = await render();
    const button = [...root.querySelectorAll<HTMLButtonElement>('.toolbar .button')].find((b) => b.textContent?.includes('Moved lines'));

    expect(button?.textContent).toContain("Moved lines: Don't follow");
    button?.click();
    await vi.waitFor(() => expect(menuLabels()).toEqual(["Don't follow", 'Within this file', 'From other files too']));

    let answer: (blame: Blame) => void = () => undefined;

    backend.blame.mockReturnValueOnce(new Promise((resolve) => (answer = resolve)));
    menuItem('From other files too')?.click();

    await vi.waitFor(() => expect(backend.blame).toHaveBeenLastCalledWith(REPOSITORY.root, 'src/a.txt', '', { ignoreRevs: true, moves: BlameMoves.BlameMovesFiles }));
    expect(localStorage.getItem('blame-moves')).toBe('files');
    await vi.waitFor(() => expect(button?.textContent).toContain('Moved lines: From other files too'));
    // Tot de nieuwe blame er is, blijven de regels staan (en de plek in het bestand).
    expect(root.querySelectorAll('.row').length).toBe(4);
    expect(root.textContent).not.toContain('Loading…');

    answer({ ...BLAME, lines: BLAME.lines.slice(0, 2) });
    await vi.waitFor(() => expect(root.querySelectorAll('.row').length).toBe(2));
  });

  it('houdt de gekozen regels als het paneel sluit', async () => {
    const root = await render('/blame?path=src%2Fa.txt&lines=1-2');

    expect(selectedLines(root)).toEqual([1, 2]);
    root.querySelector<HTMLButtonElement>('.head__close')?.click();

    await vi.waitFor(() => expect(root.querySelector('app-line-history-panel')).toBeNull());
    expect(selectedLines(root)).toEqual([1, 2]);
  });
});
