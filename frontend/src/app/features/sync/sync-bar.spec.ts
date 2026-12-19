import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { ToastStore } from '../../core/state/toast-store';
import { AppError } from '../../core/wails/app-error';
import { PullOutcome, PullStrategy, SyncOperation } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { lastErrorToast } from '../../testing/toasts';
import { SyncBar } from './sync-bar';
import { resultText } from './sync-steps';
import { SyncError } from './sync-error';

const ROOT = REPOSITORY.root;

describe('SyncBar', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue({ ...status([]), upstream: 'origin/main', ahead: 1, behind: 2 });
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(ROOT);

    const fixture = TestBed.createComponent(SyncBar);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelector('.sync__count')?.textContent).toBe('2'));

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement {

    const found = Array.from(scope.querySelectorAll('button')).find((b) => b.textContent?.replace(/\s+/g, ' ').trim().startsWith(label));

    if (found === undefined) {
      throw new Error(`geen knop ${label}`);
    }

    return found;
  }

  it('toont hoeveel commits er binnenkomen en uitgaan', async () => {
    const root = await render();

    // Het icoon zegt de richting al; achter de knop staat alleen het aantal.
    expect(button(root, 'Pull').querySelector('.sync__count')?.textContent).toBe('2');
    // Het aantal uitgaande staat in een eigen deel naast Push: dat opent wat er meegaat.
    expect(root.querySelector('.sync__more .sync__count')?.textContent).toBe('1');
    expect(root.querySelector('.sync__more')?.getAttribute('aria-label')).toBe('What goes out: 1 commit');
  });

  it('vraagt bij een divergente pull merge of rebase, en pullt met de keuze', async () => {
    backend.pull.mockReturnValueOnce(operation(PullOutcome.$zero, new AppError('needs_strategy', '')));
    const root = await render();

    button(root, 'Pull').click();
    await vi.waitFor(() => expect(document.body.textContent).toContain('have diverged'));
    expect(document.body.textContent).toContain('You have 1 local commit; the remote has 2 new commits.');

    button(document.body, 'Rebase').click();

    await vi.waitFor(() => expect(backend.pull).toHaveBeenLastCalledWith(ROOT, PullStrategy.PullRebase, false));
    await vi.waitFor(() => expect(root.textContent).toContain('Updated'));
  });

  it('opent Publish to… als er geen remote is om naar te pushen', async () => {
    backend.push.mockReturnValueOnce(operation(undefined, new AppError('no_remote', '')));
    const root = await render();

    button(root, 'Push').click();

    await vi.waitFor(() => expect(document.querySelector('.publish')).not.toBeNull());
    expect(root.querySelector('.status__failed')).toBeNull();
  });

  it('meldt een geweigerde push kort, met de melding in een toast', async () => {
    backend.push.mockReturnValueOnce(operation(undefined, new AppError('push_rejected', 'rejected: main -> main (fetch first)')));
    const root = await render();
    const notice = TestBed.createComponent(SyncError);

    button(root, 'Push').click();

    await vi.waitFor(() => expect(root.querySelector('.status__failed')?.textContent).toBe('✕ Push failed'));
    await notice.whenStable();

    const toast = lastErrorToast();

    expect(toast?.title).toContain('Pull first');
    expect(toast?.detail).toBe('rejected: main -> main (fetch first)');
    expect((notice.nativeElement as HTMLElement).textContent?.trim()).toBe('');

    // Dismiss in de statusbalk vergeet de fout, zoals Close in de oude balk.
    TestBed.inject(ToastStore).dismiss(toast?.id ?? -1);
    await vi.waitFor(() => expect(root.querySelector('.status__failed')).toBeNull());
    expect(lastErrorToast()).toBeUndefined();
  });

  it('zegt na een push wat er meeging en waarheen, met de streepjes van git vol', async () => {
    const root = await render();

    button(root, 'Push').click();

    await vi.waitFor(() => expect(root.querySelector('.status__result')?.textContent).toBe('✓ Pushed 1 commit to origin/main'));
    expect(root.querySelectorAll('.status--passed .seg--passed')).toHaveLength(4);
  });

  it('heeft een korte melding per uitkomst', () => {
    expect(resultText({ operation: SyncOperation.SyncFetch, outcome: 'done' })).toBe('Fetched');
    expect(resultText({ operation: SyncOperation.SyncPush, outcome: 'done' })).toBe('Pushed');
    expect(resultText({ operation: SyncOperation.SyncPull, outcome: PullOutcome.PullUpToDate })).toBe('Up to date');
    expect(resultText({ operation: SyncOperation.SyncPull, outcome: PullOutcome.PullMerged })).toBe('Merged');
  });

  it('toont onder het aantal op Push wat er meegaat, en pusht vandaar', async () => {
    backend.outgoing.mockResolvedValue({
      branch: 'main',
      upstream: 'origin/main',
      remote: 'origin',
      base: 'b'.repeat(40),
      behind: 0,
      commits: [
        { hash: 'a'.repeat(40), parents: ['b'.repeat(40)], subject: 'Eerste wijziging', authorName: 'Ann', when: new Date(), added: 3, deleted: 1, files: 1, signed: false, agent: false },
      ],
      truncated: false,
      files: [{ path: 'src/a.ts', added: 3, deleted: 1, binary: false }],
      added: 3,
      deleted: 1,
      secrets: [],
      secretsPartial: false,
    });
    const root = await render();

    root.querySelector<HTMLButtonElement>('.sync__more')?.click();
    await vi.waitFor(() => expect(root.querySelector('.pop__title')?.textContent).toContain('1 commit goes to origin/main'));
    expect(root.querySelector('.pop__subject')?.textContent).toBe('Eerste wijziging');
    expect([...root.querySelectorAll('.pop__chips .chip')].map((chip) => chip.textContent?.trim())).toEqual(['✓ Fast-forward', '✓ No secrets', 'Not signed']);

    button(root.querySelector('.pop') as HTMLElement, 'Push 1 commit').click();
    await vi.waitFor(() => expect(backend.push).toHaveBeenCalledWith(ROOT));
    await vi.waitFor(() => expect(root.querySelector('.pop')).toBeNull());
  });
});
