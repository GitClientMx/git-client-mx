import { IssueDetails } from '../../core/wails/backend';
import { MAX_TASK } from './agent-rules';
import { NewAgentInitial } from './new-agent-dialog';

/** De naam van de worktree voor een issue: `issue-12`. */
export function issueAgentName(number: number): string {

  return `issue-${number}`;
}

/**
 * Het nummer uit wat de gebruiker typte: `12`, `#12`, of het adres van de issue (`https://…/issues/12`). `null` als er geen
 * nummer aan het eind staat.
 */
export function parseIssueNumber(text: string): number | null {

  const found = /(\d{1,9})\s*$/.exec(text.trim());
  const number = found === null ? 0 : Number(found[1]);

  return number >= 1 ? number : null;
}

/** De sleutel uit wat de gebruiker typte (`PROJ-45`, of het adres `https://…/browse/PROJ-45`); `null` als er geen aan het eind staat. */
export function parseIssueKey(text: string): string | null {

  const found = /(?:^|[/\s])([A-Za-z][A-Za-z0-9]{1,9}-\d{1,9})\s*$/.exec(text.trim());

  return found === null ? null : found[1].toUpperCase();
}

/** Hoe de issue heet in een opdracht: `PROJ-45` bij een tracker, `#12` bij de forge. */
function issueLabel(issue: IssueDetails): string {

  return issue.key === '' ? `#${issue.number}` : issue.key;
}

/**
 * De opdracht voor een agent uit een issue: de titel, de beschrijving en de verwijzing. Is het meer dan een opdracht mag
 * zijn (`MAX_TASK`), dan wordt de beschrijving afgekapt en zegt de tekst waar de rest staat. De gebruiker leest en
 * verandert de tekst in de dialoog voor er een agent mee start: de tekst komt van een derde.
 */
export function issueTask(issue: IssueDetails): string {

  const head = `Work on issue ${issueLabel(issue)}: ${issue.title}\n\n`;
  const tail = issue.url === '' ? '' : `\n\nIssue: ${issue.url}`;
  const body = issue.body.trim();
  const note = '\n\n[The description was cut here.]';

  if (head.length + body.length + tail.length <= MAX_TASK) {
    return head + body + tail;
  }

  return head + body.slice(0, Math.max(0, MAX_TASK - head.length - note.length - tail.length)).trimEnd() + note + tail;
}

/** Wat New agent voor een issue al invult: de naam `issue-<nummer>`, de opdracht, en de issue zelf voor het kaartje bovenaan. */
export function issueInitial(issue: IssueDetails): NewAgentInitial {

  return {
    name: issue.key === '' ? issueAgentName(issue.number) : `issue-${issue.key.toLowerCase()}`,
    task: issueTask(issue),
    issue: {
      number: issue.number,
      ...(issue.key === '' ? {} : { key: issue.key }),
      title: issue.title,
      url: issue.url,
      state: issue.state,
      ...(issue.hidden ? { hidden: true } : {}),
    },
  };
}
