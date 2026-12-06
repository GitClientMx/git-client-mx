import { Dialog } from '@angular/cdk/dialog';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { openIntegrityCheck } from './integrity-dialog';

describe('IntegrityDialog', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  const text = () => document.querySelector('app-integrity-dialog')?.textContent ?? '';

  it('toont de problemen die git vond', async () => {
    backend.checkIntegrity.mockReturnValue({ result: Promise.resolve({ ok: false, lines: ['missing blob abc123'], truncated: false }), cancel: vi.fn() });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    openIntegrityCheck(TestBed.inject(Dialog));

    await vi.waitFor(() => expect(text()).toContain('missing blob abc123'));
    expect(text()).toContain('Git found problems');
  });

  it('stopt git als de dialoog tijdens de controle dichtgaat', async () => {
    const cancel = vi.fn();

    backend.checkIntegrity.mockReturnValue({ result: new Promise(() => undefined), cancel });
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    openIntegrityCheck(TestBed.inject(Dialog));
    await vi.waitFor(() => expect(text()).toContain('Checking every object'));
    document.querySelector<HTMLButtonElement>('app-integrity-dialog button')?.click();

    await vi.waitFor(() => expect(cancel).toHaveBeenCalled());
  });
});
