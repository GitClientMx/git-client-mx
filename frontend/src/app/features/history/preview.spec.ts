import { TestBed } from '@angular/core/testing';

import { PreviewStore } from '../../core/state/preview-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { ActionPreview, PreviewKind, PreviewOutcome, PreviewState } from '../../core/wails/backend';
import { createFakeBackend, entry, FakeBackend, page, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { HistoryPage } from './history-page';
import { describePreview } from './preview-text';
import { listRows, previewMark, shadowCommits } from './shadow-rows';

function preview(changes: Partial<ActionPreview> = {}): ActionPreview {

  return { outcome: PreviewOutcome.OutcomeCommits, branch: 'main', base: 'bbbbbbb2', tip: '', commits: [], more: 0, leaving: [], files: [], skipped: 0, reason: '', ...changes };
}

describe('Voorvertoning in de graph', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    backend = createFakeBackend();
    backend.log.mockResolvedValue(page([entry('aaaaaaa1', { subject: 'Nieuwste' }), entry('bbbbbbb2', { subject: 'Daarvoor' })]));
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
  });

  afterEach(() => {
    vi.restoreAllMocks();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function render(): Promise<HTMLElement> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(HistoryPage);

    fixture.autoDetectChanges();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('[data-hash]').length).toBe(2));

    return root;
  }

  it('zet de schaduwcommits boven de commits en haalt ze weer weg', async () => {
    backend.preview.mockResolvedValue(
      preview({ commits: [{ source: 'ccccccc3', subject: 'Opnieuw', state: PreviewState.StateNew }], leaving: ['aaaaaaa1'] }),
    );

    const root = await render();
    const store = TestBed.inject(PreviewStore);
    const id = store.show('Rebase main onto other', { kind: PreviewKind.PreviewRebase, ref: 'other' });

    await vi.waitFor(() => expect(root.querySelector('.commit--shadow')?.textContent).toContain('Opnieuw'));

    expect(backend.preview).toHaveBeenCalledWith(REPOSITORY.root, { kind: PreviewKind.PreviewRebase, ref: 'other', noFF: false, squash: false, favor: '' });
    expect(root.querySelector('.commit')?.classList).toContain('commit--shadow');
    expect(root.querySelector('[data-hash="aaaaaaa1"]')?.classList).toContain('commit--leaving');
    expect(root.querySelector('[data-hash="bbbbbbb2"] .commit__preview')?.textContent).toBe('Preview builds on this');
    expect(root.querySelector('.preview')?.textContent).toContain('Nothing has changed yet.');

    store.clear(id);

    await vi.waitFor(() => expect(root.querySelector('.commit--shadow')).toBeNull());
    expect(root.querySelector('.preview')).toBeNull();
  });

  it('vraagt niets zonder graph, en een oud nummer haalt een nieuwere voorvertoning niet weg', async () => {
    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const store = TestBed.inject(PreviewStore);

    store.show('Zonder graph', { kind: PreviewKind.PreviewReset, ref: 'aaaaaaa1' });

    expect(backend.preview).not.toHaveBeenCalled();
    expect(store.dialogPosition()).toEqual({});

    TestBed.runInInjectionContext(() => store.watch());

    const old = store.show('Eerst', { kind: PreviewKind.PreviewReset, ref: 'aaaaaaa1' });

    store.show('Daarna', { kind: PreviewKind.PreviewReset, ref: 'bbbbbbb2' });
    store.clear(old);

    await vi.waitFor(() => expect(store.shown()?.title).toBe('Daarna'));
  });

  it('herhaalt geen bestaande commit die al in de lijst staat, en tekent geen lijn naar de rest', () => {
    const result = preview({
      outcome: PreviewOutcome.OutcomeFastForward,
      tip: 'aaaaaaa1',
      commits: [
        { source: 'aaaaaaa1', subject: 'Al geladen', state: PreviewState.StateArrives },
        { source: 'ddddddd4', subject: 'Nog niet', state: PreviewState.StateArrives },
      ],
    });
    const entries = [entry('aaaaaaa1')];
    const shadows = shadowCommits(result, entries);

    expect(shadows.map((shadow) => shadow.source)).toEqual(['ddddddd4']);
    expect(listRows(shadows, entries)[0]).toMatchObject({ label: 'Joins', graph: { edges: [] } });
    expect(previewMark(result, shadows.length, 'aaaaaaa1')).toBe('main moves here');
  });

  it('zegt wat niet te voorspellen is', () => {
    expect(describePreview(preview({ outcome: PreviewOutcome.OutcomeConflict, files: ['a', 'b', 'c', 'd'] }))).toBe(
      'Git stops for conflicts in a, b, c and 1 more. The result depends on how you resolve them.',
    );
    expect(describePreview(preview({ outcome: PreviewOutcome.OutcomeUnknown, reason: 'too_long' }))).toContain("can't be predicted");
  });
});
