import { inject } from '@angular/core';
import { CanActivateFn, Router } from '@angular/router';

import { RepositoryStore } from './repository-store';

/**
 * Laat een route alleen toe als er een repository open is; anders naar het startscherm.
 */
export const repositoryOpen: CanActivateFn = () => inject(RepositoryStore).isOpen() || inject(Router).createUrlTree(['/']);
