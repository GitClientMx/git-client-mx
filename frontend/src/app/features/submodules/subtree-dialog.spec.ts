import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { SubtreeAction } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { openSubtree } from './subtree-dialog';

describe('SubtreeDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  const dialog = () => document.querySelector<HTMLElement>('app-subtree-dialog');
  const submit = () => dialog()?.querySelector<HTMLButtonElement>('button[type="submit"]');

  function type(id: string, value: string): void {

    const input = dialog()?.querySelector<HTMLInputElement>(`#${id}`);

    if (input) {
      input.value = value;
      input.dispatchEvent(new Event('input'));
    }
  }

  it('stuurt de gekozen actie met map, repository en branch', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    openSubtree(TestBed.inject(Dialog));
    await vi.waitFor(() => expect(submit()?.disabled).toBe(true));

    const select = dialog()?.querySelector('select');

    if (select) {
      select.value = SubtreeAction.SubtreePush;
      select.dispatchEvent(new Event('change'));
    }

    type('subtree-prefix', 'vendor/lib');
    type('subtree-repository', ' origin ');
    type('subtree-ref', 'main');
    await vi.waitFor(() => expect(submit()?.textContent?.trim()).toBe('Push'));
    await vi.waitFor(() => expect(submit()?.disabled).toBe(false));
    expect(dialog()?.textContent).not.toContain('Squash');
    submit()?.click();

    await vi.waitFor(() =>
      expect(backend.subtree).toHaveBeenCalledWith(REPOSITORY.root, {
        action: SubtreeAction.SubtreePush,
        prefix: 'vendor/lib',
        repository: 'origin',
        ref: 'main',
        squash: false,
      }),
    );
  });
});
