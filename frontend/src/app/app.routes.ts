import { Routes } from '@angular/router';

import { repositoryOpen } from './core/state/repository-open.guard';
import { BlamePage } from './features/blame/blame-page';
import { BranchesPage } from './features/branches/branches-page';
import { ChangesPage } from './features/changes/changes-page';
import { HistoryPage } from './features/history/history-page';
import { SettingsPage } from './features/settings/settings-page';
import { StartPage } from './features/start/start-page';
import { StashesPage } from './features/stash/stashes-page';
import { WorktreesPage } from './features/worktrees/worktrees-page';

/** De weergaven van de app. */
export const routes: Routes = [
  { path: '', pathMatch: 'full', component: StartPage, title: 'Git Client MX' },
  { path: 'changes', component: ChangesPage, canActivate: [repositoryOpen] },
  { path: 'history', component: HistoryPage, canActivate: [repositoryOpen] },
  { path: 'branches', component: BranchesPage, canActivate: [repositoryOpen] },
  { path: 'stashes', component: StashesPage, canActivate: [repositoryOpen] },
  { path: 'worktrees', component: WorktreesPage, canActivate: [repositoryOpen] },
  { path: 'blame', component: BlamePage, canActivate: [repositoryOpen] },
  { path: 'settings', component: SettingsPage, title: 'Settings — Git Client MX' },
  { path: '**', redirectTo: '' },
];
