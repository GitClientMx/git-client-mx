import { expect, test } from '@playwright/test';

import { createRepository, openRepositories } from './fixtures';

test('sleept een branch in de graph op main, kiest Merge in het menu en bevestigt', async ({ page }) => {
  const repository = createRepository('slepen');

  repository.git('checkout', '--quiet', '-b', 'feature');
  repository.commit('Werk op feature', { 'feature.txt': 'feature\n' });
  repository.git('checkout', '--quiet', 'main');
  repository.commit('Werk op main', { 'main.txt': 'main\n' });

  await openRepositories(page, repository);
  await page.getByRole('link', { name: 'History' }).click();
  await expect(page).toHaveURL(/\/history$/);

  const feature = page.locator('app-commit-list [data-ref="feature"]');
  const main = page.locator('app-commit-list [data-ref="main"]');

  await expect(feature).toBeVisible();

  const from = (await feature.boundingBox())!;
  const to = (await main.boundingBox())!;

  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  await page.mouse.move(from.x + 30, from.y + 40, { steps: 4 });
  await page.mouse.move(to.x + to.width / 2, to.y + to.height / 2, { steps: 8 });
  await page.mouse.up();

  // Loslaten doet nog niets: eerst het menu, dan de bevestiging van de merge.
  const menu = page.locator('app-graph-drop-menu');

  await expect(menu).toContainText('Merge feature into main');
  await expect(menu).toContainText('Rebase feature onto main');
  expect(repository.lastSubject()).toBe('Werk op main');

  await menu.getByRole('menuitem', { name: /Merge feature into main/ }).click();

  const dialog = page.getByRole('dialog', { name: /Merge feature into main/ });

  await expect(dialog).toBeVisible();
  expect(repository.lastSubject()).toBe('Werk op main');
  await dialog.getByRole('button', { name: 'Merge', exact: true }).click();

  await expect.poll(() => repository.lastSubject()).toMatch(/^Merge branch 'feature'/);
  expect(repository.git('branch', '--show-current')).toBe('main');
});
