import { AppError, ErrorCode } from './app-error';

const MESSAGES: Record<ErrorCode, string> = {
  invalid_argument: 'De app gaf een ongeldige waarde door aan de backend.',
  git_not_found: 'Git is niet gevonden. Installeer git en zorg dat het op het PATH staat.',
  not_found: 'Deze map bestaat niet (meer).',
  not_repository: 'Deze map hoort niet bij een git-werkmap.',
  not_open: 'Deze repository is niet (meer) open.',
  nothing_to_commit: 'Er is niets gestaged om te committen.',
  invalid_branch_name: 'Dat is geen geldige branchnaam: geen spaties, "..", "~", "^", ":", "?", "*", "[" of "\\", en niet eindigen op ".lock" of "/".',
  not_merged: 'Deze branch heeft commits die nergens anders staan.',
  no_upstream: 'Deze branch heeft nog geen upstream. Push hem eerst.',
  no_remote: 'Er is geen remote om naar te pushen. Voeg er een toe met "git remote add".',
  detached: 'HEAD is losgekoppeld. Wissel eerst naar een branch.',
  needs_strategy: 'Kies of je wilt mergen of rebasen.',
  push_rejected: 'De remote heeft commits die jij nog niet hebt. Doe eerst een pull.',
  conflict: 'Er zijn conflicten. Los ze op bij Wijzigingen en commit daarna, of breek de merge of rebase af in de terminal.',
  busy: 'Er loopt al een synchronisatie voor deze repository.',
  stale_diff: 'Het bestand is intussen veranderd. De diff is ververst; kies de regels opnieuw.',
  partial_not_supported: 'Dit bestand kan alleen in zijn geheel (binair, hernoemd of met een conflict).',
  git_failed: 'Git gaf een fout.',
  unsupported: 'Dit kan op dit besturingssysteem nog niet.',
  aborted: 'De actie is afgebroken; er is niets veranderd.',
  cancelled: 'De actie is afgebroken.',
  internal: 'Er ging intern iets mis.',
  unknown: 'Er ging iets mis in de verbinding met de backend.',
};

/**
 * Een melding voor de gebruiker bij een fout van de backend.
 */
export function describeError(error: AppError): string {

  return MESSAGES[error.code];
}
