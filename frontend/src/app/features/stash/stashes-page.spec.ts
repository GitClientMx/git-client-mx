import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';

import { ChangesStore } from '../../core/state/changes-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ChangeKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, stash, status } from '../../testing/fake-backend';
import { StashesPage } from './stashes-page';

describe('StashesPage', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(backend)] });
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(StashesPage);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.textContent).not.toContain('Loading…'));
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  /** Een rechtsklik, zoals de webview hem doorgeeft. */
  function rightClick(target: Element | null | undefined): void {

    target?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
  }

  /** De labels in het open menu, zonder de uitleg eronder. */
  function menuLabels(): string[] {

    return [...document.querySelectorAll('.cdk-overlay-container .menu__item')].map((b) => b.querySelector(':scope > span')?.textContent?.trim() ?? '');
  }

  function menuItem(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find(
      (b) => b.querySelector(':scope > span')?.textContent?.trim() === label,
    );
  }

  it('legt uit wat een stash is als er geen zijn', async () => {
    const root = await render();

    expect(root.querySelector('.message')?.textContent).toContain('There are no stashes.');
    expect(button(root, 'Stash changes')?.disabled).toBe(true);
  });

  it('toont de stashes, de bestanden en de diff, en zet een stash terug', async () => {
    backend.stashes.mockResolvedValue([stash(), stash({ index: 1, hash: 'd'.repeat(40), message: 'Ouder werk', untracked: true })]);

    const root = await render();

    expect([...root.querySelectorAll('.pick__title')].map((t) => t.textContent)).toEqual(['Werk op main', 'Ouder werk']);
    await vi.waitFor(() => expect(root.querySelectorAll('.file')).toHaveLength(2));
    expect(root.querySelector('.file__badge')?.textContent).toBe('M');

    button(root, 'Pop')?.click();
    await vi.waitFor(() => expect(backend.stashApply).toHaveBeenCalledWith(REPOSITORY.root, 0, 'c'.repeat(40), true));
  });

  it('vraagt bevestiging voor weggooien', async () => {
    backend.stashes.mockResolvedValue([stash()]);

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.file')).toHaveLength(2));
    button(root, 'Drop')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__message')?.textContent).toContain('"Werk op main" is deleted, along with the 2 files in it'));
    button(document.querySelector('.confirm') as HTMLElement, 'Drop')?.click();

    await vi.waitFor(() => expect(backend.stashDrop).toHaveBeenCalledWith(REPOSITORY.root, 0, 'c'.repeat(40)));
  });

  it('zet een stash terug of gooit hem weg met een rechtsklik, en kiest hem daarbij', async () => {
    backend.stashes.mockResolvedValue([stash(), stash({ index: 1, hash: 'd'.repeat(40), message: 'Ouder werk' })]);

    const root = await render();
    const older = [...root.querySelectorAll('.pick')].find((s) => s.textContent?.includes('Ouder werk'));

    rightClick(older);
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Pop', 'Apply', 'Create branch…', 'Drop…']));
    await vi.waitFor(() => expect(root.querySelector('.pick--selected')?.textContent).toContain('Ouder werk'));

    menuItem('Apply')?.click();
    await vi.waitFor(() => expect(backend.stashApply).toHaveBeenCalledWith(REPOSITORY.root, 1, 'd'.repeat(40), false));

    // Na het terugzetten is de store even bezig; daarna kan weggooien.
    rightClick(older);
    await vi.waitFor(() => expect(menuItem('Drop…')?.disabled).toBe(false));
    menuItem('Drop…')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__message')?.textContent).toContain('"Ouder werk" is deleted'));
    button(document.querySelector('.confirm') as HTMLElement, 'Drop')?.click();

    await vi.waitFor(() => expect(backend.stashDrop).toHaveBeenCalledWith(REPOSITORY.root, 1, 'd'.repeat(40)));
  });

  it('maakt van een stash een branch met de opgegeven naam', async () => {
    backend.stashes.mockResolvedValue([stash()]);

    // De testrouter kent geen routes; we willen alleen weten dat de app erheen gaat.
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigateByUrl').mockResolvedValue(true);
    const root = await render();

    rightClick(root.querySelector('.pick'));
    await vi.waitFor(() => expect(menuItem('Create branch…')?.disabled).toBe(false));
    menuItem('Create branch…')?.click();
    await vi.waitFor(() => expect(button(document.querySelector('.prompt') as HTMLElement, 'Create branch')).toBeDefined());

    const input = document.querySelector<HTMLInputElement>('#prompt-input') as HTMLInputElement;

    input.value = ' uit-stash ';
    input.dispatchEvent(new Event('input'));
    await vi.waitFor(() => expect(button(document.querySelector('.prompt') as HTMLElement, 'Create branch')?.disabled).toBe(false));
    button(document.querySelector('.prompt') as HTMLElement, 'Create branch')?.click();

    await vi.waitFor(() => expect(backend.stashBranch).toHaveBeenCalledWith(REPOSITORY.root, 0, 'c'.repeat(40), 'uit-stash'));
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith('/changes'));
  });

  it('bergt de wijzigingen op met een omschrijving', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified }), file('b.txt', { unstaged: ChangeKind.ChangeUntracked })]));

    const root = await render();

    button(root, 'Stash changes')?.click();
    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#prompt-input')?.value).toBe('Work on main'));
    // Er is een niet-gevolgd bestand: meenemen staat aan.
    expect(document.querySelector<HTMLInputElement>('.prompt .dialog__option input')?.checked).toBe(true);
    button(document.querySelector('.prompt') as HTMLElement, 'Stash')?.click();

    await vi.waitFor(() => expect(backend.stashPush).toHaveBeenCalledWith(REPOSITORY.root, 'Work on main', true));
  });
});
