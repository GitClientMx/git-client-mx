import { DialogRef } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AgentShare, Origin } from '../../core/wails/backend';
import { createFakeBackend, details, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { AgentShareDialog, sharePercent } from './agent-share-dialog';
import { HistoryPage } from './history-page';
import { originLabel } from './origin-mark';

const ORIGIN: Origin = { agent: 'Claude Code', model: 'claude-opus-4', time: new Date('2026-11-21T09:30:00Z'), request: '' };

const SHARE: AgentShare = {
  dir: '',
  rows: [
    { path: 'src', folder: true, lines: 200, agentLines: 150, written: 300 },
    { path: 'README.md', folder: false, lines: 10, agentLines: 0, written: 0 },
  ],
  lines: 210,
  agentLines: 150,
  written: 300,
  commits: 4,
  truncated: false,
};

describe('Herkomst van commits', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend), { provide: DialogRef, useValue: { close: vi.fn() } }] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('noemt agent en model, en laat het model weg als het onbekend is', () => {
    expect(originLabel(ORIGIN)).toBe('Written by Claude Code (claude-opus-4)');
    expect(originLabel({ ...ORIGIN, model: '' })).toBe('Written by Claude Code');
  });

  it('geeft een badge in Historie aan commits uit een agent-worktree, en alleen aan die', async () => {
    backend.log.mockResolvedValue(page([entry('aaaaaaa1', { origin: ORIGIN }), entry('bbbbbbb2')]));
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);

    await vi.waitFor(() => expect(backend.log).toHaveBeenCalled());
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('[data-hash="aaaaaaa1"] app-origin-mark')).not.toBeNull());
    expect(root.querySelector('[data-hash="aaaaaaa1"] app-origin-mark')?.getAttribute('title')).toBe('Written by Claude Code (claude-opus-4)');
    expect(root.querySelector('[data-hash="bbbbbbb2"] app-origin-mark')).toBeNull();
  });

  it('toont de herkomst in de details, met de opdracht alleen als die er is', async () => {
    backend.log.mockResolvedValue(page([entry('aaaaaaa1', { origin: ORIGIN })]));
    backend.commitDetails.mockResolvedValue({ ...details('aaaaaaa1'), origin: { ...ORIGIN, request: 'Fix de retry' } });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('[data-hash="aaaaaaa1"]')).not.toBeNull());
    root.querySelector<HTMLElement>('[data-hash="aaaaaaa1"] .commit__subject')?.click();
    await vi.waitFor(() => expect(root.querySelector('section[aria-label="Origin"]')).not.toBeNull());

    const text = root.querySelector('section[aria-label="Origin"]')?.textContent ?? '';

    expect(text).toContain('Written by Claude Code (claude-opus-4)');
    expect(text).toContain('Fix de retry');
    expect(text).toContain('never pushed');
  });

  it('rekent procenten af en deelt niet door nul', () => {
    expect(sharePercent(150, 200)).toBe(75);
    expect(sharePercent(1, 3)).toBe(33);
    expect(sharePercent(0, 0)).toBe(0);
  });

  describe('het overzicht van het aandeel van agents', () => {
    async function render(): Promise<HTMLElement> {

      await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

      const fixture = TestBed.createComponent(AgentShareDialog);

      await fixture.whenStable();

      return fixture.nativeElement as HTMLElement;
    }

    it('toont per map het aandeel en wat er nog van staat, en gaat een map in met een klik', async () => {
      backend.agentShare.mockResolvedValue(SHARE);

      const root = await render();

      await vi.waitFor(() => expect(root.querySelector('.share__table')).not.toBeNull());
      expect(backend.agentShare).toHaveBeenCalledWith(REPOSITORY.root, '');

      const cells = [...(root.querySelector('tbody tr')?.querySelectorAll('td') ?? [])].map((cell) => cell.textContent?.trim());

      expect(cells).toEqual(['src/', '75%', '300', '150 (50%)']);
      expect(root.querySelector('.share__total')?.textContent).toContain('150 of 210 lines (71%)');

      backend.agentShare.mockResolvedValue({ ...SHARE, dir: 'src', rows: [] });
      root.querySelector<HTMLElement>('.share__folder')?.click();
      await vi.waitFor(() => expect(backend.agentShare).toHaveBeenLastCalledWith(REPOSITORY.root, 'src'));
    });

    it('zegt dat er nog niets is zonder commits met een herkomst', async () => {
      const root = await render();

      await vi.waitFor(() => expect(root.querySelector('.share__empty')).not.toBeNull());
      expect(root.querySelector('.share__table')).toBeNull();
    });

    it('bewaart de keuze voor de opdracht, standaard uit', async () => {
      const root = await render();
      const box = root.querySelector<HTMLInputElement>('input[type="checkbox"]');

      await vi.waitFor(() => expect(backend.provenanceRequestIncluded).toHaveBeenCalledWith(REPOSITORY.root));
      expect(box?.checked).toBe(false);

      box?.click();
      await vi.waitFor(() => expect(backend.setProvenanceRequestIncluded).toHaveBeenCalledWith(REPOSITORY.root, true));
    });
  });
});
