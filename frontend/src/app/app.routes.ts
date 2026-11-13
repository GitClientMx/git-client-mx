import { Routes } from '@angular/router';

import { repositoryOpen } from './core/state/repository-open.guard';
import { ChangesPage } from './features/changes/changes-page';
import { HistoryPage } from './features/history/history-page';
import { PlaceholderPage } from './features/placeholder/placeholder-page';
import { StartPage } from './features/start/start-page';

/** De weergaven van de app. Branches komen in M3. */
export const routes: Routes = [
  { path: '', pathMatch: 'full', component: StartPage, title: 'Git Client MX' },
  { path: 'changes', component: ChangesPage, canActivate: [repositoryOpen] },
  { path: 'history', component: HistoryPage, canActivate: [repositoryOpen] },
  { path: 'branches', component: PlaceholderPage, canActivate: [repositoryOpen], data: { heading: 'Branches', milestone: 'M3' } },
  { path: '**', redirectTo: '' },
];
