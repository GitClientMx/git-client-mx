/**
 * Voegt tekst in een veld in op de cursor (of vervangt de selectie), met een spatie ertussen als
 * de tekst anders aan een woord vast zou zitten. Daarna krijgt het veld een `input`-event, zodat
 * Angular en de bewaker van het veld het zien alsof er getypt is.
 */
export function insertText(field: HTMLInputElement | HTMLTextAreaElement, text: string): void {

  const clean = text.trim();

  if (clean === '') {
    return;
  }

  const start = field.selectionStart ?? field.value.length;
  const end = field.selectionEnd ?? start;
  const before = field.value.slice(0, start);
  const glue = before !== '' && !/\s$/.test(before) ? ' ' : '';

  field.focus();
  field.setRangeText(glue + clean, start, end, 'end');
  field.dispatchEvent(new Event('input', { bubbles: true }));
}
