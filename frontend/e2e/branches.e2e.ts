import { expect, test } from '@playwright/test';

import { createRepository, openRepositories } from './fixtures';

test('maakt een branch, wisselt ernaartoe en weer terug', async ({ page }) => {
  const repository = createRepository('branches');

  await openRepositories(page, repository);
  await page.getByRole('link', { name: 'Branches' }).click();

  await page.getByRole('button', { name: 'Nieuwe branch', exact: true }).click();

  const dialog = page.getByRole('dialog', { name: 'Nieuwe branch' });

  await dialog.getByLabel('Naam').fill('feature/inloggen');
  await dialog.getByRole('button', { name: 'Aanmaken' }).click();
  await expect(dialog).toBeHidden();

  await expect(page.locator('app-branch-menu')).toContainText('feature/inloggen');
  expect(repository.git('branch', '--show-current')).toBe('feature/inloggen');

  const local = page.getByRole('region', { name: /^Lokaal/ }).getByRole('listitem');

  await expect(local).toHaveCount(2);
  await local.filter({ hasText: 'main' }).getByRole('button', { name: 'Acties voor main' }).click();
  await page.getByRole('menuitem', { name: 'Wisselen' }).click();

  await expect(page.locator('app-branch-menu')).toContainText('main');
  await expect.poll(() => repository.git('branch', '--show-current')).toBe('main');
});
