import { SplitCommit, SplitPlan, SplitRequest, SplitUnit } from '../../core/wails/backend';

/** Een hunk of een heel bestand dat in één commit gaat, met de plek in het plan. */
export interface Unit extends SplitUnit {
  /** Sleutel in de toewijzing. */
  key: string;
  /** De tekst die de gebruiker ziet: de kop van de hunk, of "whole file". */
  label: string;
  /** Het begin van de wijzigingen, met + en - ervoor. */
  preview: string;
  added: number;
  removed: number;
}

/** Een bestand met zijn eenheden, zoals de dialoog het toont. */
export interface UnitFile {
  path: string;
  oldPath: string;
  change: string;
  units: Unit[];
}

/** Welke commit een eenheid krijgt, op sleutel; de index in de lijst van nieuwe commits. */
export type Assignment = Record<string, number>;

/** Hoeveel commits de verdeling hoogstens heeft (`maxSplitCommits` in Go). */
export const MAX_SPLIT_COMMITS = 20;

/** De sleutel van een eenheid. */
export function unitKey(path: string, hunk: number): string {

  return `${path}\u0000${hunk}`;
}

/** De bestanden van het plan met hun eenheden: één per hunk, of één voor het bestand als geheel. */
export function unitFiles(plan: SplitPlan): UnitFile[] {

  return plan.files.map((file) => ({
    path: file.path,
    oldPath: file.oldPath,
    change: file.change,
    units: file.whole
      ? [{ key: unitKey(file.path, -1), path: file.path, hunk: -1, header: '', label: 'whole file', preview: '', added: 0, removed: 0 }]
      : file.hunks.map((hunk, index) => ({
          key: unitKey(file.path, index),
          path: file.path,
          hunk: index,
          header: hunk.header,
          label: hunk.header,
          preview: hunk.preview,
          added: hunk.added,
          removed: hunk.removed,
        })),
  }));
}

/** Alles in de eerste commit: de gebruiker verdeelt vanaf daar. */
export function initialAssignment(files: UnitFile[]): Assignment {

  const assignment: Assignment = {};

  for (const file of files) {
    for (const unit of file.units) {
      assignment[unit.key] = 0;
    }
  }

  return assignment;
}

/** Elk bestand zijn eigen commit, in de volgorde van de lijst; het aantal commits is dan het aantal bestanden. */
export function perFile(files: UnitFile[]): Assignment {

  const assignment: Assignment = {};

  files.forEach((file, index) => {
    for (const unit of file.units) {
      assignment[unit.key] = Math.min(index, MAX_SPLIT_COMMITS - 1);
    }
  });

  return assignment;
}

/** Een voorstel (ROADMAP 105) in de vorm van de dialoog: de berichten, en per eenheid zijn commit. */
export function fromProposal(commits: SplitCommit[]): { messages: string[]; assignment: Assignment } {

  const assignment: Assignment = {};

  commits.forEach((commit, index) => {
    for (const unit of commit.units) {
      assignment[unitKey(unit.path, unit.hunk)] = index;
    }
  });

  return { messages: commits.map((commit) => commit.message), assignment };
}

/** Wat er aan de verdeling ontbreekt voor ze kan starten; leeg als ze klopt. */
export function splitProblems(messages: string[], assignment: Assignment): string[] {

  const problems: string[] = [];

  if (messages.length < 2) {
    problems.push('Split into at least two commits.');
  }

  messages.forEach((message, index) => {
    if (message.trim() === '') {
      problems.push(`Commit ${index + 1} needs a message.`);
    }

    if (!Object.values(assignment).includes(index)) {
      problems.push(`Commit ${index + 1} has no changes.`);
    }
  });

  return problems;
}

/** Het verzoek voor Go: per commit zijn bericht en eenheden, in de volgorde van het plan. */
export function toSplitRequest(plan: SplitPlan, files: UnitFile[], messages: string[], assignment: Assignment, allowPushed: boolean): SplitRequest {

  return {
    from: plan.commits[0]?.hash ?? '',
    head: plan.head,
    allowPushed,
    commits: messages.map((message, index) => ({
      message: message.trim(),
      units: files.flatMap((file) =>
        file.units.filter((unit) => assignment[unit.key] === index).map((unit) => ({ path: unit.path, hunk: unit.hunk, header: unit.header })),
      ),
    })),
  };
}

/** Haalt commit `removed` weg: zijn eenheden gaan naar de commit ervoor, en latere commits schuiven op. */
export function removeCommit(assignment: Assignment, removed: number): Assignment {

  const next: Assignment = {};

  for (const [key, index] of Object.entries(assignment)) {
    if (index === removed) {
      next[key] = Math.max(0, removed - 1);
    } else {
      next[key] = index > removed ? index - 1 : index;
    }
  }

  return next;
}
