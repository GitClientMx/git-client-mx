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

    return (EditorView.findFromDOM(root.querySelector('.cm-editor') as HTMLElement) as EditorView).state.doc.toString();
  }

  function card(root: HTMLElement): HTMLElement | null {

    return root.querySelector('.cm-merge-card');
  }

  async function ready(root: HTMLElement): Promise<HTMLElement> {

    await vi.waitFor(() => expect(card(root)).not.toBeNull());

    return card(root) as HTMLElement;
  }

  async function openMore(root: HTMLElement): Promise<void> {

    await vi.waitFor(() => expect(root.querySelector('[aria-label="More for this file"]')).not.toBeNull());
    root.querySelector<HTMLButtonElement>('[aria-label="More for this file"]')?.click();
    await vi.waitFor(() => expect(document.querySelector('.cdk-overlay-container .menu')).not.toBeNull());
  }

  it('zet het onthouden van oplossingen aan in het menu ⋯', async () => {
    const root = await render();

    await openMore(root);
    expect(menuItem('Remember my resolutions')?.getAttribute('aria-checked')).toBe('false');
    menuItem('Remember my resolutions')?.click();

    await vi.waitFor(() => expect(backend.setRememberResolutions).toHaveBeenCalledWith(REPOSITORY.root, true));
  });

  it('zegt één keer bovenaan wie wat deed: de vraag, de opdracht of het commitbericht', async () => {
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

    await vi.waitFor(() => expect(root.querySelectorAll('.conflict__intent').length).toBe(2));

    const [ours, theirs] = [...root.querySelectorAll<HTMLElement>('.conflict__side')];

    expect(ours.textContent).toContain('main');
    expect(ours.textContent).toContain('current');
    expect(ours.textContent).toContain('abc1234');
    expect(ours.textContent).toContain('Simplify the API');
    expect(theirs.textContent).toContain('incoming');
    expect(theirs.textContent).toContain('Request def5678');
    expect(theirs.textContent).toContain('Add field x to the answer');
    expect(theirs.textContent).toContain('+3 more');

    const title = theirs.querySelector('.conflict__intent')?.getAttribute('title') ?? '';

    expect(title).toContain('optional field');
    expect(title).toContain('Agent task');
    expect(title).toContain('and 2 more');
  });

  it('toont alleen de namen als er geen intentie is, en gaat door als het opzoeken mislukt', async () => {
    const root = await render();

    await vi.waitFor(() => expect(backend.conflictIntents).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt'));
    await TestBed.inject(ConflictStore).reload();
    expect(root.querySelector('.conflict__intent')).toBeNull();
    expect(root.querySelectorAll('.conflict__side')).toHaveLength(2);

    backend.conflictIntents.mockRejectedValue(new AppError('internal', 'boom'));
    await TestBed.inject(ConflictStore).reload();
    await ready(root);

    expect(root.querySelector('.conflict__intent')).toBeNull();
  });

  it('meldt een conflict dat eerder is opgelost, en gebruikt de oplossing van toen', async () => {
    const remembered = 'een\nopgelost door een mens\ndrie\n';

    backend.conflictFile.mockResolvedValue(conflictFile('a.txt', { remembered: true, rememberedText: remembered }));
    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.conflict__remembered')?.textContent).toContain('Resolved before'));

    button(root, 'Use it')?.click();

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

  it('toont het conflict als kaart met beide kanten, zonder de markeringen in beeld', async () => {
    const root = await render();
    const conflict = await ready(root);

    expect(root.querySelector('.conflict__explanation')?.textContent).toBe('main and feature changed the same lines.');
    expect(root.querySelector('.conflict__badge')?.textContent?.trim()).toBe('1 conflict left');
    expect(conflict.querySelector('.cm-merge-card__title')?.textContent).toBe('Conflict 1 of 1');
    expect(conflict.querySelector('.cm-merge-card__line')?.textContent).toBe('line 2');
    expect(conflict.querySelector('.cm-merge-card__side--ours .cm-merge-card__code')?.textContent).toBe('twee van main');
    expect(conflict.querySelector('.cm-merge-card__side--theirs .cm-merge-card__code')?.textContent).toBe('TWEE van feature');
    expect(root.querySelectorAll('.cm-conflict-marker')).toHaveLength(0);
    expect(editorText(root)).toContain('<<<<<<< main');
    expect(root.querySelector('.merge-editor__item')?.textContent).toContain('Conflict 1');
  });

  it('lost een conflict op met een knop op de kaart en markeert het resultaat als opgelost', async () => {
    const root = await render();
    const conflict = await ready(root);

    button(conflict, 'Use feature')?.click();

    await vi.waitFor(() => expect(editorText(root)).toBe('een\nTWEE van feature\ndrie\n'));
    await vi.waitFor(() => expect(root.querySelector('.conflict__badge')?.textContent?.trim()).toBe('All resolved'));
    expect(card(root)).toBeNull();
    expect(root.querySelector('.merge-editor__resolved')?.textContent).toContain('1 resolved');
    expect(button(root, 'Mark resolved')?.classList).toContain('button--primary');

    button(root, 'Mark resolved')?.click();
    await vi.waitFor(() => expect(backend.saveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', 'een\nTWEE van feature\ndrie\n'));
  });

  it('houdt beide kanten of de basis via Both', async () => {
    const root = await render();
    const conflict = await ready(root);

    conflict.querySelector<HTMLElement>('.cm-merge-card__both summary')?.click();
    button(conflict, 'Both, feature first')?.click();

    await vi.waitFor(() => expect(editorText(root)).toBe('een\nTWEE van feature\ntwee van main\ndrie\n'));
  });

  it('laat een conflict met de hand bewerken, met de markeringen in beeld, en gaat terug naar de kaart', async () => {
    const root = await render();
    const conflict = await ready(root);

    button(conflict, 'Edit by hand')?.click();

    await vi.waitFor(() => expect(root.querySelector('.cm-merge-edit')).not.toBeNull());
    expect(card(root)).toBeNull();
    expect(root.querySelectorAll('.cm-conflict-marker')).toHaveLength(4);

    button(root.querySelector('.cm-merge-edit') as HTMLElement, 'Show as card')?.click();
    await ready(root);
    expect(root.querySelector('.cm-merge-edit')).toBeNull();
  });

  it('lost met een rechtsklik het conflict onder de cursor op, en maakt dat ongedaan', async () => {
    const root = await render();

    await ready(root);

    const view = EditorView.findFromDOM(root.querySelector('.cm-editor') as HTMLElement) as EditorView;

    // jsdom kent geen layout, dus geen plek onder de muis: de cursor blijft waar hij staat.
    vi.spyOn(view, 'posAtCoords').mockReturnValue(null);

    // Op de eerste regel staat geen conflict: alleen bewerken.
    view.dispatch({ selection: { anchor: 0 } });
    rightClick(root.querySelector('.cm-content'));
    await vi.waitFor(() => expect(menuLabels()).toEqual(['Undo', 'Redo', 'Cut', 'Copy', 'Paste', 'Select all']));
    expect(menuItem('Undo')?.disabled).toBe(true);
    expect(menuItem('Copy')?.disabled).toBe(true);

    view.dispatch({ selection: { anchor: view.state.doc.line(2).from } });
    rightClick(root.querySelector('.cm-content'));
    await vi.waitFor(() => expect(menuItem('Use feature')).toBeDefined());
    expect(menuLabels().slice(0, 5)).toEqual(['Use main', 'Use feature', 'Use both, main first', 'Use both, feature first', 'Use base']);
    expect(document.querySelector('.cdk-overlay-container .menu__heading')?.textContent).toBe('Conflict 1 of 1');

    menuItem('Use feature')?.click();
    await vi.waitFor(() => expect(editorText(root)).toBe('een\nTWEE van feature\ndrie\n'));

    rightClick(root.querySelector('.cm-content'));
    await vi.waitFor(() => expect(menuItem('Undo')?.disabled).toBe(false));
    menuItem('Undo')?.click();
    await vi.waitFor(() => expect(editorText(root)).toContain('<<<<<<< main'));
  });

  it('vraagt het eerst als er nog conflicten in staan', async () => {
    const root = await render();

    await ready(root);
    button(root, 'Mark resolved')?.click();

    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('1 conflict remains'));
    expect(backend.saveConflict).not.toHaveBeenCalled();
  });

  it('bewaart wat er gekozen is als je even een ander bestand kiest', async () => {
    const root = await render();
    const store = TestBed.inject(ConflictStore);
    const conflict = await ready(root);

    conflict.querySelector<HTMLElement>('.cm-merge-card__both summary')?.click();
    button(conflict, 'Both, main first')?.click();

    TestBed.inject(ChangesStore).select(null);
    await vi.waitFor(() => expect(store.file()).toBeNull());
    TestBed.inject(ChangesStore).select({ path: 'a.txt', area: 'conflicted' });

    await vi.waitFor(() => expect(store.initialText()).toBe('een\ntwee van main\nTWEE van feature\ndrie\n'));
  });

  it('biedt bij een verwijderd bestand keuzekaarten voor het hele bestand', async () => {
    backend.conflictFile.mockResolvedValue(
      conflictFile('a.txt', { kind: ConflictKind.ConflictDeletedByThem, theirs: { exists: false, text: '' }, editable: false, merged: '', conflicts: 0 }),
    );

    const root = await render();

    await vi.waitFor(() => expect(root.querySelector('.conflict__explanation')?.textContent).toBe('feature deleted this file, main modified it.'));
    expect(root.querySelector('app-merge-editor')).toBeNull();
    expect(button(root, 'Mark resolved')).toBeUndefined();
    expect([...root.querySelectorAll('.conflict__choice-title')].map((title) => title.textContent?.trim())).toEqual(['Keep the version from main', 'Delete the file']);
    expect(root.querySelectorAll('.conflict__choice-hint')[1]?.textContent).toBe('As feature did');

    root.querySelector<HTMLButtonElement>('.conflict__choice button[aria-label="Delete the file"]')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('Delete the file?'));
    button(document.querySelector('.confirm') ?? document, 'Delete the file')?.click();

    await vi.waitFor(() => expect(backend.resolveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', ConflictResolution.ResolveDelete));
  });

  it('markeert pas met markeringen erin na een tweede bevestiging', async () => {
    backend.markResolved.mockRejectedValueOnce(new AppError('markers_remaining', ''));

    const root = await render();

    await openMore(root);
    menuItem('I resolved it myself')?.click();
    await vi.waitFor(() => expect(document.querySelector('.confirm .dialog__title')?.textContent).toBe('The file still contains conflict markers'));
    expect(root.querySelector('.conflict__error')).toBeNull();

    button(document.querySelector('.confirm') ?? document, 'Mark anyway')?.click();
    await vi.waitFor(() => expect(backend.markResolved).toHaveBeenLastCalledWith(REPOSITORY.root, 'a.txt', true));
  });

  it('zet een voorstel van Claude in de kaart, en neemt het pas over na Accept', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'twee van beide\n', explanation: 'Allebei samengevoegd.', intentsExclude: false }]);

    const root = await render();

    await ready(root);
    await vi.waitFor(() => expect(TestBed.inject(AssistantStore).hasKey()).toBe(true));
    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(root.querySelector('.cm-merge-card--claude .cm-merge-card__why')?.textContent).toBe('Why: Allebei samengevoegd.'));
    expect(backend.suggestResolution).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', expect.stringContaining('<<<<<<< main'), 'main', 'feature');
    expect(root.querySelector('.conflict__badge')?.textContent?.trim()).toBe('1 suggestion');
    expect(root.querySelector('.merge-editor__dot--claude')).not.toBeNull();
    expect(editorText(root)).toContain('<<<<<<< main');

    button(card(root) as HTMLElement, 'Accept')?.click();
    await vi.waitFor(() => expect(editorText(root)).toBe('een\ntwee van beide\ndrie\n'));
    expect(backend.saveConflict).not.toHaveBeenCalled();

    button(root, 'Mark resolved')?.click();
    await vi.waitFor(() => expect(backend.saveConflict).toHaveBeenCalledWith(REPOSITORY.root, 'a.txt', 'een\ntwee van beide\ndrie\n'));
  });

  it('neemt alle voorstellen in één keer over', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'twee van beide\n', explanation: '', intentsExclude: false }]);

    const root = await render();

    await ready(root);
    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();
    await vi.waitFor(() => expect(button(root, 'Accept all')).toBeDefined());
    button(root, 'Accept all')?.click();

    await vi.waitFor(() => expect(editorText(root)).toBe('een\ntwee van beide\ndrie\n'));
  });

  it('waarschuwt in de kaart als Claude zegt dat de intenties van beide kanten elkaar uitsluiten', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'twee van main\n', explanation: 'Ours wil x weg, theirs wil x erbij; ours gekozen.', intentsExclude: true }]);

    const root = await render();

    await ready(root);
    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(root.querySelector('.cm-merge-card__warning')?.textContent).toContain('exclude each other'));
    expect(root.querySelector('.cm-merge-card__why')?.textContent).toContain('ours gekozen');
  });

  it('toont geen waarschuwing als de intenties elkaar niet uitsluiten', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'twee van beide\n', explanation: 'Allebei samengevoegd.', intentsExclude: false }]);

    const root = await render();

    await ready(root);
    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(root.querySelector('.cm-merge-card--claude')).not.toBeNull());
    expect(root.querySelector('.cm-merge-card__warning')).toBeNull();
  });

  it('zegt het als het voorstel niet meer past', async () => {
    backend.suggestResolution.mockResolvedValue([{ text: 'a\n', explanation: '', intentsExclude: false }, { text: 'b\n', explanation: '', intentsExclude: false }]);

    const root = await render();

    await ready(root);
    await vi.waitFor(() => expect(button(root, 'Suggest with Claude')).toBeDefined());
    button(root, 'Suggest with Claude')?.click();

    await vi.waitFor(() => expect(lastErrorText()).toContain('changed in the meantime'));
    expect(editorText(root)).toContain('<<<<<<< main');
    expect(root.querySelector('.cm-merge-card--claude')).toBeNull();
  });
});
