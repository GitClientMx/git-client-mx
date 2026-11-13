import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { PullOutcome, PullStrategy, SyncOperation } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, operation, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { resultText, SyncBar } from './sync-bar';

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

    await vi.waitFor(() => expect(root.textContent).toContain('↓2'));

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

    expect(button(root, 'Pull').textContent).toContain('↓2');
    expect(button(root, 'Push').textContent).toContain('↑1');
  });

  it('vraagt bij een divergente pull merge of rebase, en pullt met de keuze', async () => {
    backend.pull.mockReturnValueOnce(operation(PullOutcome.$zero, new AppError('needs_strategy', '')));
    const root = await render();

    button(root, 'Pull').click();
    await vi.waitFor(() => expect(document.body.textContent).toContain('uit elkaar gelopen'));
    expect(document.body.textContent).toContain('Jij hebt 1 eigen commit, de remote 2 nieuwe.');

    button(document.body, 'Rebasen').click();

    await vi.waitFor(() => expect(backend.pull).toHaveBeenLastCalledWith(ROOT, PullStrategy.PullRebase, false));
    await vi.waitFor(() => expect(root.textContent).toContain('Bijgewerkt'));
  });

  it('toont de fout van een geweigerde push', async () => {
    backend.push.mockReturnValueOnce(operation(undefined, new AppError('push_rejected', '')));
    const root = await render();

    button(root, 'Push').click();

    await vi.waitFor(() => expect(root.textContent).toContain('Doe eerst een pull'));
  });

  it('heeft een korte melding per uitkomst', () => {
    expect(resultText({ operation: SyncOperation.SyncFetch, outcome: 'done' })).toBe('Opgehaald');
    expect(resultText({ operation: SyncOperation.SyncPush, outcome: 'done' })).toBe('Gepusht');
    expect(resultText({ operation: SyncOperation.SyncPull, outcome: PullOutcome.PullUpToDate })).toBe('Al bij');
    expect(resultText({ operation: SyncOperation.SyncPull, outcome: PullOutcome.PullMerged })).toBe('Gemerged');
  });
});
