import { expect, test } from '@playwright/test';
import { existsSync, mkdirSync, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';

import { createRepository, git } from './fixtures';

// In de servermodus is er geen mapkiezer: de tests typen de locatie.

test('kloont een repository en opent hem als tab', async ({ page }) => {
  const source = createRepository('bron', { 'README.md': '# Bron\n' });
  const parent = dirname(source.path);

  await page.goto('/');
  await page.getByRole('button', { name: 'Clone repository…' }).click();

  const dialog = page.getByRole('dialog', { name: 'Clone repository' });

  await dialog.getByLabel('Address').fill(source.path);
  // De naam volgt het adres, tot je hem zelf verandert.
  await expect(dialog.getByLabel('Folder name')).toHaveValue('bron');
  await dialog.getByLabel('Location').fill(parent);
  await dialog.getByLabel('Folder name').fill('kloon');
  await dialog.getByRole('button', { name: 'Clone', exact: true }).click();

  await expect(page).toHaveURL(/\/changes$/);
  await expect(page).toHaveTitle('kloon — Git Client MX');
  expect(git(join(parent, 'kloon'), 'log', '-1', '--format=%s')).toBe('Eerste commit');
});

test('weigert te klonen in een map die niet leeg is', async ({ page }) => {
  const source = createRepository('bron');
  const parent = dirname(source.path);
  const busy = join(parent, 'bezet');

  mkdirSync(busy);
  writeFileSync(join(busy, 'eigen.txt'), 'van mij\n');

  await page.goto('/');
  await page.getByRole('button', { name: 'Clone repository…' }).click();

  const dialog = page.getByRole('dialog', { name: 'Clone repository' });

  await dialog.getByLabel('Address').fill(source.path);
  await dialog.getByLabel('Location').fill(parent);
  await dialog.getByLabel('Folder name').fill('bezet');
  await dialog.getByRole('button', { name: 'Clone', exact: true }).click();

  await expect(dialog.getByRole('alert')).toContainText('A folder with this name already exists there and is not empty.');
  expect(readdirSync(busy)).toEqual(['eigen.txt']);
});

test('maakt een nieuwe repository met een eigen eerste branch', async ({ page }) => {
  const parent = dirname(createRepository('buur').path);

  await page.goto('/');
  await page.getByRole('button', { name: 'New repository…' }).click();

  const dialog = page.getByRole('dialog', { name: 'New repository' });

  // De eerste branch komt uit init.defaultBranch van de config van de server.
  await expect(dialog.getByLabel('First branch')).toHaveValue('main');
  await dialog.getByLabel('Location').fill(parent);
  await dialog.getByLabel('Name', { exact: true }).fill('nieuw');
  await dialog.getByLabel('First branch').fill('trunk');
  await dialog.getByRole('button', { name: 'Create' }).click();

  await expect(page).toHaveURL(/\/changes$/);
  await expect(page.locator('app-branch-menu')).toContainText('trunk');
  expect(existsSync(join(parent, 'nieuw', '.git'))).toBe(true);
});
