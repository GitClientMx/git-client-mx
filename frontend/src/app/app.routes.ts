import { Routes } from '@angular/router';

import { repositoryOpen } from './core/state/repository-open.guard';
import { PlaceholderPage } from './features/placeholder/placeholder-page';
import { StartPage } from './features/start/start-page';

/** De weergaven van de app. Wijzigingen, historie en branches komen in M1 t/m M3. */
export const routes: Routes = [
  { path: '', pathMatch: 'full', component: StartPage, title: 'Git Client MX' },
  { path: 'changes', component: PlaceholderPage, canActivate: [repositoryOpen], data: { heading: 'Wijzigingen', milestone: 'M1' } },
  { path: 'history', component: PlaceholderPage, canActivate: [repositoryOpen], data: { heading: 'Historie', milestone: 'M2' } },
  { path: 'branches', component: PlaceholderPage, canActivate: [repositoryOpen], data: { heading: 'Branches', milestone: 'M3' } },
  { path: '**', redirectTo: '' },
];
