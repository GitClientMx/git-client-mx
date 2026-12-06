import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { openReplacements } from './replacements-dialog';

describe('ReplacementsDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  const dialog = () => document.querySelector<HTMLElement>('app-replacements-dialog');
  const button = (label: string) => [...(dialog()?.querySelectorAll('button') ?? [])].find((b) => b.textContent?.trim() === label);

  function type(id: string, value: string): void {

    const input = dialog()?.querySelector<HTMLInputElement>(`#${id}`);

    if (input) {
      input.value = value;
      input.dispatchEvent(new Event('input'));
    }
  }

  it('vervangt een commit en haalt de vervanging weer weg', async () => {
    const side = (hash: string, subject: string) => ({ hash, subject });

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    openReplacements(TestBed.inject(Dialog));
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Nothing is replaced.'));

    backend.replacements.mockResolvedValue([{ original: side('a'.repeat(40), 'oud'), replacement: side('b'.repeat(40), 'beter') }]);
    type('replace-original', ' oud ');
    type('replace-with', 'HEAD');
    await vi.waitFor(() => expect(button('Replace')?.disabled).toBe(false));
    button('Replace')?.click();

    await vi.waitFor(() => expect(backend.replaceCommit).toHaveBeenCalledWith(REPOSITORY.root, 'oud', 'HEAD'));
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('beter'));

    await vi.waitFor(() => expect(button('Remove')?.disabled).toBe(false));
    button('Remove')?.click();
    await vi.waitFor(() => expect(backend.removeReplacement).toHaveBeenCalledWith(REPOSITORY.root, 'a'.repeat(40)));
  });
});
