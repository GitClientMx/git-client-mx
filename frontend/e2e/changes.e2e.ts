import { expect, test } from '@playwright/test';

import { createRepository, openRepositories } from './fixtures';

test('staget, toont de diff, commit en maakt de commit weer ongedaan', async ({ page }) => {
  const repository = createRepository('wijzigingen')
    .write('README.md', '# wijzigingen\n\nEen nieuwe regel.\n')
    .write('notities.txt', 'nog uitzoeken\n');

  await openRepositories(page, repository);

  const unstaged = page.getByRole('listbox', { name: 'Unstaged files', exact: true }).getByRole('option');
  const staged = page.getByRole('listbox', { name: 'Staged files', exact: true }).getByRole('option');
  const readme = unstaged.filter({ hasText: 'README.md' });

  await expect(unstaged).toHaveCount(2);

  await readme.click();
  await expect(page.locator('app-diff-panel')).toContainText('Een nieuwe regel.');

  // De knop in de rij verschijnt bij de gekozen rij.
  await readme.getByRole('button', { name: 'Stage' }).click();
  await expect(staged).toHaveCount(1);
  await expect(staged.filter({ hasText: 'README.md' })).toBeVisible();

  await page.getByRole('button', { name: 'Stage all', exact: true }).click();
  await expect(staged).toHaveCount(2);
  await expect(unstaged).toHaveCount(0);

  await page.getByLabel('Commit summary').fill('Regel en notities toegevoegd');
  await page.getByRole('button', { name: 'Commit to main' }).click();

  await expect(page.getByText('No changes. The working tree matches the last commit.')).toBeVisible();
  expect(repository.lastSubject()).toBe('Regel en notities toegevoegd');

  // Ongedaan maken zet de commit terug: de wijzigingen staan weer gestaged. Het aanbod is een melding rechtsonder.
  const undo = page.locator('app-toast-item').filter({ has: page.getByRole('button', { name: 'Undo' }) });

  await expect(undo).toContainText('Regel en notities toegevoegd');
  await undo.getByRole('button', { name: 'Undo' }).click();

  await expect(staged).toHaveCount(2);
  expect(repository.lastSubject()).toBe('Eerste commit');
});

test('ziet een wijziging die buiten de app gemaakt is', async ({ page }) => {
  const repository = createRepository('buiten-de-app');

  await openRepositories(page, repository);
  await expect(page.getByText('No changes. The working tree matches the last commit.')).toBeVisible();

  // Stagen in de terminal: de watcher volgt de index.
  repository.write('los.txt', 'van buiten\n').git('add', 'los.txt');

  await expect(page.getByRole('listbox', { name: 'Staged files', exact: true }).getByRole('option').filter({ hasText: 'los.txt' })).toBeVisible();
});
