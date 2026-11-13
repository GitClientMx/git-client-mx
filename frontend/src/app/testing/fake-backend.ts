import { Provider } from '@angular/core';
import { Mock } from 'vitest';

import { Backend, ChangeKind, ConflictKind, FileDiff, FileStatus, GitInfo, Head, Repository, Status } from '../core/wails/backend';

/** Methodes van Backend die een gewone vi.fn() zijn. */
type Mocked = { [K in Exclude<keyof Backend, 'onRepositoryChanged'>]: Mock<Backend[K]> };

/** Een Backend waarvan elke methode een vi.fn() is, plus een manier om events te sturen. */
export type FakeBackend = Mocked & {
  onRepositoryChanged: Mock<Backend['onRepositoryChanged']>;
  /** Doet alsof de Go-kant `repo:changed` meldt. */
  emitRepositoryChanged(root: string): void;
};

/** Een git die gevonden is en nieuw genoeg is. */
export const GIT_INFO: GitInfo = { path: 'C:\\Program Files\\Git\\cmd\\git.exe', version: '2.54.0.windows.1', supported: true, minimum: '2.40.0' };

/** HEAD op branch main. */
export const HEAD: Head = { branch: 'main', commit: '0123456789abcdef0123456789abcdef01234567', detached: false, unborn: false };

/** Een repository op branch main. */
export const REPOSITORY: Repository = { root: 'C:\\projects\\demo', name: 'demo', head: HEAD };

/** Een gewijzigd bestand; `overrides` vult de rest in. */
export function file(path: string, overrides: Partial<FileStatus> = {}): FileStatus {

  return { path, origPath: '', staged: ChangeKind.ChangeNone, unstaged: ChangeKind.ChangeNone, conflict: ConflictKind.ConflictNone, submodule: false, ...overrides };
}

/** Een status met de gegeven bestanden. */
export function status(files: FileStatus[], head: Head = HEAD): Status {

  return { head, upstream: '', ahead: 0, behind: 0, files };
}

/** Een diff zonder hunks. */
export const EMPTY_DIFF: FileDiff = { oldPath: '', newPath: '', binary: false, tooLarge: false, oldMode: '', newMode: '', hunks: [] };

/**
 * Maakt een FakeBackend met standaardantwoorden: git gevonden, de gebruiker annuleert de
 * mapkiezer, en alles verder lukt met een lege werkmap.
 */
export function createFakeBackend(): FakeBackend {

  const listeners = new Set<(root: string) => void>();

  return {
    gitInfo: vi.fn<Backend['gitInfo']>().mockResolvedValue(GIT_INFO),
    openRepository: vi.fn<Backend['openRepository']>().mockResolvedValue(REPOSITORY),
    closeRepository: vi.fn<Backend['closeRepository']>().mockResolvedValue(undefined),
    recentRepositories: vi.fn<Backend['recentRepositories']>().mockResolvedValue([]),
    forgetRecentRepository: vi.fn<Backend['forgetRecentRepository']>().mockResolvedValue(undefined),
    status: vi.fn<Backend['status']>().mockResolvedValue(status([])),
    stage: vi.fn<Backend['stage']>().mockResolvedValue(undefined),
    unstage: vi.fn<Backend['unstage']>().mockResolvedValue(undefined),
    discard: vi.fn<Backend['discard']>().mockResolvedValue(undefined),
    diff: vi.fn<Backend['diff']>().mockResolvedValue(EMPTY_DIFF),
    commit: vi.fn<Backend['commit']>().mockResolvedValue(HEAD),
    lastCommitMessage: vi.fn<Backend['lastCommitMessage']>().mockResolvedValue(''),
    chooseDirectory: vi.fn<Backend['chooseDirectory']>().mockResolvedValue(null),
    setWindowTitle: vi.fn<Backend['setWindowTitle']>().mockResolvedValue(undefined),
    onRepositoryChanged: vi.fn<Backend['onRepositoryChanged']>((handler) => {
      listeners.add(handler);

      return () => listeners.delete(handler);
    }),
    emitRepositoryChanged(root: string): void {

      for (const listener of listeners) {
        listener(root);
      }
    },
  };
}

/** Een provider die de echte Backend door `fake` vervangt. */
export function provideFakeBackend(fake: FakeBackend): Provider {

  return { provide: Backend, useValue: fake };
}
