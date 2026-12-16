import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TWO_HUNKS } from '../../testing/diff-fixture';
import { DiffMenuAction, DiffPanel } from './diff-panel';
import { DiffLines } from './diff-rows';

@Component({
  imports: [DiffPanel],
  template: `<app-diff-panel path="a.txt" storageKey="diff-panel-spec" [diff]="diff" [lineMenu]="lineMenu" />`,
})
class Host {

  readonly diff = TWO_HUNKS;
  readonly asked: DiffLines[] = [];
  readonly lineMenu = (lines: DiffLines): DiffMenuAction[] => {
    this.asked.push(lines);

    return [{ label: 'History of these lines', icon: 'history', hint: `${lines.new?.start}-${lines.new?.end}`, run: () => undefined }];
  };
}

@Component({
  imports: [DiffPanel],
  template: `<app-diff-panel path="a.txt" storageKey="diff-panel-spec" [diff]="diff" [comment]="comment" />`,
})
class CommentHost {

  readonly diff = TWO_HUNKS;
  readonly commented: DiffLines[] = [];
  readonly comment = (lines: DiffLines): void => {
    this.commented.push(lines);
  };
}

describe('DiffPanel', () => {
  beforeEach(() => {
    // jsdom rekent geen layout uit; zonder hoogte tekent virtual scroll geen enkele rij.
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(600);
    // En zonder layout heeft een Range geen getClientRects (selectedTextAt).
    Range.prototype.getClientRects = (): DOMRectList => [] as unknown as DOMRectList;
  });

  afterEach(() => {
    vi.restoreAllMocks();
    window.getSelection()?.removeAllRanges();
    delete (Range.prototype as Partial<Range>).getClientRects;
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  async function render(): Promise<{ root: HTMLElement; host: Host }> {

    const fixture = TestBed.createComponent(Host);

    fixture.autoDetectChanges();
    await fixture.whenStable();

    const root = fixture.nativeElement as HTMLElement;

    await vi.waitFor(() => expect(root.querySelectorAll('[data-line]').length).toBe(7));

    return { root, host: fixture.componentInstance };
  }

  function rightClick(target: Element): void {

    target.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 20, clientY: 20 }));
  }

  function hint(label: string): string | undefined {

    const item = [...document.querySelectorAll('.cdk-overlay-container .menu__item')].find((b) => b.querySelector(':scope > span')?.textContent?.trim() === label);

    return item?.querySelector('.menu__hint')?.textContent?.trim();
  }

  it('geeft de regel onder de muis aan het menu van de pagina', async () => {
    const { root, host } = await render();

    rightClick(root.querySelector('[data-line="0:3"] .diff__content') as Element);

    await vi.waitFor(() => expect(hint('History of these lines')).toBe('3-3'));
    expect(host.asked.at(-1)).toEqual({ old: { start: 3, end: 3 }, new: { start: 3, end: 3 }, functionLine: '' });
  });

  it('geeft de geselecteerde regels als de klik op de selectie valt', async () => {
    const { root, host } = await render();
    const first = root.querySelector('[data-line="0:0"] .diff__content')?.firstChild as Node;
    const last = root.querySelector('[data-line="0:2"] .diff__content') as Element;

    window.getSelection()?.setBaseAndExtent(first, 1, last.firstChild as Node, 2);
    rightClick(last);

    await vi.waitFor(() => expect(hint('History of these lines')).toBe('1-2'));
    expect(host.asked.at(-1)).toEqual({ old: { start: 1, end: 2 }, new: { start: 1, end: 2 }, functionLine: '' });

    // Een klik buiten de selectie: alleen die regel.
    rightClick(root.querySelector('[data-line="1:1"] .diff__content') as Element);
    await vi.waitFor(() => expect(hint('History of these lines')).toBe('21-21'));
  });

  it('heeft geen + zonder comment', async () => {
    const { root } = await render();

    expect(root.querySelector('[data-comment]')).toBeNull();
  });

  describe('commentaar', () => {
    async function renderComment(): Promise<{ root: HTMLElement; host: CommentHost }> {

      const fixture = TestBed.createComponent(CommentHost);

      fixture.autoDetectChanges();
      await fixture.whenStable();

      const root = fixture.nativeElement as HTMLElement;

      await vi.waitFor(() => expect(root.querySelectorAll('[data-line]').length).toBe(7));

      return { root, host: fixture.componentInstance };
    }

    function select(root: HTMLElement, from: string, to: string): void {

      const first = root.querySelector(`[data-line="${from}"] .diff__content`)?.firstChild as Node;
      const last = root.querySelector(`[data-line="${to}"] .diff__content`)?.firstChild as Node;

      window.getSelection()?.setBaseAndExtent(first, 0, last, 1);
    }

    it('geeft met de + de regel ervan, of de selectie als de regel erin valt', async () => {
      const { root, host } = await renderComment();

      root.querySelector<HTMLElement>('[data-line="1:1"] [data-comment]')?.click();
      expect(host.commented.at(-1)).toEqual({ old: null, new: { start: 21, end: 21 }, functionLine: '' });

      select(root, '0:0', '0:2');
      root.querySelector<HTMLElement>('[data-line="0:2"] [data-comment]')?.click();
      expect(host.commented.at(-1)).toEqual({ old: { start: 1, end: 2 }, new: { start: 1, end: 2 }, functionLine: '' });
    });

    it('schrijft met C bij de geselecteerde regels, maar niet in een tekstveld en niet zonder selectie', async () => {
      const { root, host } = await renderComment();

      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', bubbles: true }));
      expect(host.commented).toEqual([]);

      select(root, '1:0', '1:1');
      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', ctrlKey: true, bubbles: true }));
      expect(host.commented).toEqual([]);

      const field = document.createElement('textarea');

      document.body.appendChild(field);
      field.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', bubbles: true }));
      field.remove();
      expect(host.commented).toEqual([]);

      document.dispatchEvent(new KeyboardEvent('keydown', { key: 'c', bubbles: true }));
      expect(host.commented).toEqual([{ old: { start: 20, end: 20 }, new: { start: 20, end: 21 }, functionLine: '' }]);
    });
  });
});
