import { expect, test } from '@playwright/test';

import { createRepository, openRepositories } from './fixtures';

test('naast elkaar: de scheiding is te verslepen en elke kant scrolt zelf opzij', async ({ page }) => {
  const short = Array.from({ length: 20 }, (_, i) => `import { Ding${i} } from './ding-${i}';`);
  const long = short.map((line, i) => (i % 2 === 0 ? `import { Ding${i}, ${'EenHeelLangDing, '.repeat(8)}Laatste } from './ding-${i}';` : line));
  const repository = createRepository('naast-elkaar', { 'imports.ts': `${short.join('\n')}\n` }).write('imports.ts', `${long.join('\n')}\n`);

  await openRepositories(page, repository);
  await page.getByRole('listbox', { name: 'Unstaged files', exact: true }).getByRole('option', { name: 'imports.ts' }).click();
  // Unified en Split zijn een schakelaar (radiogroep) in de kop van de diff.
  await page.getByRole('radio', { name: 'Split' }).click();

  const viewer = page.locator('app-diff-viewer');
  const divider = viewer.getByRole('separator', { name: 'Split between old and new' });
  const before = await divider.boundingBox();

  expect(before).not.toBeNull();

  // Naar links slepen: de nieuwe kant wordt breder, en dat onthoudt de app.
  await page.mouse.move(before!.x + 2, before!.y + 100);
  await page.mouse.down();
  await page.mouse.move(before!.x - 200, before!.y + 100, { steps: 5 });
  await page.mouse.up();

  await expect.poll(async () => (await divider.boundingBox())?.x).toBeLessThan(before!.x - 150);
  expect(Number(await page.evaluate(() => localStorage.getItem('diff-split-ratio')))).toBeLessThan(0.5);

  // Shift en het wiel boven de nieuwe kant: alleen die kant schuift opzij.
  const after = await divider.boundingBox();

  await page.mouse.move(after!.x + 200, after!.y + 100);
  await page.keyboard.down('Shift');
  await page.mouse.wheel(0, 200);
  await page.keyboard.up('Shift');

  await expect.poll(() => viewer.evaluate((element) => element.style.getPropertyValue('--diff-shift-right'))).not.toBe('0px');
  expect(await viewer.evaluate((element) => element.style.getPropertyValue('--diff-shift-left'))).toBe('0px');

  // Dubbelklik: weer half om half.
  await divider.dblclick();
  await expect.poll(() => page.evaluate(() => localStorage.getItem('diff-split-ratio'))).toBe('0.5');
});
