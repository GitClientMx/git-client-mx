import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { lfsPatternFor, openLfsPatterns } from './lfs-patterns-dialog';

describe('lfsPatternFor', () => {
  it('stelt de extensie voor, en zonder extensie het bestand zelf', () => {
    expect(lfsPatternFor('art/cover.PSD')).toBe('*.PSD');
    expect(lfsPatternFor('assets/blob')).toBe('assets/blob');
    expect(lfsPatternFor('a.b/.env')).toBe('a.b/.env');
  });
});

describe('LfsPatternsDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function open(file = ''): Promise<void> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    openLfsPatterns(TestBed.inject(Dialog), file);
    await vi.waitFor(() => expect(button('Track')).toBeDefined());
  }

  function button(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('app-lfs-patterns-dialog button')].find((b) => b.textContent?.trim() === label);
  }

  function type(value: string): void {

    const input = document.querySelector<HTMLInputElement>('#lfs-pattern');

    if (input !== null) {
      input.value = value;
      input.dispatchEvent(new Event('input'));
    }
  }

  it('toont de patronen en haalt er een weg', async () => {
    backend.lfsPatterns.mockResolvedValue(['*.psd']);
    await open();

    await vi.waitFor(() => expect(button('Untrack')).toBeDefined());
    button('Untrack')?.click();

    await vi.waitFor(() => expect(backend.lfsUntrack).toHaveBeenCalledWith(REPOSITORY.root, '*.psd'));
  });

  it('volgt de extensie als patroon, en het bestand zelf letterlijk', async () => {
    await open('art/big [1].bin');

    await vi.waitFor(() => expect(button('Track')?.disabled).toBe(false));
    button('Track')?.click();
    await vi.waitFor(() => expect(backend.lfsTrack).toHaveBeenLastCalledWith(REPOSITORY.root, '*.bin', false));

    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#lfs-pattern')?.value).toBe(''));
    type('art/big [1].bin');
    await vi.waitFor(() => expect(button('Track')?.disabled).toBe(false));
    button('Track')?.click();
    await vi.waitFor(() => expect(backend.lfsTrack).toHaveBeenLastCalledWith(REPOSITORY.root, 'art/big [1].bin', true));
  });

  it('zegt waarom volgen niet kon', async () => {
    backend.lfsTrack.mockRejectedValueOnce(new AppError('lfs_refused', 'run "git lfs install" once'));
    await open('a.psd');

    await vi.waitFor(() => expect(button('Track')?.disabled).toBe(false));
    button('Track')?.click();

    await vi.waitFor(() => expect(document.querySelector('.dialog__error')?.textContent).toContain('git lfs install'));
  });
});
