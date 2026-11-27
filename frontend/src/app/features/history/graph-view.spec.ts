import { TestBed } from '@angular/core/testing';

import { BranchStore } from '../../core/state/branch-store';
import { PAGE_SIZE } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { RefKind } from '../../core/wails/backend';
import { branchList, createFakeBackend, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { HistoryPage } from './history-page';

const FEATURE = 'refs/heads/feature';
const ORIGIN_MAIN = 'refs/remotes/origin/main';

/** Branches in de graph verbergen, alleen één tonen, en links vastpinnen. */
describe('HistoryPage, branches in the graph', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    localStorage.clear();
    backend = createFakeBackend();
    backend.log.mockResolvedValue(
      page([
        entry('aaaaaaa1', { subject: 'Nieuwste', refs: [{ name: 'main', kind: RefKind.RefBranch, current: true }] }),
        entry('bbbbbbb2', { subject: 'Eigen werk', refs: [{ name: 'feature', kind: RefKind.RefBranch, current: false }] }),
      ]),
    );
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(BranchStore).load();

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  function menuItem(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find((b) => b.textContent?.includes(label));
  }

  async function openBranchMenu(root: HTMLElement, name: string): Promise<void> {

    await vi.waitFor(() => expect(root.querySelector(`[data-ref="${name}"]`)).not.toBeNull());
    root.querySelector(`[data-ref="${name}"]`)?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
    await vi.waitFor(() => expect(menuItem('Show only this')).toBeDefined());
  }

  function chip(root: HTMLElement): HTMLElement | null {

    return root.querySelector<HTMLElement>('[aria-label="Hidden branches"]');
  }

  it('toont de chip met het aantal verborgen branches en geeft ze mee aan de log', async () => {
    backend.graphView.mockResolvedValue({ hidden: [FEATURE, ORIGIN_MAIN], pinned: [], only: [] });

    const root = await render();

    await vi.waitFor(() => expect(chip(root)?.textContent).toContain('2 branches'));
    expect(chip(root)?.textContent).toContain('hidden');
    await vi.waitFor(() =>
      expect(backend.log).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ hiddenRefs: [FEATURE, ORIGIN_MAIN] }), 0, PAGE_SIZE, expect.any(AbortSignal)),
    );
  });

  it('laadt bij het openen met verborgen branches de log één keer, al gefilterd', async () => {
    backend.graphView.mockResolvedValue({ hidden: [FEATURE, ORIGIN_MAIN], pinned: ['refs/heads/main'], only: [] });

    const root = await render();

    await vi.waitFor(() => expect(chip(root)?.textContent).toContain('2 branches'));
    await new Promise((resolve) => setTimeout(resolve, 50));

    expect(backend.log).toHaveBeenCalledTimes(1);
    expect(backend.log).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ hiddenRefs: [FEATURE, ORIGIN_MAIN], pinnedRefs: ['refs/heads/main'] }), 0, PAGE_SIZE, expect.any(AbortSignal));
  });

  it('zegt "1 branch" bij één verborgen branch, en toont geen chip zonder', async () => {
    backend.graphView.mockResolvedValue({ hidden: [FEATURE], pinned: [], only: [] });

    const root = await render();

    await vi.waitFor(() => expect(chip(root)?.textContent).toContain('1 branch'));
    expect(chip(root)?.textContent).not.toContain('1 branches');

    chip(root)?.querySelector('button')?.click();
    await vi.waitFor(() => expect(chip(root)).toBeNull());
  });

  it('Show all toont alles weer, bewaart dat en laadt de log opnieuw', async () => {
    backend.graphView.mockResolvedValue({ hidden: [FEATURE, ORIGIN_MAIN], pinned: ['refs/heads/main'], only: [] });

    const root = await render();

    await vi.waitFor(() => expect(chip(root)).not.toBeNull());

    const showAll = [...(chip(root)?.querySelectorAll('button') ?? [])].find((b) => b.textContent?.trim() === 'Show all');

    showAll?.click();

    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [], pinned: ['refs/heads/main'], only: [] }));
    await vi.waitFor(() =>
      expect(backend.log).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ hiddenRefs: [], pinnedRefs: ['refs/heads/main'] }), 0, PAGE_SIZE, expect.any(AbortSignal)),
    );
  });

  it('verbergt een branch uit zijn menu', async () => {
    const root = await render();

    await openBranchMenu(root, 'feature');
    menuItem('Hide')?.click();

    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [FEATURE], pinned: [], only: [] }));
    await vi.waitFor(() => expect(chip(root)?.textContent).toContain('1 branch'));
  });

  it('laat de huidige branch niet verbergen', async () => {
    const root = await render();

    await openBranchMenu(root, 'main');

    expect(menuItem('Hide')?.disabled).toBe(true);
    expect(menuItem('Show only this')?.disabled).toBe(false);
  });

  it('Show only this verbergt elke andere branch, maar niet de huidige en wat zij volgt', async () => {
    backend.branches.mockResolvedValue({ ...branchList(), branches: [...branchList().branches, { ...branchList().branches[1], name: 'release', current: false }] });

    const root = await render();

    await openBranchMenu(root, 'feature');
    menuItem('Show only this')?.click();

    // main is de huidige branch en blijft, met origin/main die hij volgt; release gaat weg.
    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [], pinned: [], only: [FEATURE, 'refs/heads/main', ORIGIN_MAIN] }));
  });

  it('bewaart Show only this als lijst van zichtbare branches, ook bij meer dan 500 branches', async () => {
    const template = branchList().branches[1];

    backend.branches.mockResolvedValue({
      ...branchList(),
      branches: [...branchList().branches, ...Array.from({ length: 600 }, (_, i) => ({ ...template, name: `bulk/${i}`, current: false }))],
    });

    const root = await render();

    await openBranchMenu(root, 'feature');
    menuItem('Show only this')?.click();

    // Een korte lijst die blijft staan, geen lijst van 600 verborgen branches die de backend zou weigeren.
    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [], pinned: [], only: [FEATURE, 'refs/heads/main', ORIGIN_MAIN] }));
    await vi.waitFor(() =>
      expect(backend.log).toHaveBeenLastCalledWith(
        REPOSITORY.root,
        expect.objectContaining({ hiddenRefs: [], onlyRefs: [FEATURE, 'refs/heads/main', ORIGIN_MAIN] }),
        0,
        PAGE_SIZE,
        expect.any(AbortSignal),
      ),
    );
    // De chip telt wat er verborgen is: de 600 bulk-branches.
    await vi.waitFor(() => expect(chip(root)?.textContent).toContain('600 branches'));

    chip(root)?.querySelector('button')?.click();
    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [], pinned: [], only: [] }));
  });

  it('laadt een bewaarde Show only this bij het openen, in één log-aanroep', async () => {
    backend.graphView.mockResolvedValue({ hidden: [], pinned: [], only: [FEATURE] });

    await render();

    expect(backend.log).toHaveBeenCalledTimes(1);
    expect(backend.log).toHaveBeenCalledWith(REPOSITORY.root, expect.objectContaining({ onlyRefs: [FEATURE] }), 0, PAGE_SIZE, expect.any(AbortSignal));
  });

  it('verbergt met een lokale branch ook de remote branch die hij volgt, en telt ze als één', async () => {
    backend.branches.mockResolvedValue({
      ...branchList(),
      branches: branchList().branches.map((branch) => (branch.name === 'feature' ? { ...branch, upstream: 'origin/feature' } : branch)).concat({ ...branchList().branches[2], name: 'origin/feature' }),
    });

    const root = await render();

    await openBranchMenu(root, 'feature');
    menuItem('Hide')?.click();

    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [FEATURE, 'refs/remotes/origin/feature'], pinned: [], only: [] }));
    await vi.waitFor(() => expect(chip(root)?.textContent).toContain('1 branch'));
  });

  it('pint een branch links vast, en maakt hem weer los', async () => {
    const root = await render();

    await openBranchMenu(root, 'feature');
    menuItem('Pin to the left')?.click();

    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [], pinned: [FEATURE], only: [] }));
    await vi.waitFor(() =>
      expect(backend.log).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ pinnedRefs: [FEATURE] }), 0, PAGE_SIZE, expect.any(AbortSignal)),
    );

    await openBranchMenu(root, 'feature');
    expect(menuItem('Unpin from the left')).toBeDefined();
    menuItem('Unpin from the left')?.click();

    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [], pinned: [], only: [] }));
  });

  it('een verborgen branch wordt niet ook vastgepind, en vastpinnen haalt hem uit de verborgen', async () => {
    backend.graphView.mockResolvedValue({ hidden: [FEATURE], pinned: [], only: [] });

    const root = await render();

    await vi.waitFor(() => expect(chip(root)).not.toBeNull());
    await openBranchMenu(root, 'main');
    menuItem('Pin to the left')?.click();

    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [FEATURE], pinned: ['refs/heads/main'], only: [] }));
  });

  it('toont een vastgepinde branch met een icoon op zijn label en een chip met Unpin all', async () => {
    backend.graphView.mockResolvedValue({ hidden: [], pinned: ['refs/heads/main'], only: [] });

    const root = await render();
    const view = (): HTMLElement | null => root.querySelector<HTMLElement>('[aria-label="Graph view"]');

    await vi.waitFor(() => expect(view()?.textContent).toContain('Pinned main'));
    expect(root.querySelector('[data-ref="main"] .ref__pin')).not.toBeNull();
    expect(root.querySelector('[data-ref="feature"] .ref__pin')).toBeNull();

    [...(view()?.querySelectorAll('button') ?? [])].find((b) => b.textContent?.trim() === 'Unpin all')?.click();

    await vi.waitFor(() => expect(backend.setGraphView).toHaveBeenLastCalledWith(REPOSITORY.root, { hidden: [], pinned: [], only: [] }));
    await vi.waitFor(() => expect(view()).toBeNull());
  });

  it('zegt na Show only this welke branches nog zichtbaar zijn', async () => {
    backend.graphView.mockResolvedValue({ hidden: [], pinned: [], only: [FEATURE, 'refs/heads/main'] });

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[aria-label="Graph view"]')?.textContent).toContain('Only feature, main shown'));
  });

  it('geeft een rechtsklik op een commit nog steeds het menu van de commit', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="bbbbbbb2"]')).not.toBeNull());
    root.querySelector('[data-hash="bbbbbbb2"] .commit__hash')?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));

    await vi.waitFor(() => expect(menuItem('Copy hash')).toBeDefined());
    expect(menuItem('Show only this')).toBeUndefined();
  });
});
