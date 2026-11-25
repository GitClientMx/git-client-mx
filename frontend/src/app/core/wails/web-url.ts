import { AppError } from './app-error';

/**
 * Controleert dat `url` een webadres is dat de browser veilig kan openen en geeft de genormaliseerde vorm terug.
 *
 * Adressen komen uit forge-JSON (`html_url`, `web_url`, `release.url`), dus van een server die niet te vertrouwen hoeft te
 * zijn. Wails blokkeert zelf alleen `javascript:`, `data:`, `file:` en `ftp:`; elk ander schema gaat naar de protocol-handler
 * van het systeem (`ms-msdt:`, `search-ms:`, of `C:/pad/programma.exe`, dat als schema "c" telt). Daarom laten we alleen
 * `http:` en `https:` met een host door, en geven we de geparste vorm door, zodat wat we controleren ook is wat opent.
 */
export function checkedWebUrl(url: string): string {

  let parsed: URL;

  try {
    parsed = new URL(url);
  } catch {
    throw new AppError('invalid_argument', 'the address is not a valid web address');
  }

  if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') {
    throw new AppError('invalid_argument', `the app only opens http and https addresses, not ${parsed.protocol}`);
  }

  if (parsed.hostname === '') {
    throw new AppError('invalid_argument', 'the web address has no host');
  }

  return parsed.href;
}
