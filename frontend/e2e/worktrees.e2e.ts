import { expect, test } from '@playwright/test';
import { join } from 'node:path';

import { createRepository, openRepositories, Repository } from './fixtures';

test('toont agent-worktrees met hun conflicten, en haalt er een weg met zijn branch', async ({ page }) => {
  const repository = createRepository('cockpit', { 'app.txt': 'app\n' });
  const login = new Repository(join(repository.path, '.claude', 'worktrees', 'login'));
  const docs = new Repository(join(repository.path, '.claude', 'worktrees', 'docs'));

  // Zoals Claude Code het doet: twee agents in .claude/worktrees, die allebei app.txt veranderen,
  // en main ook.
  repository.git('worktree', 'add', '--quiet', '-b', 'agent/login', login.path);
  repository.git('worktree', 'add', '--quiet', '-b', 'agent/docs', docs.path);
  login.commit('Inloggen', { 'app.txt': 'login\n' });
  docs.commit('Documentatie', { 'app.txt': 'docs\n', 'uitleg.md': 'uitleg\n' });
  // Alleen het gevolgde bestand: `add --all` zou de mappen van de agents als ingebedde
  // repositories meenemen.
  repository.write('app.txt', 'main\n').git('commit', '--quiet', '--all', '-m', 'Op main');

  await openRepositories(page, repository);
  await page.getByRole('link', { name: 'Worktrees' }).click();

  const list = page.getByRole('navigation', { name: 'Worktrees' });
  const item = (name: string) => list.getByRole('listitem').filter({ has: page.locator('.worktree__name', { hasText: name }) });

  await expect(list.getByRole('listitem')).toHaveCount(3);
  // login vraagt je: hij botst met main, en met docs (de chip).
  await expect(item('login')).toContainText('Conflicts with main in 1 file');
  await expect(item('login')).toContainText('Conflicts with docs in 1 file');

  // De mappen van de agents staan niet als niet-gevolgd in Changes.
  await expect.poll(() => repository.git('status', '--porcelain')).toBe('');

  // docs kiezen: zijn bestanden tegenover main, en dan weg, met zijn branch.
  await item('docs').click();
  await expect(page.getByRole('list', { name: 'Committed changes' }).getByRole('listitem')).toHaveCount(2);

  // Remove… staat onder ⋯ in de beslissing.
  await page.getByRole('button', { name: 'More actions' }).click();
  await page.getByRole('menuitem', { name: /^Remove…/ }).click();

  const dialog = page.getByRole('alertdialog', { name: 'Remove the worktree docs?' });

  await expect(dialog).toContainText('Also delete the branch agent/docs');
  await dialog.getByRole('button', { name: 'Remove' }).click();
  await expect(dialog).toBeHidden();

  await expect(list.getByRole('listitem')).toHaveCount(2);
  await expect.poll(() => repository.git('branch', '--list', 'agent/docs')).toBe('');
  expect(repository.git('worktree', 'list')).not.toContain('docs');
});
