import { expect, test } from '@playwright/test';

import { createRepository, openRepositories } from './fixtures';

test('bergt wijzigingen op en zet ze vanuit Stashes terug', async ({ page }) => {
  const repository = createRepository('stash').write('README.md', '# stash\n\nHalf af.\n');

  await openRepositories(page, repository);
  await page.getByRole('button', { name: 'Opbergen' }).click();

  const dialog = page.getByRole('dialog', { name: 'Wijzigingen opbergen' });

  await dialog.getByLabel('Omschrijving').fill('Half werk');
  await dialog.getByRole('button', { name: 'Opbergen' }).click();

  await expect(page.getByText('Geen wijzigingen. De werkmap is gelijk aan de laatste commit.')).toBeVisible();
  expect(repository.git('stash', 'list', '--format=%s')).toContain('Half werk');

  await page.getByRole('link', { name: 'Stashes' }).click();

  const stash = page.getByRole('region', { name: 'Stashes' }).getByRole('button', { name: /Half werk/ });

  await stash.click();
  await page.getByRole('button', { name: 'Toepassen en weggooien' }).click();

  // Eerst wachten tot de app klaar is: tijdens het terugzetten bestaat refs/stash even niet.
  await expect(stash).toHaveCount(0);
  expect(repository.git('stash', 'list')).toBe('');
  expect(repository.git('status', '--porcelain')).toBe('M README.md');
});
