import { Clipboard } from '@angular/cdk/clipboard';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TextMenu } from './text-menu';

@Component({
  imports: [TextMenu],
  template: `
    <input id="field" value="hallo wereld" />
    <input id="locked" value="alleen lezen" readonly />
    <p id="text">Losse tekst</p>
    <app-text-menu />
  `,
})
class Host {}

describe('TextMenu', () => {
  let root: HTMLElement;

  beforeEach(async () => {
    const fixture = TestBed.createComponent(Host);

    root = fixture.nativeElement as HTMLElement;
    await fixture.whenStable();
  });

  afterEach(() => {
    vi.restoreAllMocks();
    Reflect.deleteProperty(document, 'execCommand');
    Reflect.deleteProperty(navigator, 'clipboard');
    document.getSelection()?.removeAllRanges();
    document.querySelectorAll('.cdk-overlay-container').forEach((container) => (container.innerHTML = ''));
  });

  function element<T extends HTMLElement>(id: string): T {

    return root.querySelector<T>(`#${id}`) as T;
  }

  function rightClick(target: Element, init: MouseEventInit = {}): MouseEvent {

    const event = new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 10, clientY: 10, ...init });

    target.dispatchEvent(event);

    return event;
  }

  function items(): HTMLButtonElement[] {

    return [...document.querySelectorAll<HTMLButtonElement>('.cdk-overlay-container .menu__item')];
  }

  function item(label: string): HTMLButtonElement | undefined {

    return items().find((b) => b.textContent?.trim() === label);
  }

  it('laat het menu van de webview nooit zien, ook niet waar geen menu is, en houdt de rechtsklik bij Wails weg', () => {
    // Zoals de runtime van Wails, die op window over het menu van de webview beslist.
    const wails = vi.fn();

    window.addEventListener('contextmenu', wails);
    const event = rightClick(element('text'));
    window.removeEventListener('contextmenu', wails);

    expect(event.defaultPrevented).toBe(true);
    expect(wails).not.toHaveBeenCalled();
    expect(items()).toHaveLength(0);
  });

  it('laat met Shift de rechtsklik aan Wails, voor Inspecteren', () => {
    // Na het menu, op document: daar is de rechtsklik nog niet tegengehouden. Op window beslist
    // Wails (als de runtime geladen is); in een ontwikkelbuild laat die het menu van de webview staan.
    const afterMenu = vi.fn((event: Event) => event.defaultPrevented);
    const wails = vi.fn();

    document.addEventListener('contextmenu', afterMenu);
    window.addEventListener('contextmenu', wails);
    rightClick(element('text'), { shiftKey: true });
    document.removeEventListener('contextmenu', afterMenu);
    window.removeEventListener('contextmenu', wails);

    expect(afterMenu.mock.results[0].value).toBe(false);
    expect(wails).toHaveBeenCalledTimes(1);
    expect(items()).toHaveLength(0);
  });

  it('blijft open als de knop pas daarna losgelaten wordt, zoals op Linux en macOS', () => {
    const field = element<HTMLInputElement>('field');

    rightClick(field, { button: 2 });
    field.dispatchEvent(new MouseEvent('auxclick', { bubbles: true, button: 2 }));

    expect(item('Select all')).toBeDefined();

    // Een volgende klik ernaast sluit het wel.
    element('text').click();

    expect(items()).toHaveLength(0);
  });

  it('laat een paneel met een eigen menu voorgaan', () => {
    const text = element('text');

    // Zoals een CDK-contextmenu: dat stopt de rechtsklik.
    text.addEventListener('contextmenu', (event) => {
      event.preventDefault();
      event.stopPropagation();
    });
    rightClick(text);

    expect(items()).toHaveLength(0);
  });

  it('opent op een invoerveld knippen, kopiëren, plakken en alles selecteren', async () => {
    const field = element<HTMLInputElement>('field');
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);

    field.setSelectionRange(0, 5);
    rightClick(field);

    await vi.waitFor(() => expect(items().map((b) => b.textContent?.trim())).toEqual(['Cut', 'Copy', 'Paste', 'Select all']));
    item('Copy')?.click();

    expect(copy).toHaveBeenCalledWith('hallo');
    expect(document.activeElement).toBe(field);
  });

  it('kan zonder selectie niet knippen of kopiëren, en in een veld dat alleen leest niet knippen of plakken', async () => {
    const field = element<HTMLInputElement>('field');

    field.setSelectionRange(0, 0);
    rightClick(field);
    await vi.waitFor(() => expect(item('Paste')).toBeDefined());

    expect(item('Cut')?.disabled).toBe(true);
    expect(item('Copy')?.disabled).toBe(true);
    expect(item('Paste')?.disabled).toBe(false);

    const locked = element<HTMLInputElement>('locked');

    locked.setSelectionRange(0, 6);
    rightClick(locked);
    await vi.waitFor(() => expect(item('Copy')?.disabled).toBe(false));

    expect(item('Cut')?.disabled).toBe(true);
    expect(item('Paste')?.disabled).toBe(true);
  });

  it('sluit met Escape alleen het menu, niet een dialoog eronder, en gaat terug naar het veld', async () => {
    const field = element<HTMLInputElement>('field');
    // Een dialoog van de CDK luistert op body naar Escape.
    const dialog = vi.fn();

    document.body.addEventListener('keydown', dialog);
    field.setSelectionRange(0, 5);
    rightClick(field);
    await vi.waitFor(() => expect(item('Copy')).toBeDefined());

    item('Copy')?.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', keyCode: 27, bubbles: true }));
    await vi.waitFor(() => expect(items()).toHaveLength(0));
    document.body.removeEventListener('keydown', dialog);

    expect(dialog).not.toHaveBeenCalled();
    expect(document.activeElement).toBe(field);
    expect([field.selectionStart, field.selectionEnd]).toEqual([0, 5]);
  });

  it('plakt de tekst van het klembord over de selectie', async () => {
    const field = element<HTMLInputElement>('field');
    const exec = vi.fn().mockReturnValue(true);

    Object.defineProperty(navigator, 'clipboard', { value: { readText: vi.fn().mockResolvedValue('wereldje') }, configurable: true });
    // jsdom kent execCommand niet; in de webview voegt die de tekst in met ongedaan maken erbij.
    Object.defineProperty(document, 'execCommand', { value: exec, configurable: true });

    field.setSelectionRange(6, 12);
    rightClick(field);
    await vi.waitFor(() => expect(item('Paste')).toBeDefined());
    item('Paste')?.click();

    await vi.waitFor(() => expect(exec).toHaveBeenCalledWith('insertText', false, 'wereldje'));
    expect(document.activeElement).toBe(field);
    expect([field.selectionStart, field.selectionEnd]).toEqual([6, 12]);
  });

  it('kopieert geselecteerde tekst als de muis erop staat', async () => {
    const copy = vi.spyOn(TestBed.inject(Clipboard), 'copy').mockReturnValue(true);
    const text = element('text');
    const range = document.createRange();

    // jsdom rekent geen layout uit: de selectie ligt hier tussen (0, 0) en (100, 20).
    range.getClientRects = (): DOMRectList => Object.assign([new DOMRect(0, 0, 100, 20)], { item: () => null });
    range.selectNodeContents(text);
    document.getSelection()?.removeAllRanges();
    document.getSelection()?.addRange(range);

    rightClick(text, { clientX: 300, clientY: 300 });
    expect(items()).toHaveLength(0);

    rightClick(text);
    await vi.waitFor(() => expect(items().map((b) => b.textContent?.trim())).toEqual(['Copy']));
    item('Copy')?.click();

    expect(copy).toHaveBeenCalledWith('Losse tekst');
  });
});
