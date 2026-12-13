import { Routes } from '@angular/router';

import { repositoryOpen } from './core/state/repository-open.guard';
import { sameRepository } from './core/state/same-repository.guard';
import { ChangesPage } from './features/changes/changes-page';
import { HistoryPage } from './features/history/history-page';
import { StartPage } from './features/start/start-page';

/**
 * De weergaven van de app. Start, Changes en History zitten in de eerste bundel: daar begint de app,
 * en die zie je het meest. De rest laadt bij het eerste bezoek (`loadComponent`); dat houdt de
 * eerste bundel (nu ongeveer 1,8 MB) onder het budget van angular.json: waarschuwing bij 2 MB, fout bij
 * 3 MB. De bestanden staan lokaal in de app, dus laden duurt geen merkbare tijd.
 */
export const routes: Routes = [
  { path: '', pathMatch: 'full', component: StartPage, title: 'Git Client MX' },
  { path: 'changes', component: ChangesPage, canActivate: [repositoryOpen] },
  { path: 'history', component: HistoryPage, canActivate: [repositoryOpen] },
  {
    path: 'dossiers',
    loadComponent: () => import('./features/dossiers/dossiers-page').then((m) => m.DossiersPage),
    canActivate: [repositoryOpen],
    title: 'Dossiers — Git Client MX',
  },
  {
    path: 'dossiers/review',
    loadComponent: () => import('./features/dossiers/review-dossier').then((m) => m.ReviewDossier),
    canActivate: [repositoryOpen],
    title: 'Review — Git Client MX',
  },
  {
    path: 'dossiers/work',
    loadComponent: () => import('./features/dossiers/work-dossier').then((m) => m.WorkDossier),
    canActivate: [repositoryOpen],
    title: 'Your work — Git Client MX',
  },
  {
    path: 'dossiers/conflict',
    loadComponent: () => import('./features/dossiers/conflict-dossier').then((m) => m.ConflictDossier),
    canActivate: [repositoryOpen],
    title: 'Conflict — Git Client MX',
  },
  {
    path: 'dossiers/question',
    loadComponent: () => import('./features/dossiers/question-dossier').then((m) => m.QuestionDossier),
    canActivate: [repositoryOpen],
    title: 'Question — Git Client MX',
  },
  {
    path: 'dossiers/restore',
    loadComponent: () => import('./features/dossiers/restore-dossier').then((m) => m.RestoreDossier),
    canActivate: [repositoryOpen],
    title: 'Get it back — Git Client MX',
  },
  {
    path: 'branches',
    loadComponent: () => import('./features/branches/branches-page').then((m) => m.BranchesPage),
    canActivate: [repositoryOpen],
  },
  {
    path: 'stashes',
    loadComponent: () => import('./features/stash/stashes-page').then((m) => m.StashesPage),
    canActivate: [repositoryOpen],
  },
  {
    path: 'worktrees',
    loadComponent: () => import('./features/worktrees/worktrees-page').then((m) => m.WorktreesPage),
    canActivate: [repositoryOpen],
  },
  {
    path: 'lost-found',
    loadComponent: () => import('./features/lost-found/lost-found-page').then((m) => m.LostFoundPage),
    canActivate: [repositoryOpen],
  },
  {
    path: 'compare',
    loadComponent: () => import('./features/compare/compare-page').then((m) => m.ComparePage),
    canActivate: [repositoryOpen, sameRepository],
    runGuardsAndResolvers: 'always',
  },
  {
    path: 'blame',
    loadComponent: () => import('./features/blame/blame-page').then((m) => m.BlamePage),
    canActivate: [repositoryOpen, sameRepository],
    runGuardsAndResolvers: 'always',
  },
  {
    path: 'outgoing',
    loadComponent: () => import('./features/outgoing/outgoing-page').then((m) => m.OutgoingPage),
    canActivate: [repositoryOpen],
    title: 'Outgoing — Git Client MX',
  },
  {
    path: 'browse',
    loadComponent: () => import('./features/browse/browse-page').then((m) => m.BrowsePage),
    canActivate: [repositoryOpen, sameRepository],
    runGuardsAndResolvers: 'always',
    title: 'Browse files — Git Client MX',
  },
  {
    path: 'search',
    loadComponent: () => import('./features/search/search-page').then((m) => m.SearchPage),
    canActivate: [repositoryOpen],
    title: 'Search — Git Client MX',
  },
  {
    path: 'repository',
    loadComponent: () => import('./features/repository/repository-page').then((m) => m.RepositoryPage),
    canActivate: [repositoryOpen],
    title: 'Repository — Git Client MX',
  },
  {
    path: 'groups',
    loadComponent: () => import('./features/groups/groups-page').then((m) => m.GroupsPage),
    title: 'Repository groups — Git Client MX',
  },
  {
    path: 'across',
    loadComponent: () => import('./features/across/across-page').then((m) => m.AcrossPage),
    title: 'Across repositories — Git Client MX',
  },
  {
    path: 'command-log',
    loadComponent: () => import('./features/command-log/command-log-page').then((m) => m.CommandLogPage),
    title: 'Command log — Git Client MX',
  },
  {
    path: 'settings',
    loadComponent: () => import('./features/settings/settings-page').then((m) => m.SettingsPage),
    title: 'Settings — Git Client MX',
  },
  { path: '**', redirectTo: '' },
];
