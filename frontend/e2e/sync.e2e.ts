import { expect, test } from '@playwright/test';

import { cloneRepository, createRemote, createRepository, git, openRepositories } from './fixtures';

// Pushen en ophalen starten op Windows een hele keten processen (git, sh, receive-pack); met een
// paar tests tegelijk duurt dat soms langer dan de gewone 10 seconden.
const NETWORK = 30_000;

test('pusht een eigen commit en pullt er een van iemand anders', async ({ page }) => {
  const remote = createRemote();
  const repository = createRepository('sync');

  repository.git('remote', 'add', 'origin', remote);
  repository.git('push', '--quiet', '--set-upstream', 'origin', 'main');
  repository.commit('Eigen werk', { 'eigen.txt': 'eigen\n' });

  await openRepositories(page, repository);

  const sync = page.getByRole('toolbar', { name: 'Synchroniseren' });

  await sync.getByRole('button', { name: 'Push, 1 uitgaand' }).click();
  await expect(sync.getByRole('button', { name: 'Push', exact: true })).toBeVisible({ timeout: NETWORK });
  expect(git(remote, 'log', '-1', '--format=%s', 'main')).toBe('Eigen werk');

  // Iemand anders pusht intussen ook.
  cloneRepository(remote, 'ander').commit('Werk van een ander', { 'ander.txt': 'ander\n' }).git('push', '--quiet');

  await sync.getByRole('button', { name: 'Ophalen' }).click();
  await sync.getByRole('button', { name: 'Pull, 1 binnenkomend' }).click({ timeout: NETWORK });

  await expect(sync.getByRole('button', { name: 'Pull', exact: true })).toBeVisible({ timeout: NETWORK });
  expect(repository.lastSubject()).toBe('Werk van een ander');
});
