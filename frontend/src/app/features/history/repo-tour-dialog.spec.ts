import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { tour, tourDir, tourMapStatus, tourProposal } from '../../testing/fake-tour';
import { allowHeavySpec } from '../../testing/heavy-spec';
import { showRepoTour } from './repo-tour-dialog';

// Zwaar: een dialoog met lazy chunks en veel DOM in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('RepoTourDialog', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(async () => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
  });

  async function open(): Promise<HTMLElement> {

    void showRepoTour(TestBed.inject(Dialog));

    return vi.waitFor(() => {
      const found = document.querySelector<HTMLElement>('.tour');

      expect(found?.textContent).toContain('docs/');

      return found as HTMLElement;
    });
  }

  function button(root: HTMLElement, label: string): HTMLButtonElement {

    const found = Array.from(root.querySelectorAll('button')).find((item) => item.textContent?.trim() === label);

    expect(found).toBeDefined();

    return found as HTMLButtonElement;
  }

  it('zegt dat het uit de geschiedenis komt en noemt de commit en de datum', async () => {
    const root = await open();

    expect(root.textContent).toContain('can differ from');
    expect(root.textContent).toContain('f0e1d2c');
    expect(root.textContent).toContain('Tidy up');
    expect(root.textContent).toContain('2026-11-22');
    expect(backend.repositoryTour).toHaveBeenCalledWith(REPOSITORY.root, { months: 12, maxCommits: 0 });
  });

  it('toont de mappen met hotspots, paren, en een submap na klikken', async () => {
    const root = await open();

    expect(root.textContent).toContain('src/');
    expect(root.textContent).toContain('engine.go');
    expect(root.textContent).toContain('Folders that often change together');
    expect(root.querySelectorAll('.tour__child').length).toBe(0);

    button(root, '▸').click();

    await vi.waitFor(() => expect(root.querySelectorAll('.tour__child').length).toBe(1));
    expect(root.textContent).toContain('src/core/');
  });

  it('gaat met een klik op een map naar de commits van die map', async () => {
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await open();

    button(root, 'docs/').click();

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/history'));
    expect(TestBed.inject(HistoryStore).query().path).toBe('docs');
  });

  it('kopieert de Markdown', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await open();

    button(root, 'Copy as Markdown').click();

    expect(copy).toHaveBeenCalledWith(tour().markdown);
  });

  it('telt opnieuw met een ander venster', async () => {
    const root = await open();
    const select = root.querySelector<HTMLSelectElement>('select') as HTMLSelectElement;

    select.value = '24';
    select.dispatchEvent(new Event('change'));

    await vi.waitFor(() => expect(backend.repositoryTour).toHaveBeenLastCalledWith(REPOSITORY.root, { months: 24, maxCommits: 0 }));
  });

  it('geeft ook de bestanden in de root een History-knop', async () => {
    backend.repositoryTour.mockReturnValue(operation(tour({ dirs: [tourDir({ path: 'docs' }), tourDir({ path: '.' })] })));
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await open();

    button(root, '(root files)').click();

    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/history'));
    expect(TestBed.inject(HistoryStore).query().path).toBe('.');
  });

  it('meldt dat de kaart in ARCHITECTURE.md verouderd is, en biedt een nieuw voorstel aan', async () => {
    backend.tourMapStatus.mockResolvedValue(tourMapStatus({ exists: true, hasMap: true, stale: true, commit: 'abcdef0123', date: '2026-09-01', behind: 72 }));
    const root = await open();

    await vi.waitFor(() => expect(root.textContent).toContain('It is out of date.'));
    expect(root.textContent).toContain('2026-09-01');
    expect(root.textContent).toContain('72 commits ago');

    button(root, 'Propose an update').click();

    await vi.waitFor(() => expect(backend.proposeTourMap).toHaveBeenCalledWith(REPOSITORY.root, { months: 12, maxCommits: 0 }));
  });

  it('zwijgt over een kaart die niet verouderd is', async () => {
    backend.tourMapStatus.mockResolvedValue(tourMapStatus({ exists: true, hasMap: true, stale: false, commit: 'abcdef0123', date: '2026-11-20' }));
    const root = await open();

    await vi.waitFor(() => expect(backend.tourMapStatus).toHaveBeenCalled());
    expect(root.textContent).not.toContain('out of date');
  });

  it('toont het voorstel voor ARCHITECTURE.md als diff, zegt dat de app niet schrijft, en kopieert hem', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const root = await open();

    button(root, 'Propose for ARCHITECTURE.md').click();

    await vi.waitFor(() => expect(root.querySelector('.tour__diff')?.textContent).toContain('+++ b/ARCHITECTURE.md'));
    expect(root.textContent).toContain('The app does not write ARCHITECTURE.md');

    button(root, 'Copy diff').click();

    expect(copy).toHaveBeenCalledWith(tourProposal().diff);
  });

  it('zegt dat ARCHITECTURE.md de kaart al heeft als er niets te veranderen is', async () => {
    backend.proposeTourMap.mockReturnValue(operation(tourProposal({ diff: '' })));
    const root = await open();

    button(root, 'Propose for ARCHITECTURE.md').click();

    await vi.waitFor(() => expect(root.textContent).toContain('already has this map'));
    expect(root.querySelector('.tour__diff')).toBeNull();
  });

  it('vat samen via de preview en toont alleen wat Claude teruggeeft', async () => {
    backend.sendTour.mockReturnValue(operation({ overview: 'Most work is in src.', folders: [{ path: 'src', note: 'The engine lives here.' }] }));
    const root = await open();

    button(root, 'Summarize with Claude').click();

    await vi.waitFor(() => expect(root.textContent).toContain('Most work is in src.'));
    expect(root.textContent).toContain('The engine lives here.');
    expect(backend.previewTour).toHaveBeenCalledWith(REPOSITORY.root);
    expect(backend.sendTour).toHaveBeenCalledWith(REPOSITORY.root, 'p3', []);
  });

  it('verstuurt niets als de preview wordt gesloten', async () => {
    backend.previewTour.mockResolvedValue({
      prompt: { id: 'p3', function: 'tour', label: 'tour', model: 'm', provider: 'claude', destination: 'api.anthropic.com', remote: false, system: 'Orient.', parts: [] },
      confirm: true,
    });
    const root = await open();

    button(root, 'Summarize with Claude').click();
    await vi.waitFor(() => expect(backend.previewTour).toHaveBeenCalled());
    await TestBed.inject(ApplicationRef).whenStable();
    const cancel = await vi.waitFor(() => {
      const found = Array.from(document.querySelectorAll('button')).find((item) => item.textContent?.trim() === 'Cancel' && item.closest('app-sent-dialog'));

      expect(found).toBeDefined();

      return found as HTMLButtonElement;
    });

    cancel.click();

    await vi.waitFor(() => expect(backend.discardPreview).toHaveBeenCalledWith('p3'));
    expect(backend.sendTour).not.toHaveBeenCalled();
  });

  it('toont de bestanden die met een hotspot veranderen, en haalt ze maar één keer op', async () => {
    backend.fileCoChange.mockResolvedValue([{ path: 'src/engine_test.go', commits: 7 }]);
    const root = await open();
    const toggle = root.querySelector<HTMLButtonElement>('[aria-label="Files that change with src/engine.go"]') as HTMLButtonElement;

    toggle.click();

    await vi.waitFor(() => expect(root.textContent).toContain('engine_test.go (7)'));
    expect(backend.fileCoChange).toHaveBeenCalledWith(REPOSITORY.root, 'src/engine.go');

    toggle.click();

    await vi.waitFor(() => expect(root.textContent).not.toContain('engine_test.go'));
    expect(backend.fileCoChange).toHaveBeenCalledTimes(1);
  });
});
