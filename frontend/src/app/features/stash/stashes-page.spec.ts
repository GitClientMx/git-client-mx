import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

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

    await vi.waitFor(() => expect(root.textContent).not.toContain('Laden…'));
    await fixture.whenStable();

    return root;
  }

  function button(scope: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...scope.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  it('legt uit wat een stash is als er geen zijn', async () => {
    const root = await render();

    expect(root.querySelector('.message')?.textContent).toContain('Er zijn geen stashes.');
    expect(button(root, 'Wijzigingen opbergen')?.disabled).toBe(true);
  });

  it('toont de stashes, de bestanden en de diff, en zet een stash terug', async () => {
    backend.stashes.mockResolvedValue([stash(), stash({ index: 1, hash: 'd'.repeat(40), message: 'Ouder werk', untracked: true })]);

    const root = await render();

    expect([...root.querySelectorAll('.stash__title')].map((t) => t.textContent)).toEqual(['Werk op main', 'Ouder werk']);
    await vi.waitFor(() => expect(root.querySelectorAll('.file')).toHaveLength(2));
    expect(root.querySelector('.file__badge')?.textContent).toBe('M');

    button(root, 'Toepassen en weggooien')?.click();
    await vi.waitFor(() => expect(backend.stashApply).toHaveBeenCalledWith(REPOSITORY.root, 0, 'c'.repeat(40), true));
  });

  it('vraagt bevestiging voor weggooien', async () => {
    backend.stashes.mockResolvedValue([stash()]);

    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.file')).toHaveLength(2));
    button(root, 'Weggooien')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm__message')?.textContent).toContain('"Werk op main" gaat weg, met de 2 bestanden erin'));
    button(document.querySelector('.confirm') as HTMLElement, 'Weggooien')?.click();

    await vi.waitFor(() => expect(backend.stashDrop).toHaveBeenCalledWith(REPOSITORY.root, 0, 'c'.repeat(40)));
  });

  it('bergt de wijzigingen op met een omschrijving', async () => {
    backend.status.mockResolvedValue(status([file('a.txt', { unstaged: ChangeKind.ChangeModified }), file('b.txt', { unstaged: ChangeKind.ChangeUntracked })]));

    const root = await render();

    button(root, 'Wijzigingen opbergen')?.click();
    await vi.waitFor(() => expect(document.querySelector<HTMLInputElement>('#prompt-input')?.value).toBe('Werk op main'));
    // Er is een niet-gevolgd bestand: meenemen staat aan.
    expect(document.querySelector<HTMLInputElement>('.prompt__check input')?.checked).toBe(true);
    button(document.querySelector('.prompt') as HTMLElement, 'Opbergen')?.click();

    await vi.waitFor(() => expect(backend.stashPush).toHaveBeenCalledWith(REPOSITORY.root, 'Werk op main', true));
  });
});
