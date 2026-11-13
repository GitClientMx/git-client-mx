import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { ChangesPage } from './changes-page';

describe('ChangesPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(
      status([
        file('README.md', { staged: ChangeKind.ChangeModified }),
        file('src/a.ts', { unstaged: ChangeKind.ChangeModified }),
        file('nieuw.txt', { unstaged: ChangeKind.ChangeUntracked }),
      ]),
    );
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(ChangesPage);

    await fixture.whenStable();
    await vi.waitFor(() => expect(backend.diff).toHaveBeenCalled());
    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  // Regressie: twee Aria-listboxen in follow-modus pakten elkaar de selectie af (NG0103).
  it('rendert beide lijsten zonder dat ze om de selectie vechten', async () => {
    const errors = vi.spyOn(console, 'error');

    const root = await render();

    expect(errors).not.toHaveBeenCalled();
    expect(root.querySelectorAll('[role="option"]')).toHaveLength(3);
    expect(root.querySelector('[aria-selected="true"]')?.getAttribute('data-path')).toBe('src/a.ts');
    expect(backend.diff).toHaveBeenCalledTimes(1);
  });

  it('kiest een bestand als het de focus krijgt', async () => {
    const root = await render();
    const readme = root.querySelector<HTMLElement>('[data-path="README.md"]');

    readme?.dispatchEvent(new FocusEvent('focusin', { bubbles: true }));
    await vi.waitFor(() => expect(backend.diff).toHaveBeenLastCalledWith(REPOSITORY.root, 'README.md', '', 'staged'));
  });

  it('staget met de knop in de regel', async () => {
    const root = await render();
    const button = root.querySelector<HTMLButtonElement>('[data-path="nieuw.txt"] button[aria-label="Stagen"]');

    button?.click();

    await vi.waitFor(() => expect(backend.stage).toHaveBeenCalledWith(REPOSITORY.root, ['nieuw.txt']));
  });
});
