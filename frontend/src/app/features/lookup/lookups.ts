import { IconName } from '../../shared/ui/icon';

/** Iets om op te zoeken: geen taak, maar een weergave die je naast het werk opent. */
export interface LookupEntry {
  /** Het pad van de pagina, zonder schuine streep. */
  path: string;
  label: string;
  icon: IconName;
  hint: string;
  /** Of de werkbak hem in zijn rustige lijst toont. */
  everyday: boolean;
  /** Altijd als tab in beeld (Worktrees, Changes, History en Repository); de rest staat in het menu van de tab Look up. */
  pinned: boolean;
}

/**
 * Wat je opzoekt (docs/ONTWERP-DOSSIERS.md, Look up). Worktrees, Changes, History en Repository staan altijd als tab in
 * beeld; de rest opent uit het menu van de tab Look up of de lijst in de werkbak als pagina, en
 * staat dan als tab ernaast.
 */
export const LOOKUPS: readonly LookupEntry[] = [
  { path: 'history', label: 'History', icon: 'history', hint: 'Commits, and who changed what', everyday: true, pinned: true },
  { path: 'worktrees', label: 'Worktrees', icon: 'worktree', hint: 'Every agent and worktree, with the merge queue', everyday: true, pinned: true },
  { path: 'changes', label: 'Changes', icon: 'changes', hint: 'Every changed file, staged line by line', everyday: false, pinned: true },
  { path: 'branches', label: 'Branches', icon: 'branch', hint: 'Local and remote branches, and tags', everyday: true, pinned: false },
  { path: 'stashes', label: 'Parked work', icon: 'stash', hint: 'Work you put aside', everyday: true, pinned: false },
  { path: 'search', label: 'Search', icon: 'search', hint: 'Text in all files', everyday: true, pinned: false },
  { path: 'browse', label: 'Browse files', icon: 'folder', hint: 'The files at any commit', everyday: true, pinned: false },
  { path: 'compare', label: 'Compare', icon: 'compare', hint: 'Two branches, tags or commits', everyday: true, pinned: false },
  { path: 'repository', label: 'Repository', icon: 'repository', hint: 'Latest CI runs, open issues and pull requests', everyday: false, pinned: true },
  { path: 'lost-found', label: 'Lost & found', icon: 'lifebuoy', hint: 'The whole reflog, and rewinding a worktree', everyday: false, pinned: false },
  { path: 'command-log', label: 'Command log', icon: 'terminal', hint: 'Every git command the app ran', everyday: false, pinned: false },
];
