import { expect, test } from '@playwright/test';

import { createRepository, openLookup, openRepositories } from './fixtures';

test('bladert door de bestanden van een commit zoals in Verkenner, en opent een bestand met kleur', async ({ page }) => {
  const repository = createRepository('bladeren', { 'README.md': '# Bladeren\n' })
    .commit('Code toegevoegd', {
      'src/main.go': 'package main\n\n// start de app\nfunc main() {}\n',
      'src/util/strings.go': 'package util\n',
      'docs/gids.md': '# Gids\n',
    });

  await openRepositories(page, repository);
  await openLookup(page, 'Browse files');
  await expect(page).toHaveURL(/\/browse$/);

  // Links de boom met alleen de mappen, rechts de lijst met de mappen eerst.
  const tree = page.getByRole('tree', { name: 'Folders' });
  const list = page.getByRole('grid', { name: 'Files' });

  await expect(tree.getByRole('treeitem')).toHaveCount(3);
  await expect(list.getByRole('row')).toHaveCount(4);
  // Rechts de repository zelf, zolang er niets gekozen is.
  await expect(page.getByRole('complementary', { name: 'Chosen item' })).toContainText('The whole repository');

  // Een map openen met dubbelklikken: Terug en Omhoog worden beschikbaar, de boom volgt.
  await list.getByRole('row', { name: /src/ }).dblclick();
  await expect(page).toHaveURL(/dir=src$/);
  await expect(list.getByRole('row')).toHaveCount(3);
  await expect(page.getByRole('button', { name: 'Back' })).toBeEnabled();
  await expect(tree.getByRole('treeitem', { selected: true })).toContainText('src');

  // Een bestand openen: de tekst heeft kleur, en Omhoog gaat terug naar de map.
  await list.getByRole('row', { name: /main\.go/ }).dblclick();
  await expect(page.locator('.tok-keyword').first()).toHaveText('package');
  await expect(page.locator('.tok-comment')).toHaveText('// start de app');
  await expect(page.getByRole('complementary', { name: 'Chosen item' })).toContainText('4 lines');

  await page.getByRole('button', { name: 'Up', exact: true }).click();
  await expect(page).toHaveURL(/dir=src$/);
  await expect(list.getByRole('row')).toHaveCount(3);

  // De boom: een map openklappen en erheen gaan.
  await tree.getByRole('treeitem').filter({ hasText: 'docs' }).click();
  await expect(page).toHaveURL(/dir=docs$/);
  await expect(list.getByRole('row', { name: /gids\.md/ })).toBeVisible();
});
