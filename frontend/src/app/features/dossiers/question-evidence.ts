import { AgentState, Terminal, WorktreeInfo } from '../../core/wails/backend';
import { DossierStep, step } from '../../shared/dossier/dossier-step';
import { listText, plural } from '../../shared/format';
import { EvidenceItem } from './review-evidence';
import { baseName } from '../../shared/paths';

/** Waar het question-dossier uit bestaat: de worktree van de agent en de terminals van de app. */
export interface QuestionSources {
  worktree: WorktreeInfo;
  terminals: readonly Terminal[];
}

/** De vraag van een agent, zoals hij hem meldde: `null` als hij niet (meer) op de gebruiker wacht. */
export interface AgentQuestion {
  text: string;
  options: string[];
  blocked: boolean;
  at: Date;
}

/** De vraag uit de laatste melding van de agent, als die waiting of blocked is. */
export function agentQuestion(worktree: WorktreeInfo | null): AgentQuestion | null {

  const status = worktree?.status ?? null;

  if (status === null || (status.state !== AgentState.AgentWaiting && status.state !== AgentState.AgentBlocked)) {
    return null;
  }

  const blocked = status.state === AgentState.AgentBlocked;
  const text = status.message.trim();

  return {
    text: text !== '' ? text : blocked ? 'I cannot continue without your help.' : 'I am waiting for your answer or approval.',
    options: status.options ?? [],
    blocked,
    at: status.at,
  };
}

/** De stappen van een vraag: Working · Asks you · Continues · You review. */
export function questionSteps(): DossierStep[] {

  return [step('Working', 'done'), step('Asks you', 'current'), step('Continues', 'todo'), step('You review', 'todo')];
}

/** De terminal van de app waarin Claude Code in deze worktree draait, of `null`. */
export function agentTerminal(sources: QuestionSources): Terminal | null {

  const path = sources.worktree.path.toLowerCase();

  return sources.terminals.find((terminal) => terminal.running && terminal.command === '' && terminal.path.toLowerCase() === path) ?? null;
}

/** De kaarten van het bewijs bij een vraag, wat tegenhoudt bovenaan. */
export function questionEvidence(sources: QuestionSources): EvidenceItem[] {

  const { worktree } = sources;
  const items: EvidenceItem[] = [];

  if (worktree.status?.state === AgentState.AgentBlocked) {
    items.push({ id: 'blocked', tone: 'danger', icon: 'stop', heading: 'The agent is stuck', detail: 'It cannot continue without your help' });
  }

  for (const editing of worktree.editing) {
    items.push({
      id: `editing:${editing.path}`,
      tone: 'warning',
      icon: 'branch',
      heading: `${editing.name} edits the same files`,
      detail: listText(editing.files.map(baseName)),
    });
  }

  if (agentTerminal(sources) !== null) {
    items.push({ id: 'delivery', tone: 'success', icon: 'terminal', heading: 'Runs in this app', detail: 'Your answer goes straight into its Claude Code, and it picks up right away' });
  } else {
    items.push({ id: 'delivery', tone: 'muted', icon: 'copy', heading: 'Not running in this app', detail: 'Your answer goes to the clipboard; paste it into its Claude Code session' });
  }

  if (worktree.ahead > 0) {
    items.push({ id: 'commits', tone: 'muted', icon: 'commit', heading: `${plural(worktree.ahead, 'commit')} so far`, detail: `Latest: ${worktree.subject}` });
  }

  if (worktree.changed > 0) {
    items.push({ id: 'changed', tone: 'muted', icon: 'file', heading: `${plural(worktree.changed, 'file')} changed, not committed`, detail: 'Work in progress in its worktree' });
  }

  return items;
}

/** Het antwoord dat verstuurd wordt: de gekozen optie, of wat de gebruiker zelf schreef. */
export function chosenAnswer(options: readonly string[], choice: number, own: string): string {

  return choice >= 0 && choice < options.length ? options[choice] : own.trim();
}
