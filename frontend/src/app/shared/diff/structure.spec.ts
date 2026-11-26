import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { RepositoryStore } from '../../core/state/repository-store';
import { Structure } from '../../core/wails/backend';
import { createFakeBackend, FakeBackend, provideFakeBackend, REPOSITORY } from '../../testing/fake-backend';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import { noStructure } from '../../testing/structure-fixture';
import { DiffPanel } from './diff-panel';
import { DiffPreferences } from './diff-preferences';
import { StructureScope, hasStructure, movedLinesOf } from './structure';

describe('movedLinesOf', () => {
  const structure: Structure = noStructure({
    movedLines: 3,
    lines: [{ path: 'a.txt', old: [{ start: 2, end: 3 }], new: [{ start: 7, end: 7 }] }],
  });

  it('zet de reeksen om in regelnummers per kant', () => {
    const moved = movedLinesOf(structure, 'a.txt');

    expect([...(moved?.old ?? [])]).toEqual([2, 3]);
    expect([...(moved?.new ?? [])]).toEqual([7]);
  });

  it('geeft null voor een bestand zonder verplaatste regels, of zonder structuur', () => {
    expect(movedLinesOf(structure, 'b.txt')).toBeNull();
    expect(movedLinesOf(null, 'a.txt')).toBeNull();
    expect(movedLinesOf(structure, null)).toBeNull();
  });

  it('meldt alleen iets als er een verplaatsing, een herformattering of een verplaatst blok is', () => {
    expect(hasStructure(noStructure())).toBe(false);
    expect(hasStructure(null)).toBe(false);
    expect(hasStructure(noStructure({ reformatted: ['a.go'] }))).toBe(true);
    expect(hasStructure(noStructure({ moved: [{ oldPath: 'a', newPath: 'b', copy: false }] }))).toBe(true);
    expect(hasStructure(structure)).toBe(true);
    expect(hasStructure(noStructure({ functions: [{ kind: 'renamed', name: 'Total', oldName: 'Sum', oldPath: 'a.go', newPath: 'a.go' }] }))).toBe(true);
  });
});

@Component({
  imports: [DiffPanel],
  template: `<app-diff-panel path="a.txt" storageKey="structure-spec" [diff]="diff" [structureScope]="scope()" />`,
})
class Host {

  readonly diff = TWO_HUNKS;
  readonly scope = signal<StructureScope | null>({ kind: 'commit', hash: 'abc1234' });
}

/** De structuurweergave in het diff-paneel: een extra schakelaar, standaard uit, die de regel-diff niet verbergt. */
describe('DiffPanel met de structuurweergave', () => {
  let backend: FakeBackend;

  beforeEach(() => {
    backend = createFakeBackend();
    TestBed.configureTestingModule({ providers: [provideFakeBackend(backend)] });
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    localStorage.removeItem('diff-structure');
  });

  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.removeItem('diff-structure');
  });

  async function render(): Promise<{ root: HTMLElement; host: Host }> {

    await TestBed.inject(RepositoryStore).open(REPOSITORY.root);

    const fixture = TestBed.createComponent(Host);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('[data-line]').length).toBe(7));

    return { root, host: fixture.componentInstance };
  }

  it('haalt niets op zolang de schakelaar uit staat', async () => {
    const { root } = await render();

    expect(root.querySelector('app-structure-summary')).toBeNull();
    expect(backend.structureCommit).not.toHaveBeenCalled();
  });

  it('toont de samenvatting en dempt de verplaatste regels als de schakelaar aan gaat', async () => {
    backend.structureCommit.mockResolvedValue(
      noStructure({
        moved: [{ oldPath: 'src/a.go', newPath: 'lib/a.go', copy: false }],
        reformatted: ['b.go', 'c.go', 'd.go'],
        movedLines: 1,
        blocks: [{ fromPath: 'x.go', fromStart: 5, toPath: 'a.txt', toStart: 21, lines: 1 }],
        lines: [{ path: 'a.txt', old: [], new: [{ start: 21, end: 21 }] }],
      }),
    );

    const { root } = await render();

    TestBed.inject(DiffPreferences).structure.set(true);

    await vi.waitFor(() => expect(root.querySelector('app-structure-summary')).not.toBeNull());
    expect(backend.structureCommit).toHaveBeenCalledWith(REPOSITORY.root, 'abc1234');

    // Eén regel over het bestand in beeld, met de rest kort erachter; de details pas na Show where.
    const summary = (): string => root.querySelector('app-structure-summary')?.textContent?.replace(/\s+/g, ' ').trim() ?? '';

    expect(root.querySelector('.note__text')?.textContent?.trim()).toBe('1 line came from other files; shown muted · elsewhere 1 file only moved, 3 files only reformatted');
    expect(summary()).not.toContain('x.go:5');

    root.querySelector<HTMLButtonElement>('.note__action')?.click();
    await vi.waitFor(() => expect(root.querySelectorAll('.details__item').length).toBe(5));
    expect([...root.querySelectorAll('.details__item')].map((item) => item.textContent?.trim())).toEqual([
      '1 line: x.go:5 → line 21',
      'src/a.go → lib/a.go',
      'b.go: only whitespace',
      'c.go: only whitespace',
      'd.go: only whitespace',
    ]);
    expect(root.querySelector('.note__action')?.textContent?.trim()).toBe('Hide');

    await vi.waitFor(() => expect(root.querySelectorAll('.is-moved').length).toBe(1));
    // Alles blijft zichtbaar: de gedempte regel staat er nog, en de andere wijzigingen ook.
    expect(root.querySelectorAll('[data-line]').length).toBe(7);
    expect(root.querySelector('[data-line="1:1"]')?.classList.contains('is-moved')).toBe(true);
    expect(root.querySelector('[data-line="0:1"]')?.classList.contains('is-moved')).toBe(false);
  });

  it('meldt een hernoemde functie in dit bestand en telt die in andere bestanden mee', async () => {
    backend.structureCommit.mockResolvedValue(
      noStructure({
        functions: [
          { kind: 'renamed', name: 'Total', oldName: 'Sum', oldPath: 'a.txt', newPath: 'a.txt' },
          { kind: 'moved', name: 'Keep', oldName: 'Keep', oldPath: 'x.go', newPath: 'y.go' },
        ],
      }),
    );

    const { root } = await render();

    TestBed.inject(DiffPreferences).structure.set(true);

    await vi.waitFor(() => expect(root.querySelector('.note__text')?.textContent?.trim()).toBe('Sum was renamed to Total; the body is the same · elsewhere 1 function renamed or moved'));

    root.querySelector<HTMLButtonElement>('.note__action')?.click();
    await vi.waitFor(() => expect([...root.querySelectorAll('.details__item')].map((item) => item.textContent?.trim())).toEqual(['Sum → Total (renamed)', 'Keep → Keep (moved)']));
  });

  it('zegt dat er niets herkend is als git niets vindt, en laat de diff staan', async () => {
    const { root } = await render();

    TestBed.inject(DiffPreferences).structure.set(true);

    await vi.waitFor(() => expect(root.querySelector('app-structure-summary')?.textContent).toContain('Nothing moved or reformatted in this file'));
    expect(root.querySelectorAll('.is-moved').length).toBe(0);
    expect(root.querySelectorAll('[data-line]').length).toBe(7);
  });

  it('valt terug op de gewone diff als git faalt', async () => {
    backend.structureCommit.mockRejectedValue(new Error('boom'));

    const { root } = await render();

    TestBed.inject(DiffPreferences).structure.set(true);

    await vi.waitFor(() => expect(backend.structureCommit).toHaveBeenCalled());
    expect(root.querySelector('app-structure-summary')).toBeNull();
    expect(root.querySelectorAll('[data-line]').length).toBe(7);
  });

  it('heeft geen schakelaar zonder scope', async () => {
    const { root, host } = await render();

    expect([...root.querySelectorAll('button')].some((b) => b.textContent?.trim() === 'Structure')).toBe(true);

    host.scope.set(null);

    await vi.waitFor(() => expect([...root.querySelectorAll('button')].some((b) => b.textContent?.trim() === 'Structure')).toBe(false));
  });
});
