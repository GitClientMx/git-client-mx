import { TestBed } from '@angular/core/testing';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ChangeKind, FixupPlan } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, status } from '../../testing/fake-backend';
import { CommitPanel } from './commit-panel';

const HEAD = 'f'.repeat(40);
const OLDEST = 'a'.repeat(40);
const MIDDLE = 'b'.repeat(40);
const NEWEST = 'c'.repeat(40);

function plan(overrides: Partial<FixupPlan> = {}): FixupPlan {

  const when = new Date('2026-11-20T10:00:00Z');

  return {
    head: HEAD,
    suggested: MIDDLE,
    candidates: [
      { hash: NEWEST, subject: 'Add the footer', author: 'Test', date: when, pushed: false, lines: 0 },
      { hash: MIDDLE, subject: 'Fix the header', author: 'Test', date: when, pushed: false, lines: 2 },
      { hash: OLDEST, subject: 'Start the page', author: 'Test', date: when, pushed: true, lines: 0 },
    ],
    ...overrides,
  };
}

describe('Fix up…', () => {
  let backend: FakeBackend;

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  beforeEach(() => {
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { staged: ChangeKind.ChangeModified })]));
    backend.fixupPlan.mockResolvedValue(plan());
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
   * Kiest Into: Earlier… en daar "All into one commit you pick", en geeft de knop van het
   * paneel. Kan Earlier… niet, dan die keuze zelf (uit).
   */
  function fixupButton(root: HTMLElement): HTMLButtonElement {

    const earlier = [...root.querySelectorAll<HTMLButtonElement>('.segmented__option')].find((b) => b.textContent?.includes('Earlier')) as HTMLButtonElement;

    if (earlier.disabled) {
      return earlier;
    }

    earlier.click();
    TestBed.tick();
    root.querySelectorAll<HTMLInputElement>('input[name="commit-earlier"]')[1].click();
    TestBed.tick();

    return root.querySelector<HTMLButtonElement>('.commit__button') as HTMLButtonElement;
  }

  function dialog(): HTMLElement | null {

    return document.querySelector<HTMLElement>('.cdk-dialog-container');
  }

  function choose(): HTMLButtonElement {

    return [...(dialog()?.querySelectorAll<HTMLButtonElement>('.dialog__actions button') ?? [])].find((b) => b.textContent?.trim() === 'Fix up') as HTMLButtonElement;
  }

  it('is uit zolang er niets gestaged is', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified })]));

    const root = await render();

    expect(fixupButton(root).disabled).toBe(true);
  });

  it('kiest vooraf de commit die blame voorstelt en voegt de wijzigingen daarin samen', async () => {
    const root = await render();

    fixupButton(root).click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Fix up which commit?'));

    expect(dialog()?.querySelector<HTMLInputElement>('input[type="radio"]:checked')?.closest('label')?.textContent).toContain('Fix the header');
    expect(dialog()?.textContent).toContain('2 lines changed here');
    expect(dialog()?.textContent).not.toContain('force push');

    choose().click();
    await vi.waitFor(() => expect(backend.fixup).toHaveBeenCalledWith(REPOSITORY.root, MIDDLE, HEAD, false));
  });

  it('vraagt om bevestiging als de keuze een gepushte commit herschrijft', async () => {
    const root = await render();

    fixupButton(root).click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('Fix up which commit?'));

    // De oudste is gepusht, en alles daarna wordt herschreven.
    dialog()?.querySelectorAll<HTMLInputElement>('input[type="radio"]')[2]?.click();
    await vi.waitFor(() => expect(dialog()?.textContent).toContain('force push'));
    expect(choose().disabled).toBe(true);

    dialog()?.querySelector<HTMLInputElement>('input[type="checkbox"]')?.click();
    await vi.waitFor(() => expect(choose().disabled).toBe(false));
    choose().click();

    await vi.waitFor(() => expect(backend.fixup).toHaveBeenCalledWith(REPOSITORY.root, OLDEST, HEAD, true));
  });

  it('opent de dialoog niet als het plan niet lukte', async () => {
    backend.fixupPlan.mockRejectedValue(new AppError('nothing_to_commit', ''));

    const root = await render();

    fixupButton(root).click();
    await vi.waitFor(() => expect(backend.fixupPlan).toHaveBeenCalled());

    expect(dialog()).toBeNull();
    expect(backend.fixup).not.toHaveBeenCalled();
  });
});
