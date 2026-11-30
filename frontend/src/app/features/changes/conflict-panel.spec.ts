import { TestBed } from '@angular/core/testing';
import { EditorView } from '@codemirror/view';

import { AssistantStore } from '../../core/state/assistant-store';
import { ChangesStore } from '../../core/state/changes-store';
import { ConflictStore } from '../../core/state/conflict-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { AppError } from '../../core/wails/app-error';
import { ConflictKind, ConflictResolution } from '../../core/wails/backend';
import { conflictFile, createFakeBackend, FakeBackend, file, provideFakeBackend, REPOSITORY, runningOperation, status } from '../../testing/fake-backend';
import { lastErrorText } from '../../testing/toasts';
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

  function editorText(root: HTMLElement): string {

    return [...root.querySelectorAll('.cm-line')].map((line) => line.textContent).join('\n');
  }

  it('toont de instelling om oplossingen te onthouden en zet hem aan', async () => {
    const root = await render();
    const box = root.querySelector<HTMLInputElement>('.conflict__remember input');

    expect(box?.checked).toBe(false);
    box?.click();

    await vi.waitFor(() => expect(backend.setRememberResolutions).toHaveBeenCalledWith(REPOSITORY.root, true));
    await vi.waitFor(() => expect(root.querySelector<HTMLInputElement>('.conflict__remember input')?.checked).toBe(true));
  });

  it('toont boven elke kant wat die kant wilde: de vraag met de aanpak, de opdracht of het commitbericht', async () => {
    backend.conflictIntents.mockResolvedValue({
      ours: { entries: [{ source: 'message', text: 'Simplify the API', approach: '', commit: 'abc1234' }], more: 0 },
      theirs: {
        entries: [
          { source: 'note', text: 'Add field x to the answer', approach: 'optional field', commit: 'def5678' },
          { source: 'task', text: 'Make the API leaner', approach: '', commit: '' },
        ],
        more: 2,
      },
    });
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.side__intent').length).toBe(4));

    const ours = root.querySelector('.side--ours')?.textContent ?? '';
    const theirs = root.querySelector('.side--theirs')?.textContent ?? '';

    expect(ours).toContain('Commit abc1234');
    expect(ours).toContain('Simplify the API');
    expect(theirs).toContain('Request def5678');
    expect(theirs).toContain('Add field x to the answer');
    expect(theirs).toContain('optional field');
    expect(theirs).toContain('Agent task');
    expect(theirs).toContain('and 2 more');
    expect(root.querySelector('.side--base .side__intents')).toBeNull();
  });

  it('toont niets boven een kant zonder intentie, en gaat door als het opzoeken mislukt', async () => {
    const root = await render();

    await vi.waitFor(() => expect(backend.conflictIntents).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt'));
    await TestBed.inject(ConflictStore).reload();
    expect(root.querySelector('.side__intents')).toBeNull();

    backend.conflictIntents.mockRejectedValue(new AppError('internal', 'boom'));
    await TestBed.inject(ConflictStore).reload();
    await vi.waitFor(() => expect(root.querySelector('.cm-line')).not.toBeNull());

    expect(root.querySelector('.side__intents')).toBeNull();
  });

  it('meldt een conflict dat eerder is opgelost, en gebruikt de oplossing van toen', async () => {
    const remembered = 'een\nopgelost door een mens\ndrie\n';

    backend.conflictFile.mockResolvedValue(conflictFile('a.txt', { remembered: true, rememberedText: remembered }));
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.conflict__remembered')?.textContent).toContain('Resolved before'));

    button(root, 'Use the remembered resolution')?.click();

    await vi.waitFor(() => expect(backend.saveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', remembered));
  });

  it('laat git de oplossing van toen vergeten en haalt het bestand opnieuw op', async () => {
    backend.conflictFile.mockResolvedValueOnce(conflictFile('a.txt', { remembered: true, rememberedText: 'x\n' }));
    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Forget it')).toBeDefined());
    backend.conflictFile.mockResolvedValue(conflictFile('a.txt'));
    button(root, 'Forget it')?.click();

    await vi.waitFor(() => expect(backend.forgetResolution).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt'));
    await vi.waitFor(() => expect(root.querySelector('.conflict__remembered')).toBeNull());
  });

  it('zegt niets over onthouden bij een nieuw conflict', async () => {
    const root = await render();

    expect(root.querySelector('.conflict__remembered')).toBeNull();
  });

  it('toont de drie versies van het conflict en het resultaat met markeringen', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.cm-line').length).toBeGreaterThan(0));

    expect(root.querySelector('.conflict__explanation')?.textContent).toBe('main and feature changed the same lines.');
    expect(root.querySelector('.merge-editor__position')?.textContent).toBe('Conflict 1 of 1 (line 2)');
    expect([...root.querySelectorAll('.side__text')].map((side) => side.textContent)).toEqual(['twee van main\n', 'twee\n', 'TWEE van feature\n']);
    expect(editorText(root)).toContain('<<<<<<< main');
    expect(root.querySelectorAll('.cm-conflict-marker')).toHaveLength(4);
  });

  it('lost een conflict op met Take this bij een kant', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.cm-line').length).toBeGreaterThan(0));

    const take = [...root.querySelectorAll<HTMLButtonElement>('.side__take')];

    expect(take).toHaveLength(3);
    take[2].click();

    await vi.waitFor(() => expect(root.querySelector('.merge-editor__position')?.textContent).toBe('No conflicts left in the result'));
    expect(editorText(root)).toBe('een\nTWEE van feature\ndrie\n');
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

  it('lost met een rechtsklik het conflict onder de cursor op, en maakt dat ongedaan', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.cm-line').length).toBeGreaterThan(0));

    const view = EditorView.findFromDOM(root.querySelector('.cm-editor') as HTMLElement) as EditorView;

    // jsdom kent geen layout, dus geen plek onder de muis: de cursor blijft waar hij staat.
    vi.spyOn(view, 'posAtCoords').mockReturnValue(null);

    // Op de eerste regel staat geen conflict: alleen bewerken.
    view.dispatch({ selection: { anchor: 0 } });
    rightClick(root.querySelector('.cm-content'));
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Undo', 'Redo', 'Cut', 'Copy', 'Paste', 'Select all']));
    expect(menuItem('Undo')?.disabled).toBe(true);
    expect(menuItem('Copy')?.disabled).toBe(true);

    view.dispatch({ selection: { anchor: view.state.doc.line(3).from } });
    rightClick(root.querySelector('.cm-content'));
    await vi.waitFor(() => expect(menuItem('Use theirs')).toBeDefined());
    expect(menuLabels().slice(0, 5)).toEqual(['Use ours', 'Use theirs', 'Use both, ours first', 'Use both, theirs first', 'Use base']);
    expect(document.querySelector('.cdk-overlay-container .menu__heading')?.textContent).toBe('Conflict 1 of 1');

    menuItem('Use theirs')?.click();
    await vi.waitFor(() => expect(editorText(root)).toBe('een\nTWEE van feature\ndrie\n'));

    rightClick(root.querySelector('.cm-content'));
    await vi.waitFor(() => expect(menuItem('Undo')?.disabled).toBe(false));
    menuItem('Undo')?.click();
    await vi.waitFor(() => expect(editorText(root)).toContain('<<<<<<< main'));
  });

  it('vraagt het eerst als er nog conflicten in staan', async () => {
    const root = await render();

    await vi.waitFor(() => expect(root.querySelectorAll('.cm-line').length).toBeGreaterThan(0));
    button(root, 'Save as resolved')?.click();

    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('1 conflict remains'));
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
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Delete file?'));
    button(document.querySelector('.confirm') ?? document, 'Delete file')?.click();

    await vi.waitFor(() => expect(backend.resolveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', ConflictResolution.ResolveDelete));
  });

  it('markeert pas met markeringen erin na een tweede bevestiging', async () => {
    backend.markResolved.mockRejectedValueOnce(new AppError('markers_remaining', ''));

    const root = await render();

    button(root, 'Mark as resolved')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('The file still contains conflict markers'));
    expect(root.querySelector('.conflict__error')).toBeNull();

    button(document.querySelector('.confirm') ?? document, 'Mark anyway')?.click();
    await vi.waitFor(() => expect(backend.markResolved).toHaveBeenLastCalledWith(REPOSITORY.root, 'a.txt', true));
  });

  it('zet een voorstel van Claude neer, met uitleg, en slaat pas op na een klik', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'twee van beide\n', explanation: 'Allebei samengevoegd.', intentsExclude: false }]);

    const root = await render();

    await vi.waitFor(() => expect(TestBed.inject(AssistantStore).hasKey()).toBe(true));
    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(root.querySelector('.conflict__claude li')?.textContent).toBe('Allebei samengevoegd.'));
    expect(root.querySelector('.merge-editor__why')?.textContent).toContain('Allebei samengevoegd.');
    expect(backend.suggestResolution).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', expect.stringContaining('<<<<<<< main'), 'main', 'feature');
    expect(editorText(root)).toBe('een\ntwee van beide\ndrie\n');
    expect(backend.saveConflict).not.toHaveBeenCalled();

    button(root, 'Save as resolved')?.click();
    await vi.waitFor(() => expect(backend.saveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', 'een\ntwee van beide\ndrie\n'));
  });

  it('waarschuwt als Claude zegt dat de intenties van beide kanten elkaar uitsluiten', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'twee van main\n', explanation: 'Ours wil x weg, theirs wil x erbij; ours gekozen.', intentsExclude: true }]);

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(root.querySelector('.conflict__claude-warning')?.textContent).toContain('exclude each other'));
    expect(root.querySelector('.conflict__claude-warning')?.textContent).toContain('conflict 1');
    expect(root.querySelector('.conflict__claude-excluding')?.textContent).toContain('ours gekozen');
  });

  it('toont geen waarschuwing als de intenties elkaar niet uitsluiten', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'twee van beide\n', explanation: 'Allebei samengevoegd.', intentsExclude: false }]);

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(root.querySelector('.conflict__claude li')).not.toBeNull());
    expect(root.querySelector('.conflict__claude-warning')).toBeNull();
  });

  it('zegt het als het voorstel niet meer past', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'a\n', explanation: '', intentsExclude: false }, { text: 'b\n', explanation: '', intentsExclude: false }]);

    const root = await render();

    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('changed in the meantime'));
    expect(editorText(root)).toContain('<<<<<<< main');
  });
});
