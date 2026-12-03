import { PromptCounts, PromptLabel, PromptLabelModel, PromptRecord, PromptSuggestion } from '../../core/wails/backend';
import { listText, plural } from '../../shared/format';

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

/** De uitkomst in woorden voor de gebruiker, kort als label (canvas D32). */
export function outcomeText(record: PromptRecord): string {

  switch (outcomeOf(record)) {
    case 'clean':
      return 'Landed clean';
    case 'repaired':
      return `After ${record.rounds} ${record.rounds === 1 ? 'round' : 'rounds'}`;
    case 'rejected':
      return 'Rejected';
    case 'outside':
      return 'Merged outside the queue';
    default:
      return 'Open';
  }
}

/** Wat een uitkomst betekent, voluit: de uitleg bij het label. */
export function outcomeTitle(record: PromptRecord): string {

  switch (outcomeOf(record)) {
    case 'clean':
      return 'Merged from the merge queue without a repair round';
    case 'repaired':
      return `Merged from the merge queue after ${plural(record.rounds, 'repair round')}`;
    case 'rejected':
      return 'Rejected in the merge queue';
    case 'outside':
      return 'Merged, but not through the merge queue: the number of repair rounds is not known';
    default:
      return 'Not merged or rejected yet';
  }
}

/** De naam van een filter. */
export function outcomeFilterName(outcome: PromptOutcome | 'all'): string {

  switch (outcome) {
    case 'clean':
      return 'Landed clean';
    case 'repaired':
      return 'After rounds';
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

/**
 * De zin bovenaan de bibliotheek: hoeveel opdrachten, hoe ze afliepen, en of een soort genoeg heeft om te vergelijken. Alleen
 * tellen: nergens staat welke opdracht beter is.
 */
export function librarySentence(total: number, counts: PromptCounts, labels: readonly PromptLabel[]): string {

  const ended = [
    counts.clean > 0 ? `${counts.clean} landed without a repair round` : '',
    counts.repaired > 0 ? `${counts.repaired} needed rounds` : '',
    counts.rejected > 0 ? `${counts.rejected} ${counts.rejected === 1 ? 'was' : 'were'} rejected` : '',
    counts.open > 0 ? `${counts.open} ${counts.open === 1 ? 'is' : 'are'} still open` : '',
  ].filter((part) => part !== '');
  const first = `${plural(total, 'task')} you gave agents here.${ended.length > 0 ? ` ${capitalize(listText(ended))}.` : ''}`;
  const enough = labels.filter((label) => label.enough).map((label) => label.label);

  if (labels.length === 0) {

    return `${first} Give a task a kind to compare tasks of the same kind.`;
  }

  if (enough.length === 0) {

    return `${first} None of the ${plural(labels.length, 'kind')} has enough finished tasks to compare yet.`;
  }

  return `${first} Of the ${plural(labels.length, 'kind')}, ${listText(enough)} ${enough.length === 1 ? 'has' : 'have'} enough finished tasks to compare.`;
}

function capitalize(text: string): string {

  return text.charAt(0).toUpperCase() + text.slice(1);
}

/** De regel onder een soort in het overzicht: hoe vaak hij schoon landde, of hoe ver hij nog van de drempel is. */
export function labelLine(label: PromptLabel, minSample: number): string {

  if (!label.enough) {
    return `${label.finished} of ${minSample} finished · too early`;
  }

  return `${label.clean} of ${label.finished} finished landed clean · ${plural(label.total, 'task')}`;
}

/** De modellen onder een soort, op één regel: "opus: 4 of 5 · sonnet: too little data". */
export function modelLine(models: readonly PromptLabelModel[]): string {

  return models.map((model) => (model.enough ? `${model.model}: ${model.clean} of ${model.finished}` : `${model.model}: too little data`)).join(' · ');
}
