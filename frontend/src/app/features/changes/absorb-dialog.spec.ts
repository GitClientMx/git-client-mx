import { ApplicationRef } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { AbsorbPlan, ChangeKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { CommitPanel } from './commit-panel';

const HEAD = 'f'.repeat(40);
const TWO = 'b'.repeat(40);
const THREE = 'c'.repeat(40);

function plan(overrides: Partial<AbsorbPlan> = {}): AbsorbPlan {

  return {
    head: HEAD,
    hunks: [
      { path: 'a.txt', header: '@@ -5,1 +5,1 @@', target: TWO, subject: 'Fix the header', pushed: false, reason: '' },
      { path: 'a.txt', header: '@@ -25,1 +25,1 @@', target: THREE, subject: 'Add the footer', pushed: false, reason: '' },
      { path: 'new.txt', header: '', target: '', subject: '', pushed: false, reason: 'a new, deleted, renamed or binary file cannot be matched to a commit' },
    ],
    ...overrides,
  };
}

describe('Absorb…', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified })]));
    backend.absorbPlan.mockResolvedValue(plan());
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(CommitPanel);

    await fixture.whenStable();

    return fixture.nativeElement as HTMLElement;
  }

  /**
   * Kiest Into: Earlier… en daar "Each line to where it came from", en geeft de knop van het
   * paneel. Kan Earlier… niet, dan die keuze zelf (uit).
   */
  function absorbButton(root: HTMLElement): HTMLButtonElement {

    const earlier = [...root.querySelectorAll<HTMLButtonElement>('.segmented__option')].find((b) => b.textContent?.includes('Earlier')) as HTMLButtonElement;

    if (earlier.disabled) {
      return earlier;
    }

    earlier.click();
    TestBed.tick();
    root.querySelectorAll<HTMLInputElement>('input[name="commit-earlier"]')[0].click();
    TestBed.tick();

    return root.querySelector<HTMLButtonElement>('.commit__button') as HTMLButtonElement;
  }

  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.cdk-dialog-container');
  }

  function confirmButton(): HTMLButtonElement | undefined {

    return [...(dialog()?.querySelectorAll<HTMLButtonElement>('.dialog__actions button') ?? [])].find((b) => b.textContent?.trim() === 'Absorb');
  }

  async function opened(): Promise<void> {

    await vi.waitFor(async () => {
      await TestBed.inject(ApplicationRef).whenStable();
      expect(confirmButton()).toBeDefined();
    });
  }

  it('is uit zolang er niets gestaged is', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]));

    const root = await render();

    expect(absorbButton(root).disabled).toBe(true);
  });

  it('toont per commit welke hunks erin opgaan en wat blijft staan, en neemt ze dan op', async () => {
    const root = await render();

    absorbButton(root).click();
    await opened();

    const text = dialog()?.textContent ?? '';
    expect(text).toContain('Fix the header');
    expect(text).toContain('Add the footer');
    expect(text).toContain('new.txt');
    expect(text).toContain('cannot be matched to a commit');
    expect(text).not.toContain('force push');

    confirmButton()?.click();
    await vi.waitFor(() => expect(backend.absorb).toHaveBeenCalledWith(REPOSITORY.root, HEAD, false));
  });

  it('vraagt om bevestiging als een commit al gepusht is', async () => {
    backend.absorbPlan.mockResolvedValue(
      plan({ hunks: [{ path: 'a.txt', header: '@@ -5,1 +5,1 @@', target: TWO, subject: 'Fix the header', pushed: true, reason: '' }] }),
    );
    const root = await render();

    absorbButton(root).click();
    await opened();

    expect(dialog()?.textContent).toContain('force push');
    expect(confirmButton()?.disabled).toBe(true);

    dialog()?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    await vi.waitFor(() => expect(confirmButton()?.disabled).toBe(false));
    confirmButton()?.click();

    await vi.waitFor(() => expect(backend.absorb).toHaveBeenCalledWith(REPOSITORY.root, HEAD, true));
  });

  it('laat niets opnemen als geen enkele hunk een commit heeft', async () => {
    backend.absorbPlan.mockResolvedValue(plan({ hunks: [plan().hunks[2]] }));
    const root = await render();

    absorbButton(root).click();
    await opened();

    expect(dialog()?.textContent).toContain('None of the staged changes can be matched');
    expect(confirmButton()?.disabled).toBe(true);
  });

  it('opent de dialoog niet als het plan niet lukte', async () => {
    backend.absorbPlan.mockRejectedValue(new AppError('nothing_to_commit', ''));

    const root = await render();

    absorbButton(root).click();
    await vi.waitFor(() => expect(backend.absorbPlan).toHaveBeenCalled());

    expect(dialog()).toBeNull();
    expect(backend.absorb).not.toHaveBeenCalled();
  });
});
