import { QueueItem, QueueReview, QueueState, QueueTest } from '../../core/wails/backend';
import { WorktreeState } from './worktree-text';

const QUEUE_STATES: Record<QueueState, WorktreeState> = {
  [QueueState.$zero]: { label: 'Unknown', tone: 'muted', title: '' },
  [QueueState.QueueWaiting]: { label: 'Waiting', tone: 'muted', title: 'Waits for its turn: one branch is tested at a time' },
  [QueueState.QueueTesting]: { label: 'Testing…', tone: 'accent', title: 'The trial merge is being tested and reviewed' },
  [QueueState.QueueReady]: { label: 'Ready to merge', tone: 'success', title: 'The trial merge is clean and its tests passed' },
  [QueueState.QueueConflict]: { label: 'Conflicts', tone: 'danger', title: 'The branch conflicts with the base branch' },
  [QueueState.QueueFailed]: { label: 'Failed', tone: 'danger', title: 'The tests failed, or the trial merge could not be made' },
};

/** Waar een branch in de merge-wachtrij is, als label met kleur. */
export function queueState(item: QueueItem): WorktreeState {

  return QUEUE_STATES[item.state] ?? QUEUE_STATES[QueueState.$zero];
}

/** Een duur, kort: "850 ms", "12 s" of "3 min 5 s". */
export function durationText(ms: number): string {

  if (ms < 1000) {
    return `${ms} ms`;
  }

  const seconds = Math.round(ms / 1000);

  if (seconds < 60) {
    return `${seconds} s`;
  }

  const rest = seconds % 60;

  return rest === 0 ? `${Math.floor(seconds / 60)} min` : `${Math.floor(seconds / 60)} min ${rest} s`;
}

/** De uitslag van het testcommando in één zin. */
export function testText(test: QueueTest): string {

  if (test.passed) {
    return `Tests passed in ${durationText(test.durationMs)}`;
  }

  if (test.timedOut) {
    return `Tests stopped after ${durationText(test.durationMs)}`;
  }

  return test.exitCode < 0 ? 'Tests could not run' : `Tests failed (exit code ${test.exitCode})`;
}

/** Hoeveel Claude vond, per zwaarte: "2 errors, 1 warning"; leeg zonder bevindingen. */
export function findingsText(review: QueueReview): string {

  const counts = new Map<string, number>();

  for (const finding of review.findings) {
    counts.set(finding.severity, (counts.get(finding.severity) ?? 0) + 1);
  }

  return ['error', 'warning', 'info']
    .filter((severity) => counts.has(severity))
    .map((severity) => {
      const count = counts.get(severity) ?? 0;

      return `${count} ${severity === 'info' ? 'note' : severity}${count === 1 ? '' : 's'}`;
    })
    .join(', ');
}
