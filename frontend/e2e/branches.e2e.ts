import { expect, test } from '@playwright/test';

import { createRepository, openLookup, openRepositories } from './fixtures';

test('maakt een branch, wisselt ernaartoe en weer terug', async ({ page }) => {
  const repository = createRepository('branches');

  await openRepositories(page, repository);
  await openLookup(page, 'Branches');

  await page.getByRole('button', { name: 'New branch…', exact: true }).click();

  const dialog = page.getByRole('dialog', { name: 'New branch' });

  await dialog.getByLabel('Name').fill('feature/inloggen');
  await dialog.getByRole('button', { name: 'Create' }).click();
  await expect(dialog).toBeHidden();

  await expect(page.locator('app-branch-menu')).toContainText('feature/inloggen');
  expect(repository.git('branch', '--show-current')).toBe('feature/inloggen');

  // De nieuwe branch is de huidige; main zit er helemaal in, en staat bij Merged into feature/inloggen.
  await expect(page.getByRole('region', { name: 'Current' })).toContainText('feature/inloggen');
  await page.getByRole('region', { name: 'Merged into feature/inloggen' }).getByRole('button', { name: /main/ }).click();
  await page.getByRole('complementary', { name: 'The chosen branch' }).getByRole('button', { name: 'More for main' }).click();
  await page.getByRole('menuitem', { name: 'Switch' }).click();

  await expect(page.locator('app-branch-menu')).toContainText('main');
  await expect.poll(() => repository.git('branch', '--show-current')).toBe('main');
});
