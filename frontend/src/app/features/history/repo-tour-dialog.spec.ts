import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { tour } from '../../testing/fake-tour';
import { showRepoTour } from './repo-tour-dialog';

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
});
