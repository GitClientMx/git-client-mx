import { Locator, expect, test } from '@playwright/test';

import { createRepository, openLookup, openRepositories } from './fixtures';

test('bladert door de bestanden van een commit zoals in Verkenner, en opent een bestand met kleur', async ({ page }) => {
  const repository = createRepository('bladeren', { 'README.md': '# Bladeren\n' })
    .commit('Code toegevoegd', {
      'src/main.go': 'package main\n\n// start de app\nfunc main() {}\n',
      'src/util/strings.go': 'package util\n',
      'docs/gids.md': '# Gids\n',
      'web.ts': "import { x } from './weg';\nexport const y: number = x;\n",
      'data.json': '{\n  "naam": "demo",\n  "lijst": [\n    1,\n    2\n  ]\n}\n',
    });

  await openRepositories(page, repository);
  await openLookup(page, 'Browse files');
  await expect(page).toHaveURL(/\/browse$/);

  // Links de boom met de mappen en bestanden, rechts de lijst met de mappen eerst.
  const tree = page.getByRole('tree', { name: 'Files' });
  const list = page.getByRole('grid', { name: 'Files' });

  await expect(tree.getByRole('treeitem')).toHaveCount(6);
  await expect(list.getByRole('row')).toHaveCount(6);
  // Rechts de repository zelf, zolang er niets gekozen is.
  await expect(page.getByRole('complementary', { name: 'Chosen item' })).toContainText('The whole repository');

  // Een map openen met dubbelklikken: Terug en Omhoog worden beschikbaar, de boom volgt.
  await list.getByRole('row', { name: /src/ }).dblclick();
  await expect(page).toHaveURL(/dir=src$/);
  await expect(list.getByRole('row')).toHaveCount(3);
  await expect(page.getByRole('button', { name: 'Back' })).toBeEnabled();
  await expect(tree.getByRole('treeitem', { selected: true })).toContainText('src');

  // Een bestand openen in de editor. Wat de CSP tegenhoudt of niet laadt, mag niet stil voorbijgaan.
  const problems: string[] = [];

  page.on('console', (message) => {

    if (message.type() === 'error' || message.type() === 'warning') {
      problems.push(message.text());
    }
  });
  page.on('pageerror', (error) => problems.push(error.message));

  await list.getByRole('row', { name: /main\.go/ }).dblclick();

  const viewer = page.locator('app-code-viewer');
  const lines = viewer.locator('.view-line');

  await expect(lines).toHaveCount(5);
  await expect(viewer.locator('.margin-view-overlays .line-numbers').first()).toHaveText('1');
  await expect.poll(() => viewer.locator('.minimap').evaluateAll((maps) => maps.every((map) => map.clientWidth === 0))).toBe(true);
  await expect(viewer.getByRole('textbox', { name: 'Contents of src/main.go' })).toBeAttached();
  await expect(page.getByRole('complementary', { name: 'Chosen item' })).toContainText('4 lines');

  // Kleur: het sleutelwoord heeft een andere kleur dan gewone tekst.
  const token = (text: string): Locator => viewer.locator('.view-line span span', { hasText: text }).first();
  const colorOf = (text: string): Promise<string> => token(text).evaluate((element) => getComputedStyle(element).color);

  await expect.poll(async () => (await colorOf('package')) !== (await colorOf('main'))).toBe(true);

  // Zoeken met het veld in de kop: de regel wordt gemarkeerd, zonder zoekbalk van de editor.
  await page.getByRole('searchbox', { name: 'Find in this file' }).fill('func');
  await expect(viewer.locator('.view-overlays .code-viewer__match')).toHaveCount(1);
  await expect(viewer.locator('.find-widget')).toHaveCount(0);

  // Het thema wisselt mee.
  const background = (): Promise<string> => viewer.locator('.monaco-editor-background').first().evaluate((element) => getComputedStyle(element).backgroundColor);

  await page.evaluate(() => (document.documentElement.dataset['theme'] = 'light'));
  await expect.poll(background).toBe('rgb(255, 255, 255)');
  await page.evaluate(() => (document.documentElement.dataset['theme'] = 'dark'));
  await expect.poll(background).toBe('rgb(24, 25, 28)');

  // Kopiëren met het eigen menu: Monaco's selectie ziet het menu van de app niet.
  await page.context().grantPermissions(['clipboard-read', 'clipboard-write']);
  await lines.first().click({ clickCount: 3 });
  await lines.first().click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Copy' }).click();
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain('package main');

  // En met het toetsenbord.
  await page.evaluate(() => navigator.clipboard.writeText(''));
  await lines.nth(3).click({ clickCount: 3 });
  await page.keyboard.press('Control+C');
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toContain('func main() {}');

  await page.screenshot({ path: test.info().outputPath('browse-file.png') });

  // Het bestand is te bewerken: Alt+links gaat vanuit de editor terug.
  await lines.first().click();
  await page.keyboard.press('Alt+ArrowLeft');
  await expect(page).toHaveURL(/dir=src$/);
  expect(problems).toEqual([]);
  await expect(list.getByRole('row')).toHaveCount(3);

  // Een JSON-bestand: kleur en folding komen uit de json-worker.
  await page.goto(page.url().replace(/dir=src$/, 'path=data.json'));

  const folding = viewer.locator('.codicon-folding-expanded');

  await expect(viewer.locator('.view-line').first()).toBeVisible();
  await lines.first().hover();
  await expect(folding.first()).toBeAttached();
  await expect.poll(() => page.evaluate(() => document.fonts.check('16px codicon'))).toBe(true);
  await expect.poll(() => page.workers().length).toBeGreaterThan(0);
  await page.screenshot({ path: test.info().outputPath('browse-json.png') });
  expect(problems).toEqual([]);

  // Een TypeScript-bestand: kleur, geen rode strepen om de import die hier niet te vinden is, en de zware worker blijft liggen.
  const started = page.workers().length;

  await page.goto(page.url().replace(/path=data\.json$/, 'path=web.ts'));
  await expect(lines.first()).toContainText('import');
  await page.waitForTimeout(1500);
  await expect(viewer.locator('.squiggly-error')).toHaveCount(0);
  expect(page.workers().length).toBe(started);
  expect(problems).toEqual([]);

  // Vanuit de editor blijft de command palette van de app werken, en komt er geen zoekbalk van Monaco: ook niet nu de modules
  // per taal geladen zijn, die meer van Monaco meebrengen.
  await lines.first().click();
  await page.keyboard.press('Control+F');
  await expect(viewer.locator('.find-widget')).toHaveCount(0);
  await page.keyboard.press('F1');
  await expect(page.locator('.quick-input-widget')).toHaveCount(0);
  await page.keyboard.press('Control+K');
  await expect(page.getByRole('dialog')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);

  await page.goto(page.url().replace(/path=web\.ts$/, 'dir=src'));
  await expect(page).toHaveURL(/dir=src$/);

  // De boom: een map openklappen en erheen gaan.
  await tree.getByRole('treeitem').filter({ hasText: 'docs' }).click();
  await expect(page).toHaveURL(/dir=docs$/);
  await expect(list.getByRole('row', { name: /gids\.md/ })).toBeVisible();

  // En met een klik van bestand naar bestand.
  await tree.getByRole('treeitem', { name: 'data.json' }).click();
  await expect(page).toHaveURL(/path=data\.json$/);
  await expect(viewer.getByRole('textbox', { name: 'Contents of data.json' })).toBeAttached();
  await tree.getByRole('treeitem', { name: 'web.ts' }).click();
  await expect(lines.first()).toContainText('import');
  await expect(tree.getByRole('treeitem', { selected: true })).toContainText('web.ts');
});

test('toont een bestand van een ouder commit alleen-lezen, waar Tab en Backspace niet typen', async ({ page }) => {
  const repository = createRepository('alleen-lezen', { 'main.go': 'package main\n\nfunc main() {}\n' });
  const older = repository.git('rev-parse', 'HEAD').trim();
  const problems: string[] = [];

  repository.commit('Later', { 'later.txt': 'later' });
  await openRepositories(page, repository);
  await openLookup(page, 'Browse files');
  await expect(page).toHaveURL(/\/browse$/);
  page.on('console', (message) => {

    if (message.type() === 'error' || message.type() === 'warning') {
      problems.push(message.text());
    }
  });
  page.on('pageerror', (error) => problems.push(error.message));
  await page.goto(`${page.url()}?rev=${older}&path=main.go`);

  const viewer = page.locator('app-code-viewer');
  const lines = viewer.locator('.view-line');

  await expect(lines.first()).toHaveText(/package\s+main/);
  await expect(page.locator('.editbar')).toHaveCount(0);

  // Tab gaat de editor in en er weer uit, en typt niets.
  const focused = (): Promise<boolean> => viewer.evaluate((element) => element.contains(document.activeElement));

  await lines.first().click();
  await expect.poll(focused).toBe(true);
  await page.keyboard.press('Tab');
  await expect.poll(focused).toBe(false);
  await page.keyboard.press('Shift+Tab');
  await expect.poll(focused).toBe(true);
  await expect(lines.first()).toHaveText(/package\s+main/);
  await expect(page.locator('app-code-viewer')).toHaveCount(1);

  // Backspace vanuit de editor gaat omhoog.
  await lines.first().click();
  await page.keyboard.press('Backspace');
  await expect(page).not.toHaveURL(/path=/);
  expect(problems).toEqual([]);
});

test('bewerkt een bestand in de editor en slaat het op in de werkmap', async ({ page }) => {
  const repository = createRepository('bewerken', { 'app.ts': 'export class App {\n  name: string = "demo";\n}\n' });
  const problems: string[] = [];

  page.on('pageerror', (error) => problems.push(error.message));
  await openRepositories(page, repository);
  await openLookup(page, 'Browse files');
  await page.getByRole('grid', { name: 'Files' }).getByRole('row', { name: /app\.ts/ }).dblclick();

  const viewer = page.locator('app-code-viewer');
  const lines = viewer.locator('.view-line');
  const colorOf = (text: string): Promise<string> =>
    viewer.locator('.view-line span span', { hasText: text }).first().evaluate((element) => getComputedStyle(element).color);

  // Sleutelwoord, type, tekst en een gewone naam hebben elk hun eigen kleur.
  await expect.poll(async () => new Set(await Promise.all(['class', 'App', 'demo', 'name'].map(colorOf))).size).toBe(4);

  // Zolang opslaan lukt is er geen balk; alleen een schermlezer hoort de stand.
  const saveStatus = page.locator('.save-status');

  await expect(saveStatus).toHaveText('Saved');
  await expect(page.locator('.editbar')).toHaveCount(0);

  await lines.nth(1).click();
  await page.keyboard.press('End');
  await page.keyboard.type(' // nieuw');
  await page.keyboard.press('Backspace');
  await page.screenshot({ path: test.info().outputPath('browse-edit.png') });

  // Zonder iets in te drukken staat het op schijf.
  await expect.poll(() => repository.git('diff', '--stat')).toContain('app.ts');
  await expect(saveStatus).toHaveText('Saved');
  await expect(page.locator('.editbar')).toHaveCount(0);
  expect(repository.git('diff')).toContain('+  name: string = "demo"; // nieu');

  // Wat buiten de app verandert, komt vanzelf in de editor.
  repository.git('checkout', '--', 'app.ts');
  await expect(lines.nth(1)).not.toContainText('nieu');
  expect(problems).toEqual([]);
});
