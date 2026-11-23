import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { agentWorktree, createFakeBackend, entry, FakeBackend, page, provideFakeBackend, REPOSITORY, worktree, worktreeList } from '../../testing/fake-backend';
import { HistoryPage } from './history-page';

describe('HistoryPage agent-lanes', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    localStorage.clear();
    backend = createFakeBackend();
    backend.log.mockResolvedValue(page([entry('aaaaaaa1', { subject: 'Agent werk', parents: ['bbbbbbb2'] }), entry('bbbbbbb2', { subject: 'Basis' })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.clear();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('[role="option"]').length).toBeGreaterThan(0));

    return root;
  }

  function openFilters(root: HTMLElement): void {

    root.querySelector<HTMLButtonElement>('.search__filters')?.click();
  }

  function checks(root: HTMLElement): HTMLInputElement[] {

    return [...root.querySelectorAll<HTMLInputElement>('app-agent-lane-toggles input[type="checkbox"]')];
  }

  it('toont zonder agents geen schakelaars en geen labels', async () => {
    const root = await render();

    openFilters(root);
    await vi.waitFor(() => expect(root.querySelector('.filters')).not.toBeNull());
    expect(checks(root)).toEqual([]);
    expect(root.querySelector('app-agent-label')).toBeNull();
  });

  it('zet het label bij de kop van een agent-branch en opent met een klik het dossier', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('agent-a', { head: 'aaaaaaa1', ahead: 1, locked: true })]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('app-agent-label')).not.toBeNull());

    expect(root.querySelector('app-agent-label')?.textContent).toContain('agent-a · Working');
    openFilters(root);
    await vi.waitFor(() => expect(checks(root).length).toBe(2));
    expect(checks(root).map((check) => check.parentElement?.textContent?.trim())).toEqual(['Color the branches of agents', 'Only commits of agents']);

    (root.querySelector('app-agent-label') as HTMLElement).click();

    await vi.waitFor(() => expect(backend.mergeDossier).toHaveBeenCalled());
  });

  it('laat met Only agents alleen de commits van de agent zien, en onthoudt de schakelaar Agent lanes', async () => {
    backend.worktrees.mockResolvedValue(worktreeList([worktree(), agentWorktree('agent-a', { head: 'aaaaaaa1', ahead: 1 })]));

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('app-agent-label')).not.toBeNull());

    openFilters(root);
    await vi.waitFor(() => expect(checks(root).length).toBe(2));

    checks(root)[1].click();
    await vi.waitFor(() => expect(root.querySelectorAll('[role="option"]').length).toBe(1));
    // Wat aan staat, staat als chip onder de balk.
    await vi.waitFor(() => expect(root.querySelector('.chip')?.textContent).toContain('Only agents'));

    checks(root)[0].click();
    await vi.waitFor(() => expect(root.querySelector('app-agent-label')).toBeNull());

    expect(localStorage.getItem('history-agent-lanes')).toBe('false');
  });
});
