import { PromptLabel, PromptLabelModel, PromptRecord, PromptSuggestion } from '../../core/wails/backend';

/** De uitkomsten waarop de bibliotheek filtert; `all` toont alles. */
export type PromptOutcome = 'open' | 'clean' | 'repaired' | 'rejected' | 'outside';

/** Een stuk van een opdracht: gewone tekst, of een `{plaats}`-veld dat de gebruiker nog invult. */
export interface PromptPart {
  text: string;
  field: boolean;
}

/** Een `{plaats}`-veld: accolades om een korte naam, zonder accolades of regeleinde erin. */
const FIELD = /\{[^{}\n]{1,40}\}/g;

/** De uitkomst van een opdracht, zoals de filters en de aantallen hem tellen (zie `PromptLibraryOf` in Go). */
export function outcomeOf(record: PromptRecord): PromptOutcome {

  if (record.outcome === 'rejected') {
    return 'rejected';
  }

  if (record.outcome === 'merged' && record.outside) {
    return 'outside';
  }

  if (record.outcome === 'merged') {
    return record.rounds === 0 ? 'clean' : 'repaired';
  }

  return 'open';
}

/** De uitkomst in woorden voor de gebruiker. */
export function outcomeText(record: PromptRecord): string {

  switch (outcomeOf(record)) {
    case 'clean':
      return 'Merged without a repair round';
    case 'repaired':
      return `Merged after ${record.rounds} ${record.rounds === 1 ? 'round' : 'rounds'}`;
    case 'rejected':
      return 'Rejected';
    case 'outside':
      return 'Merged outside the queue';
    default:
      return 'Open';
  }
}

/** De naam van een filter, met de aantallen erbij als de aanroeper die meegeeft. */
export function outcomeFilterName(outcome: PromptOutcome | 'all'): string {

  switch (outcome) {
    case 'clean':
      return 'No repair round';
    case 'repaired':
      return 'With rounds';
    case 'rejected':
      return 'Rejected';
    case 'outside':
      return 'Outside the queue';
    case 'open':
      return 'Open';
    default:
      return 'All';
  }
}

/** De tekst van een opdracht in stukken, zodat de `{plaats}`-velden gemarkeerd kunnen worden. */
export function promptParts(task: string): PromptPart[] {

  const parts: PromptPart[] = [];
  let last = 0;

  for (const match of task.matchAll(FIELD)) {
    if (match.index > last) {
      parts.push({ text: task.slice(last, match.index), field: false });
    }

    parts.push({ text: match[0], field: true });
    last = match.index + match[0].length;
  }

  if (last < task.length) {
    parts.push({ text: task.slice(last), field: false });
  }

  return parts;
}

/** De verschillende `{plaats}`-velden in een opdracht, in de volgorde waarin ze voorkomen. */
export function promptFields(task: string): string[] {

  return [...new Set(promptParts(task).filter((part) => part.field).map((part) => part.text))];
}

/** De soorten taak die New agent en de bibliotheek voorstellen als je nog niets getypt hebt; typen mag altijd. */
export const LABEL_SUGGESTIONS: readonly string[] = ['refactor', 'test', 'ui', 'migration', 'bugfix', 'docs'];

/** De labels die bij het kiezen worden voorgesteld: de al gebruikte eerst, dan de standaardsoorten. */
export function labelOptions(used: readonly PromptLabel[]): string[] {

  return [...new Set([...used.map((label) => label.label), ...LABEL_SUGGESTIONS])];
}

/** Een label zoals Go het bewaart (`NormalizeLabel`): zonder overtollige witruimte en in kleine letters. */
export function normalizeLabel(label: string): string {

  return label.trim().replace(/\s+/g, ' ').toLowerCase();
}

/** De suggestie bij New agent: altijd met de aantallen, nooit als voorschrift. */
export function suggestionText(suggestion: PromptSuggestion): string {

  return `For ${suggestion.label}, ${suggestion.model} landed without a repair round in ${suggestion.clean} of ${suggestion.finished}.`;
}

/** Wat het overzicht over één label zegt; onder de drempel alleen dat er te weinig gegevens zijn. */
export function labelSummary(label: PromptLabel, minSample: number): string {

  const total = `${label.total} ${label.total === 1 ? 'task' : 'tasks'}`;

  if (!label.enough) {
    return `${total}, too little data (${label.finished} of ${minSample} finished)`;
  }

  return `${total}, ${label.clean} of ${label.finished} finished landed without a repair round`;
}

/** Wat het overzicht over één model binnen een label zegt. */
export function modelSummary(model: PromptLabelModel, minSample: number): string {

  if (!model.enough) {
    return `${model.model}: too little data (${model.finished} of ${minSample} finished)`;
  }

  return `${model.model}: ${model.clean} of ${model.finished} without a repair round`;
}
