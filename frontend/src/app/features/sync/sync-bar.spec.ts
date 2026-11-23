import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { PullOutcome, PullStrategy, SyncOperation } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { resultText, SyncBar } from './sync-bar';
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
    expect(button(root, 'Push').querySelector('.sync__count')?.textContent).toBe('1');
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

  it('meldt een geweigerde push kort, met de melding in de foutbalk', async () => {
    backend.push.mockReturnValueOnce(operation(undefined, new AppError('push_rejected', 'rejected: main -> main (fetch first)')));
    const root = await render();
    const banner = TestBed.createComponent(SyncError);

    button(root, 'Push').click();

    await vi.waitFor(() => expect(root.querySelector('.sync__failed')?.textContent).toBe('Failed'));
    await banner.whenStable();

    const element = banner.nativeElement as HTMLElement;

    expect(element.textContent).toContain('Pull first');
    expect(element.querySelector('.sync-error__detail')?.textContent).toBe('rejected: main -> main (fetch first)');

    button(element, 'Close').click();
    await vi.waitFor(() => expect(element.querySelector('.sync-error')).toBeNull());
    expect(root.querySelector('.sync__failed')).toBeNull();
  });

  it('heeft een korte melding per uitkomst', () => {
    expect(resultText({ operation: SyncOperation.SyncFetch, outcome: 'done' })).toBe('Fetched');
    expect(resultText({ operation: SyncOperation.SyncPush, outcome: 'done' })).toBe('Pushed');
    expect(resultText({ operation: SyncOperation.SyncPull, outcome: PullOutcome.PullUpToDate })).toBe('Up to date');
    expect(resultText({ operation: SyncOperation.SyncPull, outcome: PullOutcome.PullMerged })).toBe('Merged');
  });
});
