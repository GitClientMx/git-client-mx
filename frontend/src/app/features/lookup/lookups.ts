import { IconName } from '../../shared/ui/icon';

/** De naam van de router-outlet van het zijpaneel Look up. */
export const LOOKUP_OUTLET = 'lookup';

/** Het pad van de lijst in het zijpaneel, als er nog niets gekozen is. */
export const LOOKUP_INDEX = 'look-up';

/** Iets om op te zoeken: geen taak, maar een weergave die je naast het werk opent. */
export interface LookupEntry {
  /** Het pad van de weergave zonder schuine streep, als pagina en in het zijpaneel. */
  path: string;
  label: string;
  icon: IconName;
  hint: string;
  /** Of de werkbak hem in zijn rustige lijst toont; de rest staat in de lijst van het zijpaneel. */
  everyday: boolean;
}

/**
 * Wat je opzoekt (docs/ONTWERP-DOSSIERS.md, fase 7). Elk opent in het zijpaneel boven het dossier
 * waar je mee bezig was, en kan van daar ook als gewone pagina.
 */
export const LOOKUPS: readonly LookupEntry[] = [
  { path: 'history', label: 'History', icon: 'history', hint: 'Commits, and who changed what', everyday: true },
  { path: 'branches', label: 'Branches', icon: 'branch', hint: 'Local and remote branches, and tags', everyday: true },
  { path: 'worktrees', label: 'All worktrees', icon: 'worktree', hint: 'Every agent and worktree, with the merge queue', everyday: true },
  { path: 'stashes', label: 'Parked work', icon: 'stash', hint: 'Work you put aside', everyday: true },
  { path: 'search', label: 'Search', icon: 'search', hint: 'Text in all files', everyday: true },
  { path: 'browse', label: 'Browse files', icon: 'folder', hint: 'The files at any commit', everyday: true },
  { path: 'compare', label: 'Compare', icon: 'compare', hint: 'Two branches, tags or commits', everyday: true },
  { path: 'lost-found', label: 'Lost & found', icon: 'lifebuoy', hint: 'The whole reflog, and rewinding a worktree', everyday: false },
  { path: 'command-log', label: 'Command log', icon: 'terminal', hint: 'Every git command the app ran', everyday: false },
];
