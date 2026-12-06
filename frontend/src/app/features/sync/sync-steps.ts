import { SyncResult } from '../../core/state/sync-store';
import { PullOutcome, RunInfo, SyncOperation } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/**
 * De voortgang naast Push (canvas D38, B): bovenaan in woorden wat er gebeurt, eronder één streepje per stap. Tijdens een
 * fetch, pull of push zijn dat de vier stappen van git; daarna, bij een gevolgde push, één streepje per CI-workflow.
 */

/** Eén streepje: leeg, deels gevuld (`fill` 0 tot 1), of klaar in een kleur. */
export interface Segment {
  tone: 'empty' | 'busy' | 'done' | 'passed' | 'failed';
  /** Hoe ver een streepje dat bezig is, is; `null` als git (nog) geen percentage gaf. */
  fill: number | null;
}

/** De stappen van git, in de volgorde waarin ze komen; elke fase uit `--progress` valt onder één. */
const STEPS: readonly (readonly string[])[] = [['enumerat', 'count'], ['compress'], ['writ', 'receiv', 'unpack', 'updating files', 'checking out'], ['resolv']];

export const STEP_COUNT = STEPS.length;

/** De stap (0 tot en met 3) van een fase van git, zoals "Writing objects" of "remote: Counting objects"; -1 als hij er niet bij past. */
export function stepOf(phase: string): number {

  const lower = phase.toLowerCase();

  return STEPS.findIndex((words) => words.some((word) => lower.includes(word)));
}

/** De streepjes van een lopende synchronisatie: de stappen ervoor vol, de huidige met zijn percentage, de rest leeg. */
export function stepSegments(step: number, percent: number | null): Segment[] {

  return STEPS.map((_, index) => {
    if (step < 0) {
      return index === 0 ? { tone: 'busy', fill: null } : { tone: 'empty', fill: null };
    }

    if (index < step) {
      return { tone: 'done', fill: 1 };
    }

    return index === step ? { tone: 'busy', fill: percent === null ? null : percent / 100 } : { tone: 'empty', fill: null };
  });
}

/** Wat er gebeurt, in woorden: de fase van git, of anders de bewerking. */
export function runningText(operation: SyncOperation, phase: string, ahead: number): string {

  if (phase !== '') {
    return phase.replace(/^remote:\s*/i, '');
  }

  switch (operation) {
    case SyncOperation.SyncPush:
      return ahead > 0 ? `Pushing ${plural(ahead, 'commit')}` : 'Pushing';
    case SyncOperation.SyncPull:
      return 'Pulling';
    case SyncOperation.SyncSubmodules:
      return 'Updating submodules';
    case SyncOperation.SyncSubtree:
      return 'Running git subtree';
    case SyncOperation.SyncClone:
      return 'Cloning';
    default:
      return 'Fetching';
  }
}

/** De bewerking als zelfstandig naamwoord voor een fout: "Push failed". */
export function failedText(operation: SyncOperation | null): string {

  switch (operation) {
    case SyncOperation.SyncPush:
      return 'Push failed';
    case SyncOperation.SyncPull:
      return 'Pull failed';
    case SyncOperation.SyncFetch:
      return 'Fetch failed';
    case SyncOperation.SyncSubmodules:
      return 'Submodules failed';
    case SyncOperation.SyncSubtree:
      return 'Subtree failed';
    default:
      return 'Failed';
  }
}

/** Hoe lang iets duurt: "42 s" of "1:12". */
export function elapsedText(ms: number): string {

  const seconds = Math.max(0, Math.round(ms / 1000));

  return seconds < 60 ? `${seconds} s` : `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`;
}

/** Wat CI van een gevolgde push zegt: de tekst, de streepjes per workflow, en de workflow die faalde (voor zijn log). */
export interface CiSummary {
  text: string;
  tone: 'waiting' | 'running' | 'passed' | 'failed';
  segments: Segment[];
  failed: RunInfo | null;
}

/** CI van de gevolgde push, uit zijn runs (één per workflow); `now` voor hoe lang een lopende run al bezig is. */
export function ciSummary(runs: readonly RunInfo[], now: number): CiSummary {

  if (runs.length === 0) {
    return { text: 'CI starting…', tone: 'waiting', segments: [{ tone: 'empty', fill: null }], failed: null };
  }

  const segments: Segment[] = runs.map((run) => {
    switch (run.state) {
      case 'passed':
        return { tone: 'passed', fill: 1 };
      case 'failed':
        return { tone: 'failed', fill: 1 };
      case 'running':
        return { tone: 'busy', fill: null };
      default:
        return { tone: 'done', fill: 1 };
    }
  });
  const failed = runs.find((run) => run.state === 'failed') ?? null;
  const running = runs.find((run) => run.state === 'running') ?? null;
  const finished = runs.filter((run) => run.state !== 'running').length;

  if (running !== null) {
    const started = Date.parse(running.started);
    const time = Number.isNaN(started) ? '' : ` ${elapsedText(now - started)}`;

    return { text: `CI ${finished}/${runs.length} · ${running.name} running${time}`, tone: 'running', segments, failed };
  }

  if (failed !== null) {
    return { text: `${failed.name} failed`, tone: 'failed', segments, failed };
  }

  return { text: `CI passed · ${runs.map((run) => run.name).join(', ')}`, tone: 'passed', segments, failed: null };
}

/** De korte melding na een geslaagde synchronisatie. */
export function resultText(result: SyncResult): string {

  switch (result.outcome) {
    case PullOutcome.PullUpToDate:
      return 'Up to date';
    case PullOutcome.PullMerged:
      return 'Merged';
    case PullOutcome.PullRebased:
      return 'Rebased';
    case PullOutcome.PullFastForward:
      return 'Updated';
    default:
      return (
        {
          [SyncOperation.SyncFetch]: 'Fetched',
          [SyncOperation.SyncPush]: 'Pushed',
          [SyncOperation.SyncSubmodules]: 'Submodules updated',
          [SyncOperation.SyncSubtree]: 'Subtree done',
        }[result.operation as string] ?? 'Done'
      );
  }
}
