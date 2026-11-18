import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Blame } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { BlamePage } from './blame-page';

const A = 'a'.repeat(40);
const B = 'b'.repeat(40);

const BLAME: Blame = {
  path: 'src/a.txt',
  rev: '',
  lines: [
    { commit: A, line: 1, text: 'een' },
    { commit: A, line: 2, text: 'twee' },
    { commit: B, line: 3, text: 'drie' },
    { commit: '0'.repeat(40), line: 4, text: 'vier' },
  ],
  commits: [
    { hash: A, authorName: 'Ann', authorEmail: 'ann@example.invalid', authorTime: new Date('2026-11-01T10:00:00Z'), summary: 'Eerste', intent: '' },
    {
      hash: B,
      authorName: 'Bob',
      authorEmail: 'bob@example.invalid',
      authorTime: new Date('2026-11-10T10:00:00Z'),
      summary: 'Tweede',
      intent: 'Request: Maak het laden sneller\nApproach: Een cache per bestand.',
    },
  ],
};

describe('BlamePage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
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

  async function render(url = '/blame?path=src%2Fa.txt'): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(Router).navigateByUrl(url);

    const fixture = TestBed.createComponent(BlamePage);

    await vi.waitFor(() => expect(backend.blame).toHaveBeenCalled());
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.row').length).toBe(4));

    return root;
  }

  it('toont per regel wie hem veranderde, alleen bij het begin van een reeks', async () => {
    const root = await render();

    expect(backend.blame).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.txt', '');
    expect(root.querySelector('.toolbar__where')?.textContent).toBe('working tree');

    const rows = [...root.querySelectorAll('.row')];

    expect(rows[0].querySelector('.who__hash')?.textContent).toBe('aaaaaaa');
    expect(rows[0].querySelector('.who__author')?.textContent).toBe('Ann');
    expect(rows[1].querySelector('.row__who')?.textContent?.trim()).toBe('');
    expect(rows[2].querySelector('.who__author')?.textContent).toBe('Bob');
    expect(rows[3].querySelector('.row__who')?.textContent?.trim()).toBe('Not committed yet');
    expect(root.querySelectorAll('.row__text')[2].textContent).toBe('drie');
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

    expect(backend.blame).toHaveBeenCalledWith(REPOSITORY.root, 'src/a.txt', B);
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
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Copy', 'Show commit', 'Why: Maak het laden sneller', 'Copy hash', 'File history']));
    menuItem('Copy hash')?.click();
    expect(copy).toHaveBeenCalledWith(B);

    // Een regel die nog niet gecommit is, heeft geen commit om te tonen.
    rightClick(root.querySelectorAll('.row')[3]);
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Copy', 'File history']));
  });
});
