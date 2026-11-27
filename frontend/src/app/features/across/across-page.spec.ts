import { TestBed } from '@angular/core/testing';
import { provideRouter, Router } from '@angular/router';

import { RepositoryStore } from '../../core/state/repository-store';
import { AcrossRepository, RequestItem } from '../../core/wails/backend';
import { acrossRepository, createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AcrossPage } from './across-page';

const ONE = REPOSITORY.root;
const TWO = 'C:\\projects\\two';
const THREE = 'C:\\projects\\three';
const GONE = 'C:\\projects\\gone';

function request(number: number, extra: Partial<RequestItem> = {}): RequestItem {

  return { number, url: `https://forge.example/pulls/${number}`, title: `Pull ${number}`, author: 'bob', draft: false, head: 'feature', base: 'main', updated: '', ...extra };
}

/** Een repository met alles wat de forge kan geven. */
function busy(): AcrossRepository {

  const repository = acrossRepository(ONE);

  repository.local = { branch: 'feature/x', detached: false, changes: 3, upstream: 'origin/feature/x', ahead: 2, behind: 1 };
  repository.forge = {
    ...repository.forge,
    ci: { name: 'ci', title: 'Fix the offset', branch: 'main', sha: 'abc1234def', event: 'push', state: 'failed', url: 'https://forge.example/runs/1', started: '' },
    review: [request(12, { title: 'Please review', author: 'priya' })],
    mine: [request(13, { title: 'My change', author: 'sam', draft: true })],
    issues: [{ number: 7, url: 'https://forge.example/issues/7', title: 'Crash on start', author: 'jo', comments: 0, updated: '' }],
  };

  return repository;
}

describe('AcrossPage', () => {
  let backend: FakeBackend;
  let navigate: ReturnType<typeof vi.spyOn>;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    backend.groups.mockResolvedValue([{ name: 'Work', folders: [] }]);
    backend.acrossMembers.mockResolvedValue([ONE, TWO, THREE, GONE]);
    backend.acrossRepository.mockImplementation((_group, path) => {
      switch (path) {
        case ONE:
          return Promise.resolve(busy());
        case TWO:
          return Promise.resolve(acrossRepository(TWO, { forge: { ...acrossRepository(TWO).forge, reason: 'no-token', user: '', host: 'codeberg.org' } }));
        case THREE:
          return Promise.resolve(acrossRepository(THREE, { forge: { ...acrossRepository(THREE).forge, reason: 'rate-limited' } }));
        default:
          return Promise.resolve(acrossRepository(path, { problem: 'missing', local: null }));
      }
    });
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
  });

  afterEach(() => {
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(AcrossPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelectorAll('.repo')).toHaveLength(4));
    await vi.waitFor(() => expect(root.querySelector('.repo__loading')).toBeNull());

    return root;
  }

  function card(root: HTMLElement, name: string): HTMLElement {

    return [...root.querySelectorAll<HTMLElement>('.repo')].find((candidate) => candidate.getAttribute('aria-label') === name) as HTMLElement;
  }

  it('toont de lokale stand, de CI van de hoofdbranch en de drie lijsten', async () => {
    const root = await render();
    const demo = card(root, 'demo');

    expect(demo.querySelector('.local')?.textContent).toContain('feature/x · 3 changed files · 2 ahead · 1 behind');
    expect(demo.querySelector('.ci')?.textContent).toContain('main failed');
    expect(demo.querySelector('.ci__mark')?.textContent).toBe('✕');
    expect(demo.querySelector('.repo__host')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('forge.example · sam');
    // Een regel met iets voor jou staat open, met de requests en issues zelf.
    expect(demo.classList).toContain('repo--wants');
    expect([...demo.querySelectorAll('.count')].map((count) => count.textContent?.trim())).toEqual(['1', '1', '1']);
    expect([...demo.querySelectorAll('.item__kind')].map((kind) => kind.textContent?.trim())).toEqual(['Review', 'Yours', 'Assigned']);
    expect(demo.querySelector('.item__title')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('#12 Please review');

    // Bovenaan de totalen: één review, één eigen request, één issue, en één repository met commits om te pushen.
    expect([...root.querySelectorAll('.stat__number')].map((number) => number.textContent?.trim())).toEqual(['1', '1', '1', '1']);
  });

  it('vraagt de forges bij het openen en niet nog eens uit zichzelf', async () => {
    await render();

    expect(backend.acrossMembers).toHaveBeenCalledWith('');
    expect(backend.acrossRepository).toHaveBeenCalledTimes(4);
    expect(backend.acrossRepository).toHaveBeenCalledWith('', ONE, false);

    backend.emitForgeChanged(ONE);
    await new Promise((resolve) => setTimeout(resolve, 20));

    expect(backend.acrossRepository).toHaveBeenCalledTimes(4);
  });

  it('vraagt alles opnieuw met Refresh, zonder de cache', async () => {
    const root = await render();

    [...root.querySelectorAll<HTMLButtonElement>('button')].find((button) => button.textContent?.includes('Refresh'))?.click();

    await vi.waitFor(() => expect(backend.acrossRepository).toHaveBeenCalledTimes(8));
    expect(backend.acrossRepository).toHaveBeenLastCalledWith('', GONE, true);
  });

  it('zegt bij een repository zonder token waarom er geen forge-deel is, en toont wel de lokale stand', async () => {
    const root = await render();
    const two = card(root, 'two');

    expect(two.querySelector('.local')?.textContent).toContain('main · clean');
    expect(two.querySelector('.line')?.textContent).toContain('No token for codeberg.org');
    expect(two.querySelector('.lists')).toBeNull();
  });

  it('laat RateLimited zien en houdt de lijsten die er wel zijn', async () => {
    const root = await render();
    const three = card(root, 'three');

    expect(three.querySelector('.line--warning')?.textContent).toContain('rate limited');
    // De lijsten die er zijn tellen mee: hier leeg, dus een streepje, niet een vraagteken.
    expect([...three.querySelectorAll('.count')].map((count) => count.textContent?.trim())).toEqual(['–', '–', '–']);
    expect([...card(root, 'two').querySelectorAll('.count')].map((count) => count.textContent?.trim())).toEqual(['?', '?', '?']);
  });

  it('meldt een map die niet bestaat met één duidelijke regel', async () => {
    const root = await render();
    const gone = card(root, 'gone');

    expect(gone.querySelector('.line--warning')?.textContent).toContain('This folder no longer exists.');
    expect(gone.querySelector('.local')).toBeNull();
    expect(gone.querySelector('.lists')).toBeNull();
  });

  it('opent een pull request in de tab Repository, op de lijst en bij het ding waar de klik over ging', async () => {
    const root = await render();

    card(root, 'demo').querySelector<HTMLButtonElement>('.item')?.click();

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/repository'], { queryParams: { view: 'requests', choose: 'request:12' } }));
    expect(TestBed.inject(RepositoryStore).tabs().map((tab) => tab.root)).toEqual([ONE]);
  });

  it('opent een issue en de CI op hun eigen lijst', async () => {
    const root = await render();
    const demo = card(root, 'demo');

    demo.querySelectorAll<HTMLButtonElement>('.item')[2].click();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/repository'], { queryParams: { view: 'issues', choose: 'issue:7' } }));

    demo.querySelector<HTMLButtonElement>('.ci')?.click();
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith(['/repository'], { queryParams: { view: 'runs', choose: 'run:abc1234def' } }));
  });

  it('opent de wijzigingen vanaf de lokale stand', async () => {
    const go = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await render();

    card(root, 'demo').querySelector<HTMLButtonElement>('.local')?.click();

    await vi.waitFor(() => expect(go).toHaveBeenCalledWith('/changes'));
  });

  it('wisselt van groep met de schakelaar', async () => {
    const root = await render();
    const work = (): HTMLButtonElement | undefined => [...root.querySelectorAll<HTMLButtonElement>('[role="radio"]')].find((option) => option.textContent?.trim() === 'Work');

    await vi.waitFor(() => expect(work()).toBeDefined());
    work()?.click();

    await vi.waitFor(() => expect(backend.acrossMembers).toHaveBeenLastCalledWith('Work'));
    expect(navigate).toHaveBeenCalledWith([], { queryParams: { group: 'Work' }, replaceUrl: true });
  });

  it('zegt dat er geen open repositories zijn', async () => {
    backend.acrossMembers.mockResolvedValue([]);

    const fixture = TestBed.createComponent(AcrossPage);
    const root = fixture.nativeElement as HTMLElement;

    fixture.autoDetectChanges();
    await vi.waitFor(() => expect(root.querySelector('.empty__title')?.textContent).toBe('No open repositories'));
  });
});
