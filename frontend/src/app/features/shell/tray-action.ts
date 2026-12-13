/** Wat het menu van het tray-icoon het venster laat doen; de ID's komen van `desktop.TrayMenu` in de backend. */
export type TrayAction =
  | { readonly kind: 'fetch' }
  | { readonly kind: 'settings' }
  | { readonly kind: 'terminal' }
  | { readonly kind: 'cockpit' }
  | { readonly kind: 'update' }
  | { readonly kind: 'open'; readonly path: string };

const OPEN_PREFIX = 'open:';

/** Leest het ID van een klik in het tray-menu; `null` bij een ID dat deze versie niet kent of een recente repository zonder pad. */
export function parseTrayAction(id: string): TrayAction | null {

  switch (id) {
    case 'fetch':
    case 'settings':
    case 'terminal':
    case 'cockpit':
    case 'update':
      return { kind: id };
    default:
      break;
  }

  if (id.startsWith(OPEN_PREFIX) && id.length > OPEN_PREFIX.length) {
    return { kind: 'open', path: id.slice(OPEN_PREFIX.length) };
  }

  return null;
}
