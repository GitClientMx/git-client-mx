import { AppError, ErrorCode } from './app-error';

const MESSAGES: Record<ErrorCode, string> = {
  invalid_argument: 'De app gaf een ongeldige waarde door aan de backend.',
  git_not_found: 'Git is niet gevonden. Installeer git en zorg dat het op het PATH staat.',
  not_found: 'Deze map bestaat niet (meer).',
  not_repository: 'Deze map hoort niet bij een git-werkmap.',
  git_failed: 'Git gaf een fout.',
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
