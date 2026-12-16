import { DestroyRef } from '@angular/core';

/**
 * De geselecteerde tekst als de muis erop staat, anders een lege string. Een contextmenu kopieert
 * zo alleen wat de gebruiker aanwijst, zoals een browser dat ook doet; een selectie ergens anders
 * op de pagina telt niet.
 */
export function selectedTextAt(event: MouseEvent): string {

  const selection = window.getSelection();

  if (selection === null || selection.isCollapsed) {
    return '';
  }

  for (let i = 0; i < selection.rangeCount; i++) {
    const rects = Array.from(selection.getRangeAt(i).getClientRects());

    if (rects.some((rect) => event.clientX >= rect.left && event.clientX <= rect.right && event.clientY >= rect.top && event.clientY <= rect.bottom)) {
      return selection.toString();
    }
  }

  return '';
}

/**
 * Roept handler aan bij elke rechtsklik in element, vóór de contextmenu's van de CDK erin. Zo'n
 * menu zet bij openen de focus op zijn eerste item, en dat kan de tekstselectie opheffen (jsdom
 * doet dat); in de capture-fase is de selectie er nog. Stopt als ref verdwijnt.
 */
export function beforeContextMenus(element: HTMLElement, handler: (event: MouseEvent) => void, ref: DestroyRef): void {

  element.addEventListener('contextmenu', handler, { capture: true });
  ref.onDestroy(() => element.removeEventListener('contextmenu', handler, { capture: true }));
}

/**
 * De regels waarop een rechtsklik slaat: elke regel is een element met `data-<name>` (zoals
 * `data-line`). Valt de klik op een regel die (deels) geselecteerd is, dan de regels waar de
 * selectie begint en eindigt; anders alleen de aangeklikte regel. `null` buiten een regel.
 */
export function linesAt(event: MouseEvent, name: string): { from: string; to: string } | null {

  const attribute = `data-${name}`;
  const row = event.target instanceof Element ? event.target.closest(`[${attribute}]`) : null;
  const clicked = row?.getAttribute(attribute) ?? null;
  const selection = window.getSelection();

  if (row !== null && selection !== null && !selection.isCollapsed && selection.containsNode(row, true)) {
    const from = valueAt(selection.anchorNode, attribute) ?? clicked;
    const to = valueAt(selection.focusNode, attribute) ?? clicked;

    if (from !== null && to !== null) {
      return { from, to };
    }
  }

  return clicked === null ? null : { from: clicked, to: clicked };
}

/**
 * De regels van de tekstselectie binnen `root`: waar de selectie begint en eindigt, als elementen met `data-<name>`.
 * `null` zonder selectie, of als die niet (helemaal) in `root` ligt of niet op regels valt. Voor een toets in plaats
 * van een klik, zoals C om commentaar te schrijven.
 */
export function selectedLinesIn(root: Element, name: string): { from: string; to: string } | null {

  const selection = window.getSelection();

  if (selection === null || selection.isCollapsed || !root.contains(selection.anchorNode) || !root.contains(selection.focusNode)) {
    return null;
  }

  const attribute = `data-${name}`;
  const from = valueAt(selection.anchorNode, attribute);
  const to = valueAt(selection.focusNode, attribute);

  return from === null || to === null ? null : { from, to };
}

/** De waarde van een attribuut op het dichtstbijzijnde element eromheen dat het heeft. */
function valueAt(node: Node | null, attribute: string): string | null {

  const element = node instanceof Element ? node : (node?.parentElement ?? null);

  return element?.closest(`[${attribute}]`)?.getAttribute(attribute) ?? null;
}

/**
 * Of het klembord te lezen is; `false` alleen als dat zeker niet mag, zoals in een browser die
 * het weigert (de servermodus). Dan staat Plakken in een menu uit en plakt de gebruiker met het
 * toetsenbord, wat wel altijd mag.
 */
export async function canReadClipboard(): Promise<boolean> {

  try {
    // Nog niet in de typen van TypeScript, wel in Chromium en WebKit.
    const status = await navigator.permissions.query({ name: 'clipboard-read' as PermissionName });

    return status.state !== 'denied';
  } catch {
    return true;
  }
}

/**
 * De tekst op het klembord, of `null` als de webview die niet geeft. Lezen mag zonder vraag aan
 * de gebruiker: het venster staat dat toe (main.go). In de servermodus beslist de browser.
 */
export async function readClipboardText(): Promise<string | null> {

  try {
    return await navigator.clipboard.readText();
  } catch {
    return null;
  }
}
