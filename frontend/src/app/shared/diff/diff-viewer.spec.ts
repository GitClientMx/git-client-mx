import { CdkVirtualScrollViewport } from '@angular/cdk/scrolling';
import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';

import { FileDiff, LineKind } from '../../core/wails/backend';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import { DiffPreferences } from './diff-preferences';
import { DiffNote } from './diff-rows';
import { DiffMode, DiffReveal, DiffViewer, HunkAction, LineToggle } from './diff-viewer';

@Component({
  imports: [DiffViewer],
  template: `<app-diff-viewer
    [diff]="diff"
    [mode]="mode()"
    [selectable]="selectable()"
    [selected]="selected()"
    [hunkActions]="actions"
    (toggleLine)="toggles.push($event)"
    (hunkAction)="hunkActions.push($event)"
  />`,
})
class Host {

  readonly diff = TWO_HUNKS;
  readonly mode = signal<DiffMode>('unified');
  readonly selectable = signal(true);
  readonly selected = signal<ReadonlySet<string>>(new Set(['0:2']));
  readonly actions: HunkAction[] = [{ id: 'stage', label: 'Stage hunk', icon: 'plus' }];
  readonly toggles: LineToggle[] = [];
  readonly hunkActions: { hunk: number; action: string }[] = [];
}

@Component({
  imports: [DiffViewer],
  template: `<app-diff-viewer [diff]="diff" [mode]="mode()" />`,
})
class WordHost {

  readonly mode = signal<DiffMode>('unified');
  readonly diff: FileDiff = {
    ...TWO_HUNKS,
    hunks: [
      {
        header: '@@ -1 +1 @@',
        oldStart: 1,
        oldLines: 1,
        newStart: 1,
        newLines: 1,
        lines: [
          { kind: LineKind.LineDeleted, content: 'timeout = 60', oldNumber: 1, newNumber: 0, noNewline: false },
          { kind: LineKind.LineAdded, content: 'timeout = 90', oldNumber: 0, newNumber: 1, noNewline: false },
        ],
      },
    ],
  };
}

/** Een Go-bestand: kleur van de code en woordverschil in dezelfde regel. */
@Component({
  imports: [DiffViewer],
  template: `<app-diff-viewer [diff]="diff" [mode]="mode()" [moved]="moved" />`,
})
class ColorHost {

  readonly mode = signal<DiffMode>('unified');
  readonly moved = { old: new Set<number>([1]), new: new Set<number>() };
  readonly diff: FileDiff = {
    ...TWO_HUNKS,
    oldPath: 'cfg.go',
    newPath: 'cfg.go',
    hunks: [
      {
        header: '@@ -1 +1 @@',
        oldStart: 1,
        oldLines: 1,
        newStart: 1,
        newLines: 1,
        lines: [
          { kind: LineKind.LineDeleted, content: 'return 60 // oud', oldNumber: 1, newNumber: 0, noNewline: false },
          { kind: LineKind.LineAdded, content: 'return 90 // oud', oldNumber: 0, newNumber: 1, noNewline: false },
        ],
      },
    ],
  };
}

/** Een review: een + per regel en een opmerking onder regel 2. */
@Component({
  imports: [DiffViewer],
  template: `<app-diff-viewer
    [diff]="diff"
    [mode]="mode()"
    [notes]="notes()"
    [commentable]="true"
    [reveal]="reveal()"
    (comment)="comments.push($event)"
    (noteClick)="opened.push($event)"
  />`,
})
class CommentHost {

  readonly diff = TWO_HUNKS;
  readonly mode = signal<DiffMode>('unified');
  readonly reveal = signal<DiffReveal | null>(null);
  readonly notes = signal<DiffNote[]>([{ id: 'thread:t1', author: 'you', side: 'new', line: 2, text: 'Why upper case?', badge: 'open' }]);
  readonly comments: MouseEvent[] = [];
  readonly opened: string[] = [];
}

describe('DiffViewer', () => {
  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
  });

  afterEach(() => {
    vi.restoreAllMocks();
    localStorage.removeItem('diff-split-ratio');
  });

  async function render(): Promise<{ host: Host; root: HTMLElement; stable: () => Promise<void> }> {

    const fixture = TestBed.createComponent(Host);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.diff__row').length).toBeGreaterThan(0));

    return { host: fixture.componentInstance, root, stable: () => fixture.whenStable() };
  }

  it('maakt alleen gewijzigde regels kiesbaar en toont de keuze', async () => {
    const { root } = await render();

    expect(root.querySelectorAll('[data-line-key]')).toHaveLength(3);
    expect(root.querySelector('.is-selected .diff__content')?.textContent).toBe('TWEE');
  });

  it('meldt een klik op de regelnummers, met Shift als reeks', async () => {
    const { host, root } = await render();

    root.querySelector<HTMLElement>('[data-line-key="0:1"]')?.dispatchEvent(new MouseEvent('click', { bubbles: true }));
    root.querySelector<HTMLElement>('[data-line-key="1:1"] .diff__number')?.dispatchEvent(new MouseEvent('click', { bubbles: true, shiftKey: true }));

    expect(host.toggles).toEqual([
      { key: '0:1', extend: false },
      { key: '1:1', extend: true },
    ]);
  });

  it('heeft zonder commentable geen +', async () => {
    const { root } = await render();

    expect(root.querySelector('[data-comment]')).toBeNull();
  });

  it('meldt de + van een regel en een klik op een opmerking, onder elkaar en naast elkaar', async () => {
    const fixture = TestBed.createComponent(CommentHost);
    const root = fixture.nativeElement as HTMLElement;
    const host = fixture.componentInstance;

    await vi.waitFor(() => expect(root.querySelectorAll('.diff__row').length).toBeGreaterThan(0));

    // Elke regel heeft een +; de opmerking staat als rij onder regel 2.
    expect(root.querySelectorAll('.diff__line [data-comment]')).toHaveLength(7);
    root.querySelector<HTMLElement>('[data-line="0:2"] [data-comment]')?.click();
    expect(host.comments).toHaveLength(1);

    root.querySelector<HTMLElement>('[data-note="thread:t1"] .diff__note-text')?.click();
    expect(host.opened).toEqual(['thread:t1']);

    // Een mousedown op de + mag de tekstselectie niet opheffen.
    const down = new MouseEvent('mousedown', { bubbles: true, cancelable: true });

    root.querySelector<HTMLElement>('[data-line="0:2"] [data-comment]')?.dispatchEvent(down);
    expect(down.defaultPrevented).toBe(true);

    host.mode.set('split');
    await fixture.whenStable();
    await vi.waitFor(() => expect(root.querySelector('.diff__cell [data-comment]')).not.toBeNull());
    root.querySelector<HTMLElement>('.diff__cell [data-comment]')?.click();
    expect(host.comments).toHaveLength(2);
  });

  it('scrolt één keer naar een gevraagde regel, met wat context erboven', async () => {
    // jsdom heeft geen Element.scrollTo; het scrollen zelf is van de CDK, hier telt waarheen.
    const scroll = vi.spyOn(CdkVirtualScrollViewport.prototype, 'scrollToIndex').mockImplementation(() => undefined);
    const fixture = TestBed.createComponent(CommentHost);
    const root = fixture.nativeElement as HTMLElement;
    const host = fixture.componentInstance;

    await vi.waitFor(() => expect(root.querySelectorAll('.diff__row').length).toBeGreaterThan(0));

    // De rijen: kop, een, twee, TWEE, de opmerking, drie, kop, twintig, nieuw (nieuwe regel 21), eenentwintig.
    host.reveal.set({ side: 'new', line: 21 });
    await fixture.whenStable();
    expect(scroll).toHaveBeenCalledTimes(1);
    expect(scroll).toHaveBeenCalledWith(5);

    // Andere rijen (een opmerking erbij) scrollen niet opnieuw; een nieuwe vraag wel.
    host.notes.set([]);
    await fixture.whenStable();
    expect(scroll).toHaveBeenCalledTimes(1);

    host.reveal.set({ side: 'old', line: 2 });
    await fixture.whenStable();
    expect(scroll).toHaveBeenLastCalledWith(0);
  });

  it('heeft knoppen per hunk', async () => {
    const { host, root } = await render();
    const buttons = root.querySelectorAll<HTMLButtonElement>('.diff__hunk-action');

    expect(buttons).toHaveLength(2);
    buttons[1].click();
    expect(host.hunkActions).toEqual([{ hunk: 1, action: 'stage' }]);
  });

  it('is niet kiesbaar zonder selectable, ook niet naast elkaar', async () => {
    const { host, root, stable } = await render();

    host.selectable.set(false);
    host.mode.set('split');
    await stable();

    expect(root.querySelectorAll('[data-line-key]')).toHaveLength(0);
    root.querySelector<HTMLElement>('.diff__number')?.click();
    expect(host.toggles).toEqual([]);
  });
  it('markeert binnen een gewijzigde regel wat er veranderde, onder elkaar en naast elkaar', async () => {
    const fixture = TestBed.createComponent(WordHost);
    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('.diff__word').length).toBe(2));
    expect([...root.querySelectorAll('.diff__word')].map((word) => word.textContent)).toEqual(['60', '90']);
    expect(root.querySelector('.is-deleted .diff__content')?.textContent).toBe('timeout = 60');

    fixture.componentInstance.mode.set('split');
    await fixture.whenStable();
    await vi.waitFor(() => expect(root.querySelectorAll('.diff__cell .diff__word').length).toBe(2));
  });

  it('snijdt de stukken van een regel niet opnieuw als het wiel draait', async () => {
    const fixture = TestBed.createComponent(WordHost);
    const root = fixture.nativeElement as HTMLElement;

    fixture.componentInstance.mode.set('split');
    await vi.waitFor(() => expect(root.querySelectorAll('.diff__cell .diff__word').length).toBe(2));
    await fixture.whenStable();

    const viewer = fixture.debugElement.query(By.directive(DiffViewer)).componentInstance as unknown as { segments: () => Map<string, unknown> };
    const looked = vi.spyOn(viewer.segments(), 'get');

    root.querySelector('cdk-virtual-scroll-viewport')?.dispatchEvent(new WheelEvent('wheel', { deltaX: 40 }));
    await fixture.whenStable();

    expect(root.querySelectorAll('.diff__cell .diff__word').length).toBe(2);
    expect(looked).not.toHaveBeenCalled();
  });

  it('kleurt de code en houdt woordverschil en gedempte verplaatsing zichtbaar, en laat zich uitzetten', async () => {
    const fixture = TestBed.createComponent(ColorHost);
    const root = fixture.nativeElement as HTMLElement;
    const texts = (selector: string): (string | null)[] => [...root.querySelectorAll(selector)].map((element) => element.textContent);

    await vi.waitFor(() => expect(root.querySelectorAll('.tok-keyword').length).toBe(2));
    expect(texts('.is-added .tok-keyword')).toEqual(['return']);
    expect(texts('.is-added .tok-comment')).toEqual(['// oud']);
    // Het gewijzigde woord is een getal én gemarkeerd: kleur en markering liggen over elkaar.
    expect(texts('.is-added .tok-number.diff__word')).toEqual(['90']);
    expect(texts('.is-deleted .tok-number.diff__word')).toEqual(['60']);
    expect(texts('.is-deleted .diff__content')).toEqual(['return 60 // oud']);
    // De verplaatste (oude) regel blijft gedempt en gekleurd.
    expect(root.querySelector('.is-deleted.is-moved .tok-keyword')).not.toBeNull();

    TestBed.inject(DiffPreferences).syntax.set(false);
    await fixture.whenStable();
    await vi.waitFor(() => expect(root.querySelectorAll('.tok-keyword').length).toBe(0));
    expect(texts('.diff__word')).toEqual(['60', '90']);
    localStorage.removeItem('diff-syntax');
  });

  describe('naast elkaar', () => {
    beforeEach(() => {
      // De rijen zijn 1000px breed; zonder die maat blijft het half om half in CSS.
      vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(1000);
    });

    it('heeft onder elkaar geen scheiding en geen eigen scrollbalken', async () => {
      const { root } = await render();

      expect(root.querySelector('[role="separator"]')).toBeNull();
      expect(root.querySelectorAll('.diff__scrollbar')).toHaveLength(0);
    });

    it('heeft een versleepbare scheiding tussen oud en nieuw, die de verdeling onthoudt', async () => {
      const { host, root, stable } = await render();
      const viewer = root.querySelector<HTMLElement>('app-diff-viewer');

      host.mode.set('split');
      await stable();

      const divider = await vi.waitFor(() => {
        const found = root.querySelector<HTMLElement>('[role="separator"]');

        expect(found?.getAttribute('aria-valuenow')).toBe('500');

        return found as HTMLElement;
      });

      expect(root.querySelectorAll('.diff__scrollbar')).toHaveLength(2);
      expect(viewer?.style.getPropertyValue('--diff-left')).toBe('500px');

      divider.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true }));
      await stable();

      expect(TestBed.inject(DiffPreferences).splitRatio()).toBe(0.484);
      expect(viewer?.style.getPropertyValue('--diff-left')).toBe('484px');
      expect(localStorage.getItem('diff-split-ratio')).toBe('0.484');

      divider.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
      await stable();

      expect(viewer?.style.getPropertyValue('--diff-left')).toBe('500px');
    });

    it('houdt elke kant minstens 160px breed', async () => {
      const { host, root, stable } = await render();

      TestBed.inject(DiffPreferences).setSplitRatio(0.05);
      host.mode.set('split');
      await stable();

      expect(TestBed.inject(DiffPreferences).splitRatio()).toBe(0.1);
      await vi.waitFor(() => expect(root.querySelector('[role="separator"]')?.getAttribute('aria-valuenow')).toBe('160'));
    });
  });
});
