import { Clipboard } from '@angular/cdk/clipboard';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ChangeKind, CompareMode, Comparison } from '../../core/wails/backend';
import { agentWorktree, branchList, comparison, createFakeBackend, entry, FakeBackend, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { olderFirst } from './compare-link';
import { ComparePage } from './compare-page';

const ROOT = REPOSITORY.root;
const OTHER = 'C:\\projects\\ander';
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

    const label = (b: HTMLElement): string => [...b.children].map((part) => part.textContent?.trim()).join(' ');
    const found = [...root.querySelectorAll<HTMLButtonElement>('.commits__side')].find((b) => label(b).startsWith(text));

    if (found === undefined) {
      throw new Error(`geen richting ${text}`);
    }

    return found;
  }

  function button(root: ParentNode, label: string): HTMLButtonElement {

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
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="From"]')?.value).toBe('main');
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="To"]')?.value).toBe('feature');
    expect(side(root, '2 only on feature').getAttribute('aria-selected')).toBe('true');
    expect(text(root, '.summary__title')).toBe("feature has 2 commits main doesn't");
    expect(text(root, '.summary__detail')).toBe("main has 1 commit feature doesn't · they split at ccccccc");

    side(root, '1 only on main').click();
    await vi.waitFor(() => expect(hashes(root)).toEqual(['m1']));

    // De bestanden sinds de merge-base, met de diff van het eerste.
    expect(text(root, '.section-head__count')).toBe('1');
    expect([text(root, '.files__stat .tone--added'), text(root, '.files__stat .tone--deleted')]).toEqual(['+2', '−0']);
    // Per bestand staafjes voor erbij en eraf: f.txt kreeg alleen regels erbij.
    expect(root.querySelectorAll('app-files .file__bar--added')).toHaveLength(5);
    expect(root.querySelector('app-files .file__bars')?.getAttribute('title')).toBe('+2 −0');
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
    expect(root.querySelector('input[aria-label^="From"]')?.getAttribute('list')).toBe('compare-refs');
  });

  it('wisselt A en B om, en houdt de soort diff', async () => {
    const root = await render('/compare?a=main&b=feature&diff=direct');

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(1));
    button(root, 'Swap From and To').click();

    await vi.waitFor(() => expect(router.url).toBe('/compare?a=feature&b=main&diff=direct'));
    await vi.waitFor(() => expect(backend.compare).toHaveBeenLastCalledWith(ROOT, 'feature', 'main', CompareMode.CompareDirect, expect.any(AbortSignal)));
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="From"]')?.value).toBe('feature');
  });

  it('kiest de directe diff, en weer die sinds de merge-base', async () => {
    const root = await render();

    await vi.waitFor(() => expect(backend.compare).toHaveBeenCalledTimes(1));
    button(root, 'Every difference').click();

    await vi.waitFor(() => expect(router.url).toBe('/compare?a=main&b=feature&diff=direct'));
    await vi.waitFor(() => expect(backend.compare).toHaveBeenLastCalledWith(ROOT, 'main', 'feature', CompareMode.CompareDirect, expect.any(AbortSignal)));
    // De fake geeft dan From = A: de diff loopt van A naar B.
    backend.compare.mockResolvedValueOnce(comparison({ mode: CompareMode.CompareDirect, from: A }));
    button(root, 'What it adds').click();
    await vi.waitFor(() => expect(router.url).toBe('/compare?a=main&b=feature'));
    expect(button(root, 'What it adds').getAttribute('aria-checked')).toBe('true');
    await vi.waitFor(() => expect(backend.compareDiff).toHaveBeenLastCalledWith(ROOT, A, B, 'f.txt', '', false));
    expect(text(root, 'app-diff-panel')).toContain('main..feature');
  });

  it('kiest een andere kant door te typen, en vraagt om een kant die nog leeg is', async () => {
    const root = await render('/compare?a=main');
    const input = root.querySelector<HTMLInputElement>('input[aria-label^="To"]');

    expect(text(root, '.summary__title')).toBe('Choose what to compare');
    expect(text(root, '.placeholder')).toBe('Choose a branch, tag or commit for From and To, at the top.');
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

  it('toont met een klik op een commit alleen zijn bestanden en diff, en met Show all files weer alles', async () => {
    const root = await render();

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    root.querySelector<HTMLElement>('[data-hash="f1"] .commit__subject')?.click();

    // Compare blijft open: de bestanden van de commit, met de diff van de commit.
    await vi.waitFor(() => expect([text(root, '.focus__hash'), text(root, '.focus__subject')]).toEqual(['f1', 'Commit f1']));
    expect(router.url).toBe('/compare?a=main&b=feature');
    expect([...root.querySelectorAll('app-files .file')].map((file) => file.getAttribute('data-path'))).toEqual(['a.txt']);
    await vi.waitFor(() => expect(backend.commitDiff).toHaveBeenCalledWith(ROOT, 'f1', 'a.txt', '', false));
    expect(text(root, '.panel__label')).toBe('f1');

    button(root, 'Show all files').click();
    await vi.waitFor(() => expect(root.querySelector('.focus')).toBeNull());
    expect([...root.querySelectorAll('app-files .file')].map((file) => file.getAttribute('data-path'))).toEqual(['f.txt']);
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
    expect(side(root, '2 only on feature')).toBeDefined();
    expect(side(root, '1 only on aaaaaaa')).toBeDefined();
    expect(text(root, 'app-diff-panel')).toContain('aaaaaaa...feature');
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="From"]')?.value).toBe(A);
  });

  it('zegt welke naam niet bestaat', async () => {
    backend.compare.mockRejectedValue(new AppError('unknown_revision', 'gone'));

    const root = await render('/compare?a=main&b=gone');

    await vi.waitFor(() => expect(text(root, '.summary__title')).toBe('There is no branch, tag or commit named "gone". Choose another one.'));
    expect(root.querySelector('.summary [role="alert"]')).not.toBeNull();
    expect(root.querySelector('app-commit-list')).toBeNull();
    expect(root.querySelector('app-diff-panel')).toBeNull();
  });

  it('kiest het bestand uit de URL, zoals vanuit Outgoing, en anders het eerste', async () => {
    backend.compare.mockResolvedValue(
      comparison({
        files: [
          { path: 'a.ts', origPath: '', change: ChangeKind.ChangeModified, lines: null },
          { path: 'src/b.ts', origPath: '', change: ChangeKind.ChangeAdded, lines: null },
        ],
      }),
    );

    const root = await render('/compare?a=main&b=feature&file=src%2Fb.ts');

    await vi.waitFor(() => expect(root.querySelector('.file[aria-selected="true"]')?.getAttribute('data-path')).toBe('src/b.ts'));
    await vi.waitFor(() => expect(backend.compareDiff).toHaveBeenCalledWith(ROOT, BASE, B, 'src/b.ts', '', false));

    // Een ander bestand in de URL kiest alleen dat bestand, zonder opnieuw te vergelijken.
    await router.navigateByUrl('/compare?a=main&b=feature&file=a.ts');
    await vi.waitFor(() => expect(root.querySelector('.file[aria-selected="true"]')?.getAttribute('data-path')).toBe('a.ts'));
    expect(backend.compare).toHaveBeenCalledTimes(1);
  });

  it('toont de bestanden als boom van mappen, en onthoudt die keuze', async () => {
    backend.compare.mockResolvedValue(
      comparison({
        files: [
          { path: 'src/app/a.ts', origPath: '', change: ChangeKind.ChangeModified, lines: null },
          { path: 'src/app/b.ts', origPath: '', change: ChangeKind.ChangeAdded, lines: null },
          { path: 'README.md', origPath: '', change: ChangeKind.ChangeModified, lines: null },
        ],
      }),
    );

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('app-files .file')).toHaveLength(3));
    expect(root.querySelector('app-files .folder')).toBeNull();

    root.querySelector<HTMLButtonElement>('button[aria-label="Tree"]')?.click();

    // Een map met één submap staat samengevoegd (src/app), met zijn bestanden eronder.
    await vi.waitFor(() => expect(root.querySelector('app-files .folder')).not.toBeNull());
    expect([...root.querySelectorAll('.folder__name')].map((name) => name.textContent?.trim())).toEqual(['src/app']);
    expect([...root.querySelectorAll('app-files .file')].map((file) => file.getAttribute('data-path')).sort()).toEqual([
      'README.md',
      'src/app/a.ts',
      'src/app/b.ts',
    ]);
    expect(localStorage.getItem('compare-files-view')).toBe('tree');

    // Een bestand in de boom kiezen toont zijn diff.
    root.querySelector<HTMLElement>('app-files .file[data-path="src/app/b.ts"]')?.focus();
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

    await vi.waitFor(() => expect(text(root, '.summary__title')).toBe('main and v1.0 are the same commit'));
    expect(text(root, '.summary__detail')).toBe('Both point to aaaaaaa; there is nothing to compare.');
    expect(text(root, '.commits__empty')).toBe('Every commit on v1.0 is also on main.');
    expect(root.querySelector('.decision')).toBeNull();
    expect(text(root, '.files__empty')).toBe('No differences.');
  });

  it('legt uit dat er zonder gemeenschappelijke geschiedenis alleen de directe diff is', async () => {
    backend.compare.mockResolvedValue(comparison({ mergeBase: '', mode: CompareMode.CompareDirect, from: A, b: { rev: 'orphan', hash: B } }));

    const root = await render('/compare?a=main&b=orphan');

    await vi.waitFor(() => expect(text(root, '.summary__title')).toBe('main and orphan share no history'));
    expect(text(root, '.decision__text')).toBe('main and orphan have no history in common');
    await vi.waitFor(() => expect(backend.compareDiff).toHaveBeenCalledWith(ROOT, A, B, 'f.txt', '', false));
  });

  it('breekt een trage vergelijking af, en begint met Refresh opnieuw', async () => {
    backend.compare.mockReturnValueOnce(new Promise(() => undefined));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.summary__title')).toBe('Comparing…'));
    button(root, 'Cancel').click();

    await vi.waitFor(() => expect(text(root, '.summary')).toBe('Comparing was canceled Refresh to start again.'));
    expect((backend.compare.mock.calls[0][4] as AbortSignal).aborted).toBe(true);

    button(root, 'Refresh').click();
    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    expect(backend.compare).toHaveBeenCalledTimes(2);
  });
  it('biedt onderaan de merge aan als To iets toevoegt en From een lokale branch is', async () => {
    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision__text')).toBe("2 commits on feature aren't in main yet"));
    expect(button(root, 'Merge into main…')).toBeDefined();
    expect([...root.querySelectorAll('.decision button')].map((b) => b.textContent?.trim())).toEqual(['Open in History', 'Merge into main…']);
  });

  it('gaat na een merge die op een conflict stopt naar Changes', async () => {
    backend.merge.mockRejectedValueOnce(new AppError('conflict', ''));
    const root = await render();
    const navigate = vi.spyOn(router, 'navigateByUrl').mockResolvedValue(true);

    await vi.waitFor(() => expect(button(root, 'Merge into main…')).toBeDefined());
    button(root, 'Merge into main…').click();

    const overlay = (): ParentNode => document.querySelector('.cdk-overlay-container') ?? document;

    await vi.waitFor(() => expect(overlay().querySelector('[role="dialog"]')?.textContent).toContain('Merge'));
    button(overlay(), 'Merge').click();

    await vi.waitFor(() => expect(backend.merge).toHaveBeenCalled());
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/changes'));
  });

  it('wijst naar het review-dossier als To de branch van een agent is', async () => {
    const path = `${REPOSITORY.root}\\.claude\\worktrees\\feature`;

    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('feature', { branch: 'feature' })]));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision__text')).toBe("2 commits on feature aren't in main yet"));
    await vi.waitFor(() => expect(root.querySelector('.decision a')?.textContent?.trim()).toBe('Review feature'));
    expect(decodeURIComponent(root.querySelector('.decision a')?.getAttribute('href') ?? '')).toBe(`/dossiers/review?worktree=${path}`);
  });

  it('biedt aan een branch weg te gooien die helemaal in From zit', async () => {
    backend.compare.mockResolvedValue(comparison({ onlyB: 0, mergeBase: B, onlyBCommits: { entries: [], hasMore: false, graph: false } }));

    const root = await render();

    await vi.waitFor(() => expect(text(root, '.decision__text')).toBe('Nothing to merge: everything on feature is in main'));
    expect(text(root, '.summary__title')).toBe('feature is already in main');
    button(root, 'Delete feature…').click();

    const dialog = await vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.cdk-dialog-container');

      expect(found?.textContent).toContain('Delete feature?');

      return found as HTMLElement;
    });

    expect(dialog.textContent).toContain('Everything on feature is in main, so no commits are lost.');
    button(dialog, 'Delete').click();
    await vi.waitFor(() => expect(backend.deleteBranch).toHaveBeenCalledWith(ROOT, 'feature', true));
    await vi.waitFor(() => expect(router.url).toBe('/compare?a=main'));
  });

  it('kopieert de diff als patch via het menu Patch', async () => {
    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Patch').disabled).toBe(false));
    button(root, 'Patch').click();

    const items = await vi.waitFor(() => {
      const found = [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')];

      expect(found.length).toBe(2);

      return found;
    });

    expect(items.map((item) => item.textContent?.trim())).toEqual(['Copy patch', 'Save patch…']);
  });

  it('klapt de commits in, en onthoudt dat', async () => {
    const root = await render();

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    button(root, 'Hide').click();

    await vi.waitFor(() => expect(root.querySelector('app-commit-list')).toBeNull());
    expect(localStorage.getItem('compare-commits-open')).toBe('false');
    side(root, '2 only on feature').click();
    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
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

  /** Een tweede repository in een eigen tab, die meteen de actieve wordt. */
  async function openOther(): Promise<void> {

    backend.openRepository.mockImplementation((path) => Promise.resolve({ ...REPOSITORY, root: path, name: 'ander' }));
    await TestBed.inject(RepositoryStore).open(OTHER);
  }

  it('wist bij het wisselen van repository beide kanten, en vergelijkt de vorige niet opnieuw', async () => {
    await TestBed.inject(RepositoryStore).open(ROOT);

    const harness = await RouterTestingHarness.create('/compare?a=main&b=feature');
    const root = harness.routeNativeElement as HTMLElement;

    await vi.waitFor(() => expect(hashes(root)).toEqual(['f2', 'f1']));
    // In de andere repository staat main op een andere commit: dat mag de vorige vergelijking niet verversen.
    backend.branches.mockResolvedValue(tipsAt(MOVED, MOVED));
    await openOther();

    await vi.waitFor(() => expect(router.url).toBe('/compare'));
    await vi.waitFor(() => expect(backend.branches).toHaveBeenLastCalledWith(OTHER));
    await harness.fixture.whenStable();

    expect(root.querySelector<HTMLInputElement>('input[aria-label^="From"]')?.value).toBe('');
    expect(root.querySelector<HTMLInputElement>('input[aria-label^="To"]')?.value).toBe('');
    expect(hashes(root)).toEqual([]);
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
