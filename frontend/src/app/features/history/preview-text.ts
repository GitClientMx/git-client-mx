import { ActionPreview, PreviewOutcome, PreviewState } from '../../core/wails/backend';
import { plural } from '../../shared/format';

/** Zoveel botsende bestanden staan er bij naam in de uitleg. */
const NAMED_FILES = 3;

const UNKNOWN: Record<string, string> = {
  merges_kept: 'rebase.rebaseMerges is on, and the app does not preview rebuilding merges.',
  favor: 'The two sides change the same lines, and the app does not predict which lines git keeps with that choice.',
  too_long: 'There are too many commits to try one by one.',
};

/** Wat de voorvertoning zegt, in een paar zinnen. */
export function describePreview(preview: ActionPreview): string {

  const parts = [outcome(preview)];

  if (preview.leaving.length > 0) {
    parts.push(`${plural(preview.leaving.length, 'commit')} ${preview.leaving.length === 1 ? 'leaves' : 'leave'} ${preview.branch} (struck through).`);
  }

  if (preview.skipped > 0) {
    parts.push(`${plural(preview.skipped, 'commit')} ${preview.skipped === 1 ? 'is' : 'are'} not reapplied: already there, empty or a merge.`);
  }

  return parts.join(' ');
}

function outcome(preview: ActionPreview): string {

  const { branch } = preview;

  switch (preview.outcome) {
    case PreviewOutcome.OutcomeCommits: {
      const made = preview.commits.filter((commit) => commit.state === PreviewState.StateNew).length;

      return `${branch} gets ${plural(made, 'new commit')}, without conflicts.`;
    }

    case PreviewOutcome.OutcomeNothing:
      return 'Nothing would change.';
    case PreviewOutcome.OutcomeFastForward:
      return `${branch} moves forward, without new commits.`;
    case PreviewOutcome.OutcomeMove: {
      const joining = preview.commits.length + preview.more;

      return joining > 0 ? `${branch} moves, and ${plural(joining, 'commit')} ${joining === 1 ? 'joins' : 'join'} it.` : `${branch} moves back.`;
    }

    case PreviewOutcome.OutcomeConflict: {
      const more = preview.files.length - NAMED_FILES;
      const files = preview.files.slice(0, NAMED_FILES).join(', ') + (more > 0 ? ` and ${more} more` : '');

      return `Git stops for conflicts in ${files}. The result depends on how you resolve them.`;
    }

    case PreviewOutcome.OutcomeEmpty:
      return `${branch} already has this change: git stops without making a commit.`;
    case PreviewOutcome.OutcomeRefused:
      return 'Git would refuse this.';
    default:
      return `The result can't be predicted. ${UNKNOWN[preview.reason] ?? ''}`.trim();
  }
}
