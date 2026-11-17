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
