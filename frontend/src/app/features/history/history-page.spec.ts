import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { RefKind } from '../../core/wails/backend';
import { createFakeBackend, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { HistoryPage } from './history-page';

describe('HistoryPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend = createFakeBackend();
    backend.log.mockResolvedValue(
      page([
        entry('aaaaaaa1', { subject: 'Nieuwste', refs: [{ name: 'main', kind: RefKind.RefBranch, current: true }] }),
        entry('bbbbbbb2', { subject: 'Daarvoor' }),
      ]),
    );
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => vi.restoreAllMocks());

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  it('toont de commits met refs en graph', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('[role="option"]').length).toBeGreaterThan(0));

    expect(root.textContent).toContain('Nieuwste');
    expect(root.querySelector('.ref--current')?.textContent?.trim()).toBe('main');
    expect(root.querySelector('app-graph-cell svg circle')).not.toBeNull();
    expect(root.textContent).toContain('2 commits');
  });

  it('kiest een commit met een klik en laadt de details', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('[data-hash="bbbbbbb2"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="bbbbbbb2"] .commit__subject')?.click();

    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenCalledWith(REPOSITORY.root, 'bbbbbbb2'));
  });

  it('kiest met de pijltjes de volgende commit', async () => {
    const root = await render();
    const list = root.querySelector<HTMLElement>('app-commit-list');

    await vi.waitFor(() => expect(root.querySelector('[data-hash]')).not.toBeNull());
    list?.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenLastCalledWith(REPOSITORY.root, 'aaaaaaa1'));
    // In de app zit er altijd een render tussen twee toetsaanslagen; die moet de nieuwe selectie doorgeven.
    await vi.waitFor(() => expect(root.querySelector('[aria-selected="true"]')?.getAttribute('data-hash')).toBe('aaaaaaa1'));

    list?.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }));
    await vi.waitFor(() => expect(backend.commitDetails).toHaveBeenLastCalledWith(REPOSITORY.root, 'bbbbbbb2'));
  });
});
