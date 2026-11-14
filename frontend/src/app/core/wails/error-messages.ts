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
  conflict: 'Er zijn conflicten. Los ze op bij Wijzigingen en ga daarna verder via de balk bovenaan.',
  busy: 'Er loopt al een synchronisatie, merge of rebase voor deze repository.',
  stale_diff: 'Het bestand is intussen veranderd. De diff is ververst; kies de regels opnieuw.',
  partial_not_supported: 'Dit bestand kan alleen in zijn geheel (binair, hernoemd of met een conflict).',
  operation_in_progress: 'Er loopt al een merge, rebase, cherry-pick of revert. Rond die eerst af of breek hem af.',
  no_operation: 'Er loopt geen merge of rebase (meer).',
  empty_step: 'Na het oplossen voegt deze commit niets meer toe. Sla hem over.',
  not_conflicted: 'Dit bestand heeft geen conflict meer.',
  markers_remaining: 'Er staan nog conflictmarkeringen in het bestand.',
  local_changes: 'Je lokale wijzigingen staan in de weg: git zou ze overschrijven.',
  nothing_to_stash: 'Er zijn geen lokale wijzigingen om op te bergen.',
  stale_stash: 'De lijst met stashes is intussen veranderd. Kies de stash opnieuw.',
  undo_blocked: 'Dit kan niet meer ongedaan gemaakt worden.',
  invalid_tag_name: 'Dat is geen geldige tagnaam: geen spaties, "..", "~", "^", ":", "?", "*", "[" of "\\".',
  git_failed: 'Git gaf een fout.',
  unsupported: 'Dit kan de app (nog) niet.',
  aborted: 'De actie is afgebroken; er is niets veranderd.',
  cancelled: 'De actie is afgebroken.',
  internal: 'Er ging intern iets mis.',
  assistant_no_key: 'Koppel eerst een API-sleutel van Anthropic bij Instellingen.',
  assistant_key_shape: 'Dit lijkt geen API-sleutel van Anthropic: die begint met "sk-ant-".',
  assistant_key_rejected: 'Anthropic accepteerde de sleutel niet.',
  assistant_busy: 'Claude is nog bezig met het vorige antwoord.',
  assistant_no_conversation: 'Dit gesprek bestaat niet meer. Begin een nieuw gesprek.',
  assistant_empty: 'Typ eerst een vraag.',
  assistant_restore_failed: 'Terugzetten naar het herstelpunt is mislukt.',
  assistant_nothing_staged: 'Er is niets gestaged om een bericht voor te schrijven.',
  assistant_problem: 'Claude kon geen antwoord geven.',
  assistant_no_conflicts: 'Er staan geen conflicten meer in het resultaat.',
  update_failed: 'Codeberg was niet te bereiken, of gaf iets onverwachts.',
  update_checksum: 'De opgehaalde installer klopt niet met de controlesom van de release. Hij is weggegooid; er is niets geïnstalleerd.',
  update_no_installer: 'Deze release heeft geen installer voor deze computer.',
  unknown: 'Er ging iets mis in de verbinding met de backend.',
};

/**
 * Een melding voor de gebruiker bij een fout van de backend.
 */
export function describeError(error: AppError): string {

  return MESSAGES[error.code];
}
