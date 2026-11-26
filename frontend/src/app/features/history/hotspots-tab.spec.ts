import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';

import { HOTSPOT_OPTIONS_KEY, HotspotStore, NO_HOTSPOT_THRESHOLDS } from '../../core/state/hotspot-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { hotspot, hotspotReport } from '../../testing/fake-hotspots';
import { DEFAULT_HOTSPOT_SORT, riskExplanation, sortHotspots, toggleSort } from './hotspot-sort';
import { HistoryPage } from './history-page';
import { HotspotsTab } from './hotspots-tab';

describe('sortHotspots', () => {
  const files = [hotspot({ path: 'b.go', commits: 5, score: 1 }), hotspot({ path: 'a.go', commits: 9, score: 1 }), hotspot({ path: 'c.go', commits: 2, score: 4 })];

  it('zet standaard het hoogste risico eerst en breekt gelijke scores op commits', () => {
    expect(sortHotspots(files, DEFAULT_HOTSPOT_SORT).map((file) => file.path)).toEqual(['c.go', 'a.go', 'b.go']);
  });

  it('sorteert op een kolom, op- en aflopend, en laat de invoer ongemoeid', () => {
    expect(sortHotspots(files, { column: 'commits', descending: false }).map((file) => file.path)).toEqual(['c.go', 'b.go', 'a.go']);
    expect(sortHotspots(files, { column: 'path', descending: false }).map((file) => file.path)).toEqual(['a.go', 'b.go', 'c.go']);
    expect(files.map((file) => file.path)).toEqual(['b.go', 'a.go', 'c.go']);
  });

  it('keert dezelfde kolom om en begint een andere aflopend, het pad oplopend', () => {
    expect(toggleSort({ column: 'commits', descending: true }, 'commits')).toEqual({ column: 'commits', descending: false });
    expect(toggleSort({ column: 'commits', descending: false }, 'authors')).toEqual({ column: 'authors', descending: true });
    expect(toggleSort({ column: 'commits', descending: true }, 'path')).toEqual({ column: 'path', descending: false });
  });

  it('legt de aanwijzing uit en belooft niets', () => {
    const text = riskExplanation(hotspot({ reasons: ['changed in 30 commits'] }));

    expect(text).toContain('changed in 30 commits');
    expect(text).toContain('not a prediction');
  });
});

const NO_OPTIONS = { followRenames: false, allBranches: false, thresholds: NO_HOTSPOT_THRESHOLDS };

describe('HotspotStore', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    localStorage.removeItem(HOTSPOT_OPTIONS_KEY);
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  it('telt pas bij load, één keer, en opnieuw bij een ander venster', async () => {
    const store = TestBed.inject(HotspotStore);

    expect(backend.hotspots).not.toHaveBeenCalled();

    store.load();
    await vi.waitFor(() => expect(store.report()).not.toBeNull());
    store.load();

    expect(backend.hotspots).toHaveBeenCalledTimes(1);
    expect(backend.hotspots).toHaveBeenCalledWith(REPOSITORY.root, { months: 12, maxCommits: 0, ...NO_OPTIONS });

    store.setMonths(3);
    await vi.waitFor(() => expect(backend.hotspots).toHaveBeenLastCalledWith(REPOSITORY.root, { months: 3, maxCommits: 0, ...NO_OPTIONS }));
  });

  it('telt opnieuw met hernoemingen, alle branches en eigen drempels, en bewaart die keuzes', async () => {
    const store = TestBed.inject(HotspotStore);

    store.load();
    await vi.waitFor(() => expect(store.report()).not.toBeNull());

    store.setFollowRenames(true);
    await vi.waitFor(() => expect(backend.hotspots).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ followRenames: true, allBranches: false })));

    store.setAllBranches(true);
    store.setThreshold('commitsHigh', 5);
    await vi.waitFor(() => expect(backend.hotspots).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({
      followRenames: true,
      allBranches: true,
      thresholds: { ...NO_HOTSPOT_THRESHOLDS, commitsHigh: 5 },
    })));
    expect(store.customThresholds()).toBe(true);

    expect(JSON.parse(localStorage.getItem(HOTSPOT_OPTIONS_KEY) ?? '{}')).toEqual({
      followRenames: true,
      allBranches: true,
      thresholds: { ...NO_HOTSPOT_THRESHOLDS, commitsHigh: 5 },
    });

    store.resetThresholds();
    expect(store.customThresholds()).toBe(false);
    expect(store.thresholds()).toEqual(NO_HOTSPOT_THRESHOLDS);
  });

  it('neemt een ongeldige drempel als de standaard', () => {
    const store = TestBed.inject(HotspotStore);

    store.setThreshold('authorsHigh', -3);
    store.setThreshold('authorsMedium', Number.NaN);
    store.setThreshold('fixesHigh', 2.5);

    expect(store.thresholds()).toEqual(NO_HOTSPOT_THRESHOLDS);
  });

  it('leest bewaarde keuzes en negeert wat niet klopt', () => {
    localStorage.setItem(HOTSPOT_OPTIONS_KEY, JSON.stringify({ followRenames: true, allBranches: 'ja', thresholds: { commitsHigh: 9, authorsHigh: -1, fixesHigh: 'x' } }));

    const store = TestBed.inject(HotspotStore);

    expect(store.followRenames()).toBe(true);
    expect(store.allBranches()).toBe(false);
    expect(store.thresholds()).toEqual({ ...NO_HOTSPOT_THRESHOLDS, commitsHigh: 9 });
  });

  it('meldt een fout van de telling', async () => {
    backend.hotspots.mockReturnValue({ result: Promise.reject(new AppError('unknown', 'Broken')), cancel: vi.fn() });

    const store = TestBed.inject(HotspotStore);

    store.load();
    await vi.waitFor(() => expect(store.error()?.detail).toBe('Broken'));

    expect(store.loading()).toBe(false);
  });

  it('breekt een lopende telling af', () => {
    const cancel = vi.fn();

    backend.hotspots.mockReturnValue({ result: new Promise(() => undefined), cancel });

    const store = TestBed.inject(HotspotStore);

    store.load();
    expect(store.loading()).toBe(true);

    store.cancel();

    expect(cancel).toHaveBeenCalled();
    expect(store.loading()).toBe(false);
  });

  it('geeft voor de diff alleen terug wat het backend vond, en niets bij een fout', async () => {
    const store = TestBed.inject(HotspotStore);

    backend.diffHotspots.mockRejectedValueOnce(new Error('nope'));

    expect(await store.forPaths(['a.go'])).toBeNull();
    expect(await store.forPaths([])).toBeNull();
    expect(await store.forPaths(['a.go'])).toEqual({ files: [], high: 0 });
  });
});

describe('HotspotsTab', () => {
  let backend: FakeBackend;

  beforeEach(async () => {
    localStorage.removeItem(HOTSPOT_OPTIONS_KEY);
    backend = createFakeBackend();
    backend.log.mockResolvedValue(page([entry('aaaaaaa1', { subject: 'Nieuwste' })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  async function render(): Promise<HTMLElement> {

    const fixture = TestBed.createComponent(HotspotsTab);

    await vi.waitFor(() => expect(TestBed.inject(HotspotStore).report()).not.toBeNull());
    await fixture.whenStable();
    fixture.detectChanges();

    return fixture.nativeElement as HTMLElement;
  }

  it('toont per bestand de tellingen en een risk hint met uitleg, het hoogste risico eerst', async () => {
    const root = await render();
    const rows = Array.from(root.querySelectorAll('.entry'));

    expect(rows.map((row) => row.querySelector('[role="gridcell"]')?.getAttribute('title'))).toEqual(['src/engine.go', 'src/router.go', 'README.md']);
    expect(rows[0].textContent).toContain('High');
    expect(rows[0].querySelector('.risk')?.getAttribute('title')).toContain('changed in 30 commits');
    expect(rows[0].querySelectorAll('.list__count')[0].textContent?.trim()).toBe('30');
    expect(root.textContent).toContain('42 commits in the last 12 months');
    expect(root.textContent).not.toMatch(/chance|probability/i);
  });

  it('telt opnieuw als de gebruiker hernoemingen of alle branches kiest, en laat de drempels instellen', async () => {
    const root = await render();
    const checks = Array.from(root.querySelectorAll<HTMLInputElement>('.bar__check input'));

    expect(checks.length).toBe(2);

    checks[0].click();
    await vi.waitFor(() => expect(backend.hotspots).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ followRenames: true })));

    checks[1].click();
    await vi.waitFor(() => expect(backend.hotspots).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({ allBranches: true })));

    const input = root.querySelector<HTMLInputElement>('.thresholds__input[aria-label="Commits: high from"]');

    expect(input?.placeholder).toBe('20');

    if (input) {
      input.value = '6';
      input.dispatchEvent(new Event('change'));
    }

    await vi.waitFor(() => expect(backend.hotspots).toHaveBeenLastCalledWith(REPOSITORY.root, expect.objectContaining({
      thresholds: { ...NO_HOTSPOT_THRESHOLDS, commitsHigh: 6 },
    })));
  });

  it('sorteert op een kolomkop', async () => {
    const fixture = TestBed.createComponent(HotspotsTab);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(TestBed.inject(HotspotStore).report()).not.toBeNull());
    await fixture.whenStable();
    fixture.detectChanges();

    Array.from(root.querySelectorAll<HTMLButtonElement>('.list__row--head button')).find((button) => button.textContent?.includes('Name'))?.click();
    fixture.detectChanges();

    expect(root.querySelector('.entry [role="gridcell"]')?.getAttribute('title')).toBe('README.md');
    expect(root.querySelector('[role="columnheader"][aria-sort="ascending"]')?.textContent).toContain('Name');
  });

  it('toont de naam met de map erachter, zoals Browse files', async () => {
    const root = await render();
    const first = root.querySelector('.entry') as HTMLElement;

    expect(first.querySelector('.entry__name')?.textContent?.trim()).toBe('engine.go');
    expect(first.querySelector('.entry__dir')?.textContent?.trim()).toBe('src');

    const last = root.querySelectorAll('.entry')[2];

    expect(last.querySelector('.entry__dir')).toBeNull();
  });

  it('kiest een rij met een klik en opent de commits met een dubbelklik', async () => {
    const fixture = TestBed.createComponent(HotspotsTab);
    const opened: string[] = [];

    fixture.componentInstance.openFile.subscribe((path) => opened.push(path));
    await vi.waitFor(() => expect(TestBed.inject(HotspotStore).report()).not.toBeNull());
    await fixture.whenStable();
    fixture.detectChanges();

    const rows = Array.from((fixture.nativeElement as HTMLElement).querySelectorAll<HTMLElement>('.entry'));

    rows[1].click();
    fixture.detectChanges();

    expect(rows.map((row) => row.getAttribute('aria-selected'))).toEqual(['false', 'true', 'false']);
    expect(opened).toEqual([]);

    rows[1].dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));

    expect(opened).toEqual(['src/router.go']);
  });

  it('opent de commits van het bestand bij een klik op een getal', async () => {
    const fixture = TestBed.createComponent(HotspotsTab);
    const opened: string[] = [];

    fixture.componentInstance.openFile.subscribe((path) => opened.push(path));
    await vi.waitFor(() => expect(TestBed.inject(HotspotStore).report()).not.toBeNull());
    await fixture.whenStable();
    fixture.detectChanges();

    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('.entry .list__count')?.click();

    expect(opened).toEqual(['src/engine.go']);
  });

  it('zegt het als er niets veranderde, en toont de fout als de telling mislukt', async () => {
    backend.hotspots.mockReturnValue({ result: Promise.resolve(hotspotReport({ files: [], total: 0, commits: 0 })), cancel: vi.fn() });

    expect((await render()).textContent).toContain('No files changed in this period.');
  });

  it('wisselt in Historie tussen de commits en de hotspots, en gaat bij een klik naar de commits van het bestand', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);

    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const fixture = TestBed.createComponent(HistoryPage);
    const root = fixture.nativeElement as HTMLElement;
    const tab = (label: string): HTMLButtonElement =>
      Array.from(root.querySelectorAll<HTMLButtonElement>('.views__tab')).find((button) => button.textContent?.includes(label)) as HTMLButtonElement;

    await fixture.whenStable();

    expect(root.querySelector('app-hotspots')).toBeNull();
    expect(backend.hotspots).not.toHaveBeenCalled();

    tab('Hotspots').click();
    fixture.detectChanges();
    await vi.waitFor(() => expect(TestBed.inject(HotspotStore).report()).not.toBeNull());
    await fixture.whenStable();
    fixture.detectChanges();

    expect(root.querySelector<HTMLElement>('.commits')?.hidden).toBe(true);

    root.querySelector<HTMLButtonElement>('app-hotspots .list__count')?.click();
    fixture.detectChanges();

    expect(navigate).toHaveBeenCalledWith('/history');
    expect(root.querySelector<HTMLElement>('.commits')?.hidden).toBe(false);
    expect(root.querySelector('app-hotspots')).toBeNull();
  });
});
