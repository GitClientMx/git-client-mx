import { expect, test } from '@playwright/test';

import { createRepository, openRepositories } from './fixtures';

test('bergt wijzigingen op en zet ze vanuit Stashes terug', async ({ page }) => {
  const repository = createRepository('stash').write('README.md', '# stash\n\nHalf af.\n');

  await openRepositories(page, repository);
  await page.getByRole('button', { name: 'Stash', exact: true }).click();

  const dialog = page.getByRole('dialog', { name: 'Stash changes' });

  await dialog.getByLabel('Message').fill('Half werk');
  await dialog.getByRole('button', { name: 'Stash', exact: true }).click();

  await expect(page.getByText('No changes. The working tree matches the last commit.')).toBeVisible();
  expect(repository.git('stash', 'list', '--format=%s')).toContain('Half werk');

  await page.getByRole('link', { name: 'Stashes' }).click();

  const stash = page.getByRole('region', { name: 'Stashes' }).getByRole('button', { name: /Half werk/ });

  await stash.click();
  await page.getByRole('button', { name: 'Pop' }).click();

  // Eerst wachten tot de app klaar is: tijdens het terugzetten bestaat refs/stash even niet.
  await expect(stash).toHaveCount(0);
  expect(repository.git('stash', 'list')).toBe('');
  expect(repository.git('status', '--porcelain')).toBe('M README.md');
});
