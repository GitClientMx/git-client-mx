import { expect, test } from '@playwright/test';

import { createRepository, openRepositories } from './fixtures';

test('toont de commits, de details van een commit en zoekt in de berichten', async ({ page }) => {
  const repository = createRepository('historie')
    .commit('Inloggen toegevoegd', { 'inloggen.txt': 'inloggen\n' })
    .commit('Uitloggen toegevoegd', { 'uitloggen.txt': 'uitloggen\n' });

  await openRepositories(page, repository);
  await page.getByRole('link', { name: 'History' }).click();
  await expect(page).toHaveURL(/\/history$/);

  const commits = page.getByRole('region', { name: 'Commits' }).getByRole('option');

  await expect(commits).toHaveCount(3);
  await expect(commits).toContainText(['Uitloggen toegevoegd', 'Inloggen toegevoegd', 'Eerste commit']);

  await commits.filter({ hasText: 'Inloggen toegevoegd' }).click();

  const details = page.locator('app-commit-details');

  // De bestanden staan open; de titel en de gegevens staan in het tabblad Details.
  await expect(details.getByRole('listbox', { name: 'Files changed in this commit' })).toContainText('inloggen.txt');
  await expect(details.getByRole('heading', { name: 'Inloggen toegevoegd' })).toBeHidden();
  await details.getByRole('tab', { name: 'Details' }).click();
  await expect(details.getByRole('heading', { name: 'Inloggen toegevoegd' })).toBeVisible();
  await details.getByRole('tab', { name: 'Files' }).click();

  await page.getByLabel('Search commit messages').fill('uitloggen');
  await expect(commits).toHaveCount(1);
  await expect(commits).toContainText('Uitloggen toegevoegd');
});
