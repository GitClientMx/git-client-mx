import { RequestItem } from '../../core/wails/backend';
import { namesText, namesUser, numberQuery } from './dossier-issues-text';

/** Of van `user` een review van de pull request gevraagd is; zonder gebruiker nooit. */
export function reviewAskedOf(request: RequestItem, user: string): boolean {

  return namesUser(request.reviewers, user);
}

/** Van wie een review gevraagd is, voor de kolom: "you", de namen, of leeg als van niemand. Jij komt eerst. */
export function reviewerText(request: RequestItem, user: string): string {

  return namesText(request.reviewers, user);
}

/** Wat het filterveld vindt: een stuk van de titel, de auteur of een van de twee branches, of het nummer (`12` of `#12`). */
export function matchesRequest(request: RequestItem, text: string): boolean {

  const query = text.trim().toLowerCase();

  if (query === '') {
    return true;
  }

  const number = numberQuery(query);

  if (number !== null) {
    return String(request.number).startsWith(number);
  }

  return [request.title, request.author, request.head, request.base].some((value) => value.toLowerCase().includes(query));
}
