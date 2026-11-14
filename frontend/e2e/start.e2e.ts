import { expect, test } from '@playwright/test';

import { exampleRepository } from './fixtures';

test('opent een repository uit de recente lijst op het startscherm', async ({ page }) => {
  await page.goto('/');

  await expect(page.getByRole('heading', { name: 'Git Client MX' })).toBeVisible();
  // De git van de runner is gevonden: zonder kan er niets geopend worden.
  await expect(page.getByRole('contentinfo')).toContainText(/git \d+\.\d+/);

  // De knop om te openen heeft het pad als titel; het kruisje ernaast haalt hem uit de lijst.
  await page.getByRole('button', { name: /^voorbeeld/ }).and(page.getByTitle(exampleRepository)).click();

  await expect(page).toHaveURL(/\/changes$/);
  await expect(page).toHaveTitle('voorbeeld — Git Client MX');
  await expect(page.locator('app-branch-menu')).toContainText('main');

  const unstaged = page.getByRole('listbox', { name: 'Ongestagede bestanden', exact: true }).getByRole('option');

  await expect(unstaged).toHaveCount(2);
  await expect(unstaged.filter({ hasText: 'README.md' })).toBeVisible();
  await expect(unstaged.filter({ hasText: 'notities.txt' })).toBeVisible();
});
