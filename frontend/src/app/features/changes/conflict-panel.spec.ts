import { TestBed } from '@angular/core/testing';

import { AssistantStore } from '../../core/state/assistant-store';
import { ChangesStore } from '../../core/state/changes-store';
import { ConflictStore } from '../../core/state/conflict-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ConflictKind, ConflictResolution } from '../../core/wails/backend';
import { conflictFile, createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { ConflictPanel } from './conflict-panel';

describe('ConflictPanel', () => {
  let backend: FakeBackend;

  beforeEach(() => {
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

  function button(root: ParentNode, label: string): HTMLButtonElement | undefined {

    return [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === label);
  }

  function editorText(root: HTMLElement): string {

    return [...root.querySelectorAll('.cm-line')].map((line) => line.textContent).join('\n');
  }

  it('toont de drie versies van het conflict en het resultaat met markeringen', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.cm-line').length).toBeGreaterThan(0));

    expect(root.querySelector('.conflict__explanation')?.textContent).toBe('main and feature changed the same lines.');
    expect(root.querySelector('.merge-editor__position')?.textContent).toBe('Conflict 1 of 1 (line 2)');
    expect([...root.querySelectorAll('.side__text')].map((side) => side.textContent)).toEqual(['twee van main\n', 'twee\n', 'TWEE van feature\n']);
    expect(editorText(root)).toContain('<<<<<<< main');
    expect(root.querySelectorAll('.cm-conflict-marker')).toHaveLength(4);
  });

  it('lost een conflict op met een keuze en slaat het resultaat op', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.cm-line').length).toBeGreaterThan(0));
    button(root, 'Theirs')?.click();

    await vi.waitFor(() => expect(root.querySelector('.merge-editor__position')?.textContent).toBe('No conflicts left in the result'));
    expect(editorText(root)).toBe('een\nTWEE van feature\ndrie\n');

    button(root, 'Save as resolved')?.click();
    await vi.waitFor(() => expect(backend.saveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', 'een\nTWEE van feature\ndrie\n'));
  });

  it('vraagt het eerst als er nog conflicten in staan', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.cm-line').length).toBeGreaterThan(0));
    button(root, 'Save as resolved')?.click();

    await vi.waitFor(() => expect(document.querySelector('.confirm__title')?.textContent).toBe('1 conflict remains'));
    expect(backend.saveConflict).not.toHaveBeenCalled();
  });

  it('bewaart wat er getypt is als je even een ander bestand kiest', async () => {
    const root = await render();
    const store = TestBed.inject(ConflictStore);

    await vi.waitFor(() => expect(root.querySelectorAll('.cm-line').length).toBeGreaterThan(0));
    button(root, 'Both, ours first')?.click();

    TestBed.inject(ChangesStore).select(null);
    await vi.waitFor(() => expect(store.file()).toBeNull());
    TestBed.inject(ChangesStore).select({ path: 'a.txt', area: 'conflicted' });

    await vi.waitFor(() => expect(store.initialText()).toBe('een\ntwee van main\nTWEE van feature\ndrie\n'));
  });

  it('biedt bij een verwijderd bestand alleen hele keuzes', async () => {
    backend.conflictFile.mockResolvedValue(
      conflictFile('a.txt', { kind: ConflictKind.ConflictDeletedByThem, theirs: { exists: false, text: '' }, editable: false, merged: '', conflicts: 0 }),
    );

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.conflict__explanation')?.textContent).toBe('feature deleted this file, main modified it.'));
    expect(root.querySelector('app-merge-editor')).toBeNull();
    expect([...root.querySelectorAll('.conflict__actions button')].map((b) => b.textContent?.trim())).toEqual([
      'Keep version from main',
      'Delete file',
      'Mark as resolved',
    ]);

    button(root, 'Delete file')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm__title')?.textContent).toBe('Delete file?'));
    button(document.querySelector('.confirm') ?? document, 'Delete file')?.click();

    await vi.waitFor(() => expect(backend.resolveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', ConflictResolution.ResolveDelete));
  });

  it('markeert pas met markeringen erin na een tweede bevestiging', async () => {
    backend.markResolved.mockRejectedValueOnce(new AppError('markers_remaining', ''));

    const root = await render();

    button(root, 'Mark as resolved')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm__title')?.textContent).toBe('The file still contains conflict markers'));
    expect(root.querySelector('.conflict__error')).toBeNull();

    button(document.querySelector('.confirm') ?? document, 'Mark anyway')?.click();
    await vi.waitFor(() => expect(backend.markResolved).toHaveBeenLastCalledWith(REPOSITORY.root, 'a.txt', true));
  });

  it('zet een voorstel van Claude neer, met uitleg, en slaat pas op na een klik', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'twee van beide\n', explanation: 'Allebei samengevoegd.' }]);

    const root = await render();

    await vi.waitFor(() => expect(TestBed.inject(AssistantStore).hasKey()).toBe(true));
    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(root.querySelector('.conflict__claude li')?.textContent).toBe('Allebei samengevoegd.'));
    expect(backend.suggestResolution).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', expect.stringContaining('<<<<<<< main'), 'main', 'feature');
    expect(editorText(root)).toBe('een\ntwee van beide\ndrie\n');
    expect(backend.saveConflict).not.toHaveBeenCalled();

    button(root, 'Save as resolved')?.click();
    await vi.waitFor(() => expect(backend.saveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', 'een\ntwee van beide\ndrie\n'));
  });

  it('zegt het als het voorstel niet meer past', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'a\n', explanation: '' }, { text: 'b\n', explanation: '' }]);

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(root.querySelector('.conflict__error')?.textContent).toContain('changed in the meantime'));
    expect(editorText(root)).toContain('<<<<<<< main');
  });
});
