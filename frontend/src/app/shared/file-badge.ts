import { ChangeKind } from '../core/wails/backend';

/** De letter voor een gewijzigd bestand, met uitleg en kleur. */
export interface FileBadge {
  letter: string;
  title: string;
  tone: 'modified' | 'added' | 'deleted' | 'renamed' | 'conflict';
}

/**
 * De letter bij een soort wijziging, zoals in `git status --short`; niet-gevolgd is U.
 */
export function fileBadge(change: ChangeKind, origPath = ''): FileBadge {

  switch (change) {
    case ChangeKind.ChangeAdded:
      return { letter: 'A', title: 'Nieuw', tone: 'added' };
    case ChangeKind.ChangeUntracked:
      return { letter: 'U', title: 'Niet gevolgd', tone: 'added' };
    case ChangeKind.ChangeDeleted:
      return { letter: 'D', title: 'Verwijderd', tone: 'deleted' };
    case ChangeKind.ChangeRenamed:
      return { letter: 'R', title: `Hernoemd van ${origPath}`, tone: 'renamed' };
    case ChangeKind.ChangeCopied:
      return { letter: 'C', title: `Gekopieerd van ${origPath}`, tone: 'renamed' };
    case ChangeKind.ChangeTypeChange:
      return { letter: 'T', title: 'Soort bestand gewijzigd', tone: 'modified' };
    default:
      return { letter: 'M', title: 'Gewijzigd', tone: 'modified' };
  }
}

/** De badge bij een conflict. */
export const CONFLICT_BADGE: FileBadge = { letter: '!', title: 'Conflict', tone: 'conflict' };
