import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';

import { createFakeBackend, provideFakeBackend } from '../../testing/fake-backend';
import { Shortcuts } from '../palette/shortcuts';
import { ShortcutSettings } from './shortcut-settings';
import { allowHeavySpec } from '../../testing/heavy-spec';

// Zwaar: de eerste test laadt lazy chunks en rendert veel in jsdom; zie testing/heavy-spec.ts.
allowHeavySpec();

describe('ShortcutSettings', () => {
  let fixture: ComponentFixture<ShortcutSettings>;
  let element: HTMLElement;

  beforeEach(async () => {
    localStorage.clear();
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideFakeBackend(createFakeBackend())] });
    fixture = TestBed.createComponent(ShortcutSettings);
    element = fixture.nativeElement as HTMLElement;
    await fixture.whenStable();
  });

  function row(name: string): HTMLElement {

    return [...element.querySelectorAll<HTMLElement>('.shortcuts__row')].find((item) => item.querySelector('.shortcuts__name')?.textContent?.includes(name)) as HTMLElement;
  }

  /** De namen van de knoppen zoals de gebruiker ze kent, en hoe ze in de regel heten. */
  const ACTIONS: Record<string, string> = { Change: 'Change the shortcut of', Clear: 'Remove the shortcut of', Default: 'Restore the default of' };

  function button(item: HTMLElement, label: string): HTMLButtonElement {

    const aria = ACTIONS[label];

    return [...item.querySelectorAll<HTMLButtonElement>('button')].find((candidate) =>
      aria === undefined ? candidate.textContent?.replace(/\s+/g, ' ').trim() === label : candidate.getAttribute('aria-label')?.startsWith(aria),
    ) as HTMLButtonElement;
  }

  /** De toetsen van een regel zoals "Ctrl+Shift+F", of "None". */
  function keys(item: HTMLElement): string | null {

    return item.querySelector('.shortcuts__keys, .shortcuts__none')?.getAttribute('title') ?? null;
  }

  async function press(init: KeyboardEventInit): Promise<void> {

    element.querySelector<HTMLElement>('.shortcuts__capture')?.dispatchEvent(new KeyboardEvent('keydown', { bubbles: true, cancelable: true, ...init }));
    await fixture.whenStable();
  }

  async function search(text: string): Promise<void> {

    const input = element.querySelector<HTMLInputElement>('.shortcuts__input') as HTMLInputElement;

    input.value = text;
    input.dispatchEvent(new Event('input'));
    await fixture.whenStable();
  }

  function names(): string[] {

    return [...element.querySelectorAll('.shortcuts__name')].map((item) => item.textContent?.trim() ?? '');
  }

  it('shows the default shortcuts, also without a repository', () => {
    expect(keys(row('Fetch'))).toBe('Ctrl+Shift+F');
    expect(keys(row('Go to Changes'))).toBe('Ctrl+1');
  });

  it('changes a shortcut and can put it back', async () => {
    const shortcuts = TestBed.inject(Shortcuts);

    button(row('Fetch'), 'Change').click();
    await fixture.whenStable();
    await press({ key: 'U', ctrlKey: true, shiftKey: true });

    expect(shortcuts.of('sync.fetch')?.label).toBe('Ctrl+Shift+U');
    expect(keys(row('Fetch'))).toBe('Ctrl+Shift+U');

    button(row('Fetch'), 'Default').click();
    await fixture.whenStable();

    expect(shortcuts.of('sync.fetch')?.label).toBe('Ctrl+Shift+F');
  });

  it('removes a shortcut, and resets everything', async () => {
    const shortcuts = TestBed.inject(Shortcuts);

    button(row('Fetch'), 'Clear').click();
    await fixture.whenStable();

    expect(keys(row('Fetch'))).toBe('None');
    expect(shortcuts.of('sync.fetch')).toBeUndefined();

    button(element, 'Reset all to defaults').click();
    await fixture.whenStable();

    expect(shortcuts.of('sync.fetch')?.label).toBe('Ctrl+Shift+F');
  });

  it('warns about a clash and only takes the key over after a click', async () => {
    const shortcuts = TestBed.inject(Shortcuts);

    button(row('Go to History'), 'Change').click();
    await fixture.whenStable();
    await press({ key: '1', ctrlKey: true });

    expect(row('Go to History').textContent).toMatch(/already runs\s+Go to Changes/);
    expect(shortcuts.of('view.history')?.label).toBe('Ctrl+2');

    button(row('Go to History'), 'Use it here').click();
    await fixture.whenStable();

    expect(shortcuts.of('view.history')?.label).toBe('Ctrl+1');
    expect(shortcuts.of('view.changes')).toBeUndefined();
  });

  it('explains why a key does not work, and cancels on Escape', async () => {
    button(row('Fetch'), 'Change').click();
    await fixture.whenStable();
    await press({ key: 'm' });

    expect(row('Fetch').textContent).toContain('Hold Ctrl');

    await press({ key: 'Escape' });

    expect(element.querySelector('.shortcuts__capture')).toBeNull();
    expect(TestBed.inject(Shortcuts).of('sync.fetch')?.label).toBe('Ctrl+Shift+F');
  });

  it('puts the commands under a heading per group', () => {
    const headings = [...element.querySelectorAll('.shortcuts__heading')].map((item) => item.textContent?.trim());

    expect(headings.length).toBeGreaterThan(1);
    expect(new Set(headings).size).toBe(headings.length);
    expect(element.querySelector('.shortcuts__group .shortcuts__row')).not.toBeNull();
  });

  it('puts Reset all to defaults above the list', () => {
    const reset = button(element, 'Reset all to defaults');

    expect(reset.compareDocumentPosition(element.querySelector('.shortcuts__list') as Node) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('searches on the name of a command', async () => {
    await search('go to chan');

    expect(names()).toEqual(['Go to Changes']);
    expect(element.querySelector('.shortcuts__empty')).toBeNull();
  });

  it('searches on a key, however it is typed', async () => {
    await search('ctrl shift f');

    expect(names()).toContain('Fetch');

    await search('Ctrl+1');

    expect(names()).toContain('Go to Changes');
    expect(names()).not.toContain('Fetch');
  });

  it('says so when nothing matches, and shows everything again when cleared', async () => {
    const all = names().length;

    await search('zzzz');

    expect(names()).toEqual([]);
    expect(element.querySelector('.shortcuts__empty')?.textContent).toContain('No commands or keys match “zzzz”');

    await search('');

    expect(names().length).toBe(all);
  });

  it('keeps Change, Clear and the clash question working on a filtered list', async () => {
    const shortcuts = TestBed.inject(Shortcuts);

    await search('go to history');
    button(row('Go to History'), 'Change').click();
    await fixture.whenStable();
    await press({ key: '1', ctrlKey: true });

    expect(row('Go to History').textContent).toMatch(/already runs\s+Go to Changes/);

    button(row('Go to History'), 'Try other keys').click();
    await fixture.whenStable();

    // Andere toetsen: hij neemt meteen weer op; Escape stopt dat.
    expect(element.querySelector('.shortcuts__capture')).not.toBeNull();
    await press({ key: 'Escape' });

    expect(shortcuts.of('view.history')?.label).toBe('Ctrl+2');

    button(row('Go to History'), 'Clear').click();
    await fixture.whenStable();

    expect(shortcuts.of('view.history')).toBeUndefined();
  });

  it('shows only the commands with keys, or the ones you changed', async () => {
    const shortcuts = TestBed.inject(Shortcuts);

    button(element, 'Changed 0').click();
    await fixture.whenStable();
    expect(names()).toEqual([]);

    shortcuts.clear('sync.fetch');
    await fixture.whenStable();
    button(element, 'Changed 1').click();
    await fixture.whenStable();
    expect(names()).toEqual(['Fetch']);
  });
});
