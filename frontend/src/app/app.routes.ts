import { Routes } from '@angular/router';

import { repositoryOpen } from './core/state/repository-open.guard';
import { ChangesPage } from './features/changes/changes-page';
import { PlaceholderPage } from './features/placeholder/placeholder-page';
import { StartPage } from './features/start/start-page';

/** De weergaven van de app. Historie en branches komen in M2 en M3. */
export const routes: Routes = [
  { path: '', pathMatch: 'full', component: StartPage, title: 'Git Client MX' },
  { path: 'changes', component: ChangesPage, canActivate: [repositoryOpen] },
  { path: 'history', component: PlaceholderPage, canActivate: [repositoryOpen], data: { heading: 'Historie', milestone: 'M2' } },
  { path: 'branches', component: PlaceholderPage, canActivate: [repositoryOpen], data: { heading: 'Branches', milestone: 'M3' } },
  { path: '**', redirectTo: '' },
];
