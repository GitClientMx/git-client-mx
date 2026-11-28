// De sleutel voor "is er in de frontend iets veranderd": één hash over alle bestanden van de frontend, op volgorde, met hun pad, plus de versie van
// Node. Gebruikt door `npm run lint` (scripts/lint.mjs) en door het testcommando van de merge queue (scripts/queue-test.sh in de root), om een stap
// over te slaan die al slaagde op precies dezelfde invoer. De versies van ESLint, Angular en de rest zitten in package-lock.json en dus in de hash.
//
// Direct aangeroepen (`node scripts/inputs-hash.mjs`) schrijft het de sleutel naar de uitvoer.

import { createHash } from 'node:crypto';
import { readdirSync, readFileSync } from 'node:fs';
import { join, relative } from 'node:path';
import { pathToFileURL } from 'node:url';

// Wat nooit invloed heeft: gegenereerd of binnengehaald. De bindings horen er juist wel bij: ESLint negeert ze, maar de typen die erin staan
// sturen de regels en de tests van de bestanden die ze gebruiken, en een wijziging in de Go-kant die de frontend raakt, komt er alleen zo in.
const SKIPPED = new Set(['node_modules', 'dist', 'out-tsc', '.angular', 'playwright-report', 'test-results']);

/**
 * Alle bestanden onder een map, op volgorde, zonder wat in SKIPPED staat.
 */
export function filesUnder(dir) {

  const found = [];

  for (const entry of readdirSync(dir, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name))) {
    if (SKIPPED.has(entry.name)) {
      continue;
    }

    const path = join(dir, entry.name);

    if (entry.isDirectory()) {
      found.push(...filesUnder(path));
    } else if (entry.isFile()) {
      found.push(path);
    }
  }

  return found;
}

/**
 * De sleutel van de frontend in root: de inhoud van elk bestand met zijn pad, en de versie van Node.
 */
export function inputsHash(root) {

  const hash = createHash('sha256');

  hash.update(`node ${process.version}\0`);

  for (const file of filesUnder(root)) {
    hash.update(`${relative(root, file)}\0`);
    hash.update(readFileSync(file));
    hash.update('\0');
  }

  return hash.digest('hex');
}

if (process.argv[1] !== undefined && import.meta.url === pathToFileURL(process.argv[1]).href) {
  console.log(inputsHash(join(import.meta.dirname, '..')));
}
