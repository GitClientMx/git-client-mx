import { TestBed } from '@angular/core/testing';

import { ChangesStore } from '../../core/state/changes-store';
import { DiffToolPreference } from '../../core/state/diff-tool-preference';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ConflictKind } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
import { ConflictPanel } from './conflict-panel';

describe('ConflictPanel: Open in merge tool', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    localStorage.clear();
    backend = createFakeBackend();
    backend.status.mockResolvedValue(status([file('a.txt', { conflict: ConflictKind.ConflictBothModified })], undefined, runningOperation()));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    // jsdom rekent geen layout uit; CodeMirror meet tekst via een Range.
    Range.prototype.getClientRects = (): DOMRectList => {
      const empty: DOMRect[] = [];

      return Object.assign(empty, { item: () => null });
    };
    Range.prototype.getBoundingClientRect = (): DOMRect => new DOMRect();
  });

  afterEach(() => document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = '')));

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);
    TestBed.tick();
    await TestBed.inject(ChangesStore).refresh();

    const fixture = TestBed.createComponent(ConflictPanel);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(backend.conflictFile).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt'));
    await fixture.whenStable();

    return root;
  }

  function menuItem(label: string): HTMLButtonElement | undefined {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')].find(
      (b) => b.querySelector(':scope > span')?.textContent?.trim() === label,
    );
  }

  /** Open in merge tool staat in het menu ⋯ van het bestand. */
  async function openMergeTool(root: HTMLElement): Promise<void> {

    await vi.waitFor(() => expect(root.querySelector('[aria-label="More for this file"]')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('[aria-label="More for this file"]')?.click();
    await vi.waitFor(() => expect(menuItem('Open in merge tool…')).toBeDefined());
    menuItem('Open in merge tool…')?.click();
  }

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  it('vraagt eerst om een tool als er geen is gekozen', async () => {
    const root = await render();

    await openMergeTool(root);

    await vi.waitFor(() => expect(root.textContent).toContain('Choose a merge tool under Settings first.'));
    expect(backend.openMergeTool).not.toHaveBeenCalled();
  });

  it('bewaart het resultaat pas na "Use the result"', async () => {
    TestBed.inject(DiffToolPreference).tool.set('meld');
    backend.openMergeTool.mockResolvedValue({ changed: true, text: 'een\nopgelost\ndrie\n', markersLeft: false });
    const root = await render();

    await openMergeTool(root);

    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Use the result?'));
    expect(backend.openMergeTool).toHaveBeenCalledWith(REPOSITORY.root, expect.stringContaining('meld'), 'a.txt');
    expect(backend.saveConflict).not.toHaveBeenCalled();

    button(document.querySelector('.confirm') ?? document, 'Use the result')?.click();

    await vi.waitFor(() => expect(backend.saveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', 'een\nopgelost\ndrie\n'));
  });

  it('laat het bestand staan als de gebruiker het resultaat niet wil', async () => {
    TestBed.inject(DiffToolPreference).tool.set('meld');
    backend.openMergeTool.mockResolvedValue({ changed: true, text: 'x\n', markersLeft: false });
    const root = await render();

    await openMergeTool(root);
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Use the result?'));
    button(document.querySelector('.confirm') ?? document, 'Cancel')?.click();

    await vi.waitFor(() => expect(document.querySelector('.confirm')).toBeNull());
    expect(backend.saveConflict).not.toHaveBeenCalled();
  });

  it('vraagt niets als de tool niets veranderde', async () => {
    TestBed.inject(DiffToolPreference).tool.set('meld');
    backend.openMergeTool.mockResolvedValue({ changed: false, text: '', markersLeft: true });
    const root = await render();

    await openMergeTool(root);

    await vi.waitFor(() => expect(root.textContent).toContain('The merge tool made no changes'));
    expect(document.querySelector('.confirm')).toBeNull();
    expect(backend.saveConflict).not.toHaveBeenCalled();
  });

  it('toont de fout als de tool faalt, en bewaart niets', async () => {
    TestBed.inject(DiffToolPreference).tool.set('meld');
    backend.openMergeTool.mockRejectedValue(new AppError('tool_failed', 'exit status 3'));
    const root = await render();

    await openMergeTool(root);

    await vi.waitFor(() => expect(lastErrorText()).toContain('The merge tool ended with an error'));
    expect(root.querySelector('[role="alert"]')).toBeNull();
    expect(backend.saveConflict).not.toHaveBeenCalled();
  });
});
