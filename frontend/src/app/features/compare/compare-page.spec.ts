import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ChangeKind, CompareMode, Comparison } from '../../core/wails/backend';
import { branchList, comparison, createFakeBackend, entry, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { olderFirst } from './compare-link';
import { ComparePage } from './compare-page';

const ROOT = REPOSITORY.root;
const A = 'a'.repeat(40);
const B = 'f'.repeat(40);
const BASE = 'c'.repeat(40);
const MOVED = 'e'.repeat(40);

/** De lijst van Branches met main op `main` en feature op `feature`: de tips van de vergelijking in de tests. */
function tipsAt(main: string, feature: string): ReturnType<typeof branchList> {

  const list = branchList();

  return {
    ...list,
    branches: list.branches.map((branch) => ({ ...branch, commit: branch.name === 'feature' ? feature : main })),
  };
}

describe('ComparePage', () => {
  let backend: FakeBackend;
  let router: Router;

  beforeEach(() => {
    localStorage.clear();
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend = createFakeBackend();
    backend.branches.mockResolvedValue(tipsAt(A, B));
    TestBed.configureTestingModule({
      providers: [provideRouter([{ path: 'compare', component: ComparePage }, { path: 'history', children: [] }]), provideFakeBackend(backend)],
    });
    router = TestBed.inject(Router);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function render(url = '/compare?a=main&b=feature'): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(ROOT);
    await router.navigateByUrl(url);

    const fixture = TestBed.createComponent(ComparePage);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /** De knop van een richting, op het begin van zijn tekst. */
  function side(root: HTMLElement, text: string): HTMLButtonElement {

    const found = [...root.querySelectorAll<HTMLButtonElement>('.commits__side')].find((b) => b.textContent?.replace(/\s+/g, ' ').trim().startsWith(text));

    if (found === undefined) {
      throw new Error(`geen richting ${text}`);
    }

    return found;
  }

  function button(root: HTMLElement, label: string): HTMLButtonElement {

    const found = [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label || b.getAttribute('aria-label') === label);

    if (found === undefined) {
      throw new Error(`geen knop ${label}`);
    }

    return found;
  }

  function hashes(root: HTMLElement): string[] {

    return [...root.querySelectorAll('app-commit-list [data-hash]')].map((row) => row.getAttribute('data-hash') ?? '');
  }

  function text(root: HTMLElement, selector: string): string {

    return root.querySelector(selector)?.textContent?.replace(/\s+/g, ' ').trim() ?? '';
  }

  it('vergelijkt A en B uit de URL en toont beide richtingen', async () => {
    const root = await render();

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    expect(backend.compare).toHaveBeenCalledWith(ROOT, 'main', 'feature', CompareMode.CompareMergeBase, expect.any(AbortSignal));
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="Base"]')?.value).toBe('main');
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="Compare"]')?.value).toBe('feature');
    expect(side(root, '2 commits in feature, not in main').getAttribute('aria-pressed')).toBe('true');
    expect(text(root, '.notice')).toBe('Merge base ccccccc');
    expect(text(root, '.toolbar__status')).toBe('2 commits ahead, 1 behind');

    side(root, '1 commit in main, not in feature').click();
    await vi.waitFor(() => expect(hashes(root)).toEqual(['m1']));

    // De bestanden sinds de merge-base, met de diff van het eerste.
    expect(text(root, '.files__title')).toMatch(/^1 file changed/);
    expect([text(root, '.files__stat .tone--added'), text(root, '.files__stat .tone--deleted'), text(root, '.files__note')]).toEqual(['+2', '−0', 'since the merge base']);
    expect(root.querySelector('.file[aria-selected="true"]')?.getAttribute('data-path')).toBe('f.txt');
    await vi.waitFor(() => expect(backend.compareDiff).toHaveBeenCalledWith(ROOT, BASE, B, 'f.txt', '', false));
    expect(text(root, 'app-diff-panel')).toContain('main...feature');
  });

  it('biedt de branches, remote branches en tags aan om te kiezen', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('#compare-refs option').length).toBe(4));
    expect([...root.querySelectorAll<HTMLOptionElement>('#compare-refs option')].map((o) => `${o.value} (${o.textContent?.trim()})`)).toEqual([
      'main (branch)',
      'feature (branch)',
      'origin/main (remote branch)',
      'v1.0 (tag)',
    ]);
    expect(root.querySelector('input[aria-label^="Base"]')?.getAttribute('list')).toBe('compare-refs');
  });

  it('wisselt A en B om, en houdt de soort diff', async () => {
    const root = await render('/compare?a=main&b=feature&diff=direct');

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(1));
    button(root, 'Swap base and compare').click();

    await vi.waitFor(() => expect(router.url).toBe('/compare?a=feature&b=main&diff=direct'));
    await vi.waitFor(() => expect(backend.compare).toHaveBeenLastCalledWith(ROOT, 'feature', 'main', CompareMode.CompareDirect, expect.any(AbortSignal)));
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="Base"]')?.value).toBe('feature');
  });

  it('kiest de directe diff, en weer die sinds de merge-base', async () => {
    const root = await render();

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(1));
    button(root, 'Direct').click();

    await vi.waitFor(() => expect(router.url).toBe('/compare?a=main&b=feature&diff=direct'));
    await vi.waitFor(() => expect(backend.compare).toHaveBeenLastCalledWith(ROOT, 'main', 'feature', CompareMode.CompareDirect, expect.any(AbortSignal)));
    // De fake geeft dan From = A: de diff loopt van A naar B.
    backend.compare.mockResolvedValueOnce(comparison({ mode: CompareMode.CompareDirect, from: A }));
    button(root, 'Since merge base').click();
    await vi.waitFor(() => expect(router.url).toBe('/compare?a=main&b=feature'));
    expect(button(root, 'Since merge base').getAttribute('aria-pressed')).toBe('true');
    await vi.waitFor(() => expect(text(root, '.files__title')).toContain(`directly from main`));
    await vi.waitFor(() => expect(backend.compareDiff).toHaveBeenLastCalledWith(ROOT, A, B, 'f.txt', '', false));
    expect(text(root, 'app-diff-panel')).toContain('main..feature');
  });

  it('kiest een andere kant door te typen, en vraagt om een kant die nog leeg is', async () => {
    const root = await render('/compare?a=main');
    const input = root.querySelector<HTMLInputElement>('input[aria-label^="Compare"]');

    expect(text(root, '.notice')).toBe('Choose a base and a branch, tag or commit to compare it with.');
    expect(backend.compare).not.toHaveBeenCalled();
    await vi.waitFor(() => expect(document.activeElement).toBe(input));

    if (input === null) {
      throw new Error('geen invoerveld');
    }

    input.value = ' v1.0 ';
    input.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(router.url).toBe('/compare?a=main&b=v1.0'));
    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledWith(ROOT, 'main', 'v1.0', CompareMode.CompareMergeBase, expect.any(AbortSignal)));
  });

  it('opent een commit in Historie met een klik', async () => {
    const root = await render();

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    root.querySelector<HTMLElement>('[data-hash="f1"] .commit__subject')?.click();

    await vi.waitFor(() => expect(router.url).toBe('/history'));
    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenCalledWith(ROOT, 'f1'));
  });

  it('heeft een menu op een commit om hem te openen of de hash te kopiëren', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await render();

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    root.querySelector('[data-hash="f2"]')?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));

    const items = await vi.waitFor(() => {
      const found = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')];

      expect(found.length).toBe(2);

      return found;
    });

    expect(items.map((item) => item.textContent?.trim())).toEqual(['Open in History', 'Copy hash']);
    items[1].click();
    expect(copy).toHaveBeenCalledWith('f2');
  });

  it('laadt meer commits als de lijst het einde nadert', async () => {
    backend.compare.mockResolvedValue(comparison({ onlyB: 3, onlyBCommits: { entries: [entry('f3'), entry('f2')], hasMore: true, graph: false } }));
    backend.compareCommits.mockResolvedValue({ entries: [entry('f1')], hasMore: false, graph: false });

    const root = await render();

    await vi.waitFor(() => expect(backend.compareCommits).toHaveBeenCalledWith(ROOT, A, B, 2, 200));
    await vi.waitFor(() => expect(hashes(root)).toEqual(['f3', 'f2', 'f1']));
  });

  it('noemt een volledige hash (zoals vanuit Historie) kort, maar houdt hem heel in het invoerveld', async () => {
    const root = await render(`/compare?a=${A}&b=feature`);

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    expect(side(root, '2 commits in feature, not in aaaaaaa')).toBeDefined();
    expect(side(root, '1 commit in aaaaaaa, not in feature')).toBeDefined();
    expect(text(root, 'app-diff-panel')).toContain('aaaaaaa...feature');
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="Base"]')?.value).toBe(A);
  });

  it('zegt welke naam niet bestaat', async () => {
    backend.compare.mockRejectedValue(new AppError('unknown_revision', 'gone'));

    const root = await render('/compare?a=main&b=gone');

    await vi.waitFor(() => expect(text(root, '.notice')).toBe('There is no branch, tag or commit named "gone". Choose another one above.'));
    expect(root.querySelector('.notice [role="alert"]')).not.toBeNull();
    expect(root.querySelector('app-commit-list')).toBeNull();
    expect(root.querySelector('app-diff-panel')).toBeNull();
  });

  it('toont de bestanden als boom van mappen, en onthoudt die keuze', async () => {
    backend.compare.mockResolvedValue(
      comparison({
        files: [
          { path: 'src/app/a.ts', origPath: '', change: ChangeKind.ChangeModified },
          { path: 'src/app/b.ts', origPath: '', change: ChangeKind.ChangeAdded },
          { path: 'README.md', origPath: '', change: ChangeKind.ChangeModified },
        ],
      }),
    );

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.files__list .file')).toHaveLength(3));
    expect(root.querySelector('.files__list .folder')).toBeNull();

    const tree = [...root.querySelectorAll<HTMLButtonElement>('.files__views button')].find((b) => b.textContent?.trim() === 'Tree');

    tree?.click();

    // Een map met één submap staat samengevoegd (src/app), met zijn bestanden eronder.
    await vi.waitFor(() => expect(root.querySelector('.files__list .folder')).not.toBeNull());
    expect([...root.querySelectorAll('.folder__label')].map((label) => label.textContent?.replace(/[▾▸\s]/g, ''))).toEqual(['src/app']);
    expect([...root.querySelectorAll('.files__list .file')].map((file) => file.getAttribute('data-path')).sort()).toEqual([
      'README.md',
      'src/app/a.ts',
      'src/app/b.ts',
    ]);
    expect(localStorage.getItem('compare-files-view')).toBe('tree');

    // Een bestand in de boom kiezen toont zijn diff.
    root.querySelector<HTMLElement>('.files__list .file[data-path="src/app/b.ts"]')?.focus();
    await vi.waitFor(() => expect(backend.compareDiff).toHaveBeenCalledWith(ROOT, BASE, B, 'src/app/b.ts', '', false));
  });

  it('zegt het als A en B dezelfde commit zijn', async () => {
    const same: Partial<Comparison> = {
      b: { rev: 'v1.0', hash: A },
      mergeBase: A,
      from: A,
      onlyA: 0,
      onlyB: 0,
      onlyACommits: { entries: [], hasMore: false, graph: false },
      onlyBCommits: { entries: [], hasMore: false, graph: false },
      files: [],
      insertions: 0,
    };

    backend.compare.mockResolvedValue(comparison(same));

    const root = await render('/compare?a=main&b=v1.0');

    await vi.waitFor(() => expect(text(root, '.notice')).toBe('main and v1.0 point to the same commit, aaaaaaa. There is nothing to compare.'));
    expect(text(root, '.commits .message')).toBe('Every commit in v1.0 is also in main.');
    expect(text(root, '.files__empty')).toBe('No differences.');
  });

  it('legt uit dat er zonder gemeenschappelijke geschiedenis alleen de directe diff is', async () => {
    backend.compare.mockResolvedValue(comparison({ mergeBase: '', mode: CompareMode.CompareDirect, from: A, b: { rev: 'orphan', hash: B } }));

    const root = await render('/compare?a=main&b=orphan');

    await vi.waitFor(() => expect(text(root, '.notice')).toContain('main and orphan have no common history'));
    expect(text(root, '.files__title')).toContain('directly from main');
    await vi.waitFor(() => expect(backend.compareDiff).toHaveBeenCalledWith(ROOT, A, B, 'f.txt', '', false));
  });

  it('breekt een trage vergelijking af, en begint met Refresh opnieuw', async () => {
    backend.compare.mockReturnValueOnce(new Promise(() => undefined));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.toolbar__status')).toBe('Comparing…'));
    button(root, 'Cancel').click();

    await vi.waitFor(() => expect(text(root, '.notice')).toBe('Comparing was canceled. Refresh to start again.'));
    expect((backend.compare.mock.calls[0][4] as AbortSignal).aborted).toBe(true);

    button(root, 'Refresh').click();
    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    expect(backend.compare).toHaveBeenCalledTimes(2);
  });
  it('vergelijkt vanzelf opnieuw als een branch verschuift, en daarna niet nog eens', async () => {
    const root = await render();

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    expect(backend.compare).toHaveBeenCalledTimes(1);

    // Een fetch of een commit: feature staat op een andere commit, en de vergelijking volgt.
    backend.compare.mockResolvedValueOnce(comparison({ b: { rev: 'feature', hash: MOVED }, onlyBCommits: { entries: [entry('f3')], hasMore: false, graph: false } }));
    backend.branches.mockResolvedValue(tipsAt(A, MOVED));
    backend.emitRepositoryChanged(ROOT);

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f3']));
    expect(backend.compare).toHaveBeenCalledTimes(2);
    expect(backend.compare).toHaveBeenLastCalledWith(ROOT, 'main', 'feature', CompareMode.CompareMergeBase, expect.any(AbortSignal));

    // De lijst en de vergelijking zijn nu gelijk: nog een verandering geeft geen derde vergelijking.
    backend.emitRepositoryChanged(ROOT);
    await vi.waitFor(() => expect(backend.branches).toHaveBeenCalledTimes(3));

    expect(backend.compare).toHaveBeenCalledTimes(2);
  });

  it('vergelijkt niet opnieuw bij een verandering die de tips niet raakt', async () => {
    const root = await render();

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));

    // Bijvoorbeeld een git add: de refs blijven staan waar ze stonden.
    backend.emitRepositoryChanged(ROOT);
    await vi.waitFor(() => expect(backend.branches).toHaveBeenCalledTimes(2));

    expect(backend.compare).toHaveBeenCalledTimes(1);
  });

  it('volgt een commit die als hash is gekozen niet', async () => {
    await render(`/compare?a=${A}&b=${B}`);

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(1));

    backend.branches.mockResolvedValue(tipsAt(MOVED, MOVED));
    backend.emitRepositoryChanged(ROOT);
    await vi.waitFor(() => expect(backend.branches).toHaveBeenCalledTimes(2));

    expect(backend.compare).toHaveBeenCalledTimes(1);
  });
});

describe('olderFirst', () => {
  it('maakt van twee commits uit een lijst de oudste A en de nieuwste B', () => {
    const list = ['n3', 'n2', 'n1'];

    expect(olderFirst(list, 'n3', 'n1')).toEqual({ a: 'n1', b: 'n3' });
    expect(olderFirst(list, 'n1', 'n3')).toEqual({ a: 'n1', b: 'n3' });
    // Een commit buiten de lijst telt als de oudste.
    expect(olderFirst(list, 'n2', 'elders')).toEqual({ a: 'elders', b: 'n2' });
  });

});
