import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TWO_HUNKS } from '../../testing/diff-fixture';
import { DiffMode, DiffViewer, HunkAction, LineToggle } from './diff-viewer';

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
  readonly actions: HunkAction[] = [{ id: 'stage', label: 'Hunk stagen' }];
  readonly toggles: LineToggle[] = [];
  readonly hunkActions: { hunk: number; action: string }[] = [];
}

describe('DiffViewer', () => {
  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
  });

  afterEach(() => vi.restoreAllMocks());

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
});
