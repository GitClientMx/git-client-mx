import { expect, type Page } from '@playwright/test';
import { execFileSync } from 'node:child_process';
import { randomUUID } from 'node:crypto';
import { mkdirSync, writeFileSync } from 'node:fs';
import { basename, dirname, join } from 'node:path';

const root = process.env['GCMX_E2E_ROOT'] ?? '';

if (root === '') {
  throw new Error('GCMX_E2E_ROOT ontbreekt; start de tests met `npm run e2e`.');
}

/** De voorbeeldrepository die serve.mjs in de recente lijst zet. */
export const exampleRepository = join(root, 'voorbeeld');

/** Dezelfde git-config als de server (serve.mjs): een vaste naam, geen ondertekening. */
const gitEnv = { ...process.env, GIT_CONFIG_GLOBAL: join(root, 'gitconfig'), GIT_CONFIG_NOSYSTEM: '1' };

/** Draait git in `cwd` en geeft de uitvoer zonder witruimte eromheen. */
export function git(cwd: string, ...args: string[]): string {

  return execFileSync('git', args, { cwd, env: gitEnv, encoding: 'utf8' }).trim();
}

/** Een testrepository op schijf, met wat de tests ermee doen buiten de app om. */
export class Repository {

  constructor(readonly path: string) {}

  /** De mapnaam, zoals de app hem toont. */
  get name(): string {

    return basename(this.path);
  }

  /** Draait git in deze repository. */
  git(...args: string[]): string {

    return git(this.path, ...args);
  }

  /** Schrijft een bestand in de werkmap, met de mappen ervoor. */
  write(file: string, content: string): this {

    const path = join(this.path, file);

    mkdirSync(dirname(path), { recursive: true });
    writeFileSync(path, content);

    return this;
  }

  /** Schrijft de bestanden en commit alles wat er in de werkmap veranderd is. */
  commit(message: string, files: Record<string, string> = {}): this {

    for (const [file, content] of Object.entries(files)) {
      this.write(file, content);
    }

    this.git('add', '--all');
    this.git('commit', '--quiet', '-m', message);

    return this;
  }

  /** Het onderwerp van de laatste commit. */
  lastSubject(): string {

    return this.git('log', '-1', '--format=%s');
  }
}

/** Een eigen map per repository, zodat de mapnaam (en dus de naam in de app) vrij te kiezen is. */
function freshDir(name: string): string {

  const parent = join(root, 'repos', randomUUID().slice(0, 8));

  mkdirSync(parent, { recursive: true });

  return join(parent, name);
}

/** Een nieuwe repository op main met één commit. */
export function createRepository(name: string, files: Record<string, string> = { 'README.md': `# ${name}\n` }): Repository {

  const path = freshDir(name);

  mkdirSync(path);
  git(path, 'init', '--quiet');

  return new Repository(path).commit('Eerste commit', files);
}

/** Een lege bare repository, als remote op schijf: pushen en ophalen zonder netwerk of wachtwoord. */
export function createRemote(): string {

  const path = freshDir('origin.git');

  mkdirSync(path);
  git(path, 'init', '--quiet', '--bare');

  return path;
}

/** Een kloon van een remote, zoals iemand anders hem heeft. */
export function cloneRepository(remote: string, name: string): Repository {

  const path = freshDir(name);

  git(dirname(path), 'clone', '--quiet', remote, name);

  return new Repository(path);
}

/**
 * Opent de repositories in de app, de eerste actief, zoals de app ze na een herstart terugzet: via
 * de bewaarde tabs. Het openen gaat dan langs dezelfde weg als in het echt; alleen de mapkeuze,
 * die in de servermodus niet kan, valt weg.
 */
export async function openRepositories(page: Page, ...repositories: Repository[]): Promise<void> {

  const saved = { roots: repositories.map((repository) => repository.path), active: repositories[0]?.path ?? null };

  await page.goto('/');
  await page.evaluate((value) => localStorage.setItem('open-repositories', value), JSON.stringify(saved));
  await page.reload();
  await expect(page.getByRole('navigation', { name: 'Views' })).toBeVisible();
  await showChanges(page);
}

/** Een geopende repository begint op Dossiers (START_VIEW); dit gaat via de tab naar Changes. */
export async function showChanges(page: Page): Promise<void> {

  await expect(page).toHaveURL(/\/dossiers$/);
  await page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: /^Changes/ }).click();
  await expect(page).toHaveURL(/\/changes$/);
}

/** Een weergave die niet als vaste tab in beeld staat, opent uit het menu van Look up (lookups.ts). */
export async function openLookup(page: Page, label: string): Promise<void> {

  await page.getByRole('navigation', { name: 'Views' }).getByRole('button', { name: 'Look up' }).click();
  await page.getByRole('menuitem', { name: new RegExp(`^${label}`) }).click();
}
