import { insertText } from './insert-text';

function field(value: string, start: number, end = start): HTMLTextAreaElement {

  const element = document.createElement('textarea');

  document.body.append(element);
  element.value = value;
  element.setSelectionRange(start, end);

  return element;
}

describe('insertText', () => {

  afterEach(() => document.body.replaceChildren());

  it('zet de tekst op de cursor, met een spatie als er een woord voor staat', () => {
    const element = field('Fix the bug', 7);

    insertText(element, 'big');

    expect(element.value).toBe('Fix the big bug');
    // De cursor staat achter wat er is ingevoegd, niet aan het eind.
    expect(element.selectionStart).toBe('Fix the big'.length);
  });

  it('vervangt de selectie', () => {
    const element = field('Fix the bug', 4, 7);

    insertText(element, 'a');

    expect(element.value).toBe('Fix a bug');
  });

  it('zet geen spatie in een leeg veld of na een spatie of nieuwe regel', () => {
    const empty = field('', 0);
    const spaced = field('one ', 4);
    const lined = field('one\n', 4);

    insertText(empty, ' hello ');
    insertText(spaced, 'two');
    insertText(lined, 'three');

    expect([empty.value, spaced.value, lined.value]).toEqual(['hello', 'one two', 'one\nthree']);
  });

  it('meldt het als getypt, zodat Angular het veld bijwerkt', () => {
    const element = field('', 0);
    const seen = vi.fn();

    element.addEventListener('input', seen);
    insertText(element, 'hello');

    expect(seen).toHaveBeenCalledTimes(1);
  });

  it('doet niets met lege tekst', () => {
    const element = field('abc', 3);
    const seen = vi.fn();

    element.addEventListener('input', seen);
    insertText(element, '   ');

    expect(element.value).toBe('abc');
    expect(seen).not.toHaveBeenCalled();
  });
});
