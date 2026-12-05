import { Dialog } from '@angular/cdk/dialog';
import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { SyncStore } from '../../core/state/sync-store';
import { ForcePushPlan, Operation } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { forcePushWithPreview } from './force-push-dialog';

const HEAD = 'a'.repeat(40);
const THEIRS = 'b'.repeat(40);

const PLAN: ForcePushPlan = {
  branch: 'feature',
  upstream: 'origin/feature',
  head: HEAD,
  expect: THEIRS,
  ahead: 1,
  dropped: [{ hash: THEIRS, subject: 'Van Ann', authorName: 'Ann', when: new Date(), rewritten: false }],
  truncated: false,
  defaultBranch: false,
};

describe('forcePushWithPreview', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  function planned(plan: ForcePushPlan): void {

    const operation: Operation<ForcePushPlan> = { result: Promise.resolve(plan), cancel: vi.fn() };

    backend.forcePushPlan.mockReturnValue(operation);
  }

  async function open(): Promise<Promise<boolean>> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const done = forcePushWithPreview(TestBed.inject(Dialog), TestBed.inject(SyncStore), REPOSITORY.root);

    await TestBed.inject(ApplicationRef).whenStable();

    return done;
  }

  function button(): HTMLButtonElement | null {

    return document.querySelector<HTMLButtonElement>('.force .button--danger');
  }

  async function waitFor(check: () => void): Promise<void> {

    await vi.waitFor(async () => {

      await TestBed.inject(ApplicationRef).whenStable();
      check();
    });
  }

  it('pusht verloren werk pas na het vinkje, met de commits die de gebruiker zag', async () => {
    planned(PLAN);

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const done = forcePushWithPreview(TestBed.inject(Dialog), TestBed.inject(SyncStore), REPOSITORY.root);

    await waitFor(() => expect(document.querySelector('.force__state')?.textContent).toBe('Not in your branch'));
    expect(button()?.disabled).toBe(true);

    document.querySelector<HTMLInputElement>('.force input')?.click();
    await waitFor(() => expect(button()?.disabled).toBe(false));
    button()?.click();

    expect(await done).toBe(true);
    expect(backend.forcePush).toHaveBeenCalledWith(REPOSITORY.root, HEAD, THEIRS);
  });

  it('vraagt geen vinkje als alles herschreven in de branch zit', async () => {
    planned({ ...PLAN, dropped: [{ ...PLAN.dropped[0], rewritten: true }] });
    void open();

    await waitFor(() => expect(button()?.disabled).toBe(false));
    expect(document.querySelector('.force input')).toBeNull();
  });

  it('biedt niets aan als een gewone push genoeg is', async () => {
    planned({ ...PLAN, dropped: [] });
    void open();

    await waitFor(() => expect(document.querySelector('.force')?.textContent).toContain('A normal push is enough'));
    expect(button()?.disabled).toBe(true);
  });
});
