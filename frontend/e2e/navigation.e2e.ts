import { expect, test } from '@playwright/test';

import { createRepository, openRepositories } from './fixtures';

test('gaat met de command palette en de sneltoetsen naar een andere weergave', async ({ page }) => {
  await openRepositories(page, createRepository('palette'));

  await page.keyboard.press('Control+k');

  const search = page.getByRole('combobox', { name: 'Commando zoeken' });

  await expect(search).toBeFocused();
  await search.fill('naar branches');
  await search.press('Enter');

  await expect(page).toHaveURL(/\/branches$/);
  await expect(search).toBeHidden();

  await page.keyboard.press('Control+2');
  await expect(page).toHaveURL(/\/history$/);
});

test('houdt twee repositories open in tabs, ook na herladen', async ({ page }) => {
  const een = createRepository('een');
  const twee = createRepository('twee');

  await openRepositories(page, een, twee);

  const tabs = page.getByRole('tablist', { name: 'Open repositories' });

  await expect(tabs.getByRole('tab')).toHaveText(['een', 'twee']);
  await expect(tabs.getByRole('tab', { selected: true })).toHaveText('een');
  await expect(page).toHaveTitle('een — Git Client MX');

  await tabs.getByRole('tab', { name: 'twee' }).click();
  await expect(page).toHaveTitle('twee — Git Client MX');

  await page.reload();
  await expect(tabs.getByRole('tab')).toHaveText(['een', 'twee']);
  await expect(tabs.getByRole('tab', { selected: true })).toHaveText('twee');

  await page.getByRole('button', { name: 'twee sluiten' }).click();
  await expect(tabs).toBeHidden();
  await expect(page).toHaveTitle('een — Git Client MX');
});
