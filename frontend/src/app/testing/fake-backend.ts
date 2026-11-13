import { Provider } from '@angular/core';
import { Mock } from 'vitest';

import { Backend, GitInfo, Repository } from '../core/wails/backend';

/** Een Backend waarvan elke methode een vi.fn() is. */
export type FakeBackend = { [K in keyof Backend]: Mock<Backend[K]> };

/** Een git die gevonden is en nieuw genoeg is. */
export const GIT_INFO: GitInfo = { path: 'C:\\Program Files\\Git\\cmd\\git.exe', version: '2.54.0.windows.1', supported: true, minimum: '2.40.0' };

/** Een repository op branch main. */
export const REPOSITORY: Repository = {
  root: 'C:\\projects\\demo',
  name: 'demo',
  head: { branch: 'main', commit: '0123456789abcdef0123456789abcdef01234567', detached: false, unborn: false },
};

/**
 * Maakt een FakeBackend met standaardantwoorden: git gevonden, de gebruiker annuleert de
 * mapkiezer, en openen en titels zetten lukken.
 */
export function createFakeBackend(): FakeBackend {

  return {
    gitInfo: vi.fn<Backend['gitInfo']>().mockResolvedValue(GIT_INFO),
    openRepository: vi.fn<Backend['openRepository']>().mockResolvedValue(REPOSITORY),
    chooseDirectory: vi.fn<Backend['chooseDirectory']>().mockResolvedValue(null),
    setWindowTitle: vi.fn<Backend['setWindowTitle']>().mockResolvedValue(undefined),
  };
}

/** Een provider die de echte Backend door `fake` vervangt. */
export function provideFakeBackend(fake: FakeBackend): Provider {

  return { provide: Backend, useValue: fake };
}
