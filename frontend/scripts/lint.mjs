// `npm run lint`: ESLint, maar niet opnieuw als er sinds de laatste geslaagde run niets veranderd is.
//
// Waarom een eigen script en niet `eslint --cache`: de configuratie is typegestuurd (recommendedTypeChecked). Een wijziging in een
// bestand kan de uitkomst voor een ander, onveranderd bestand veranderen (een type dat verschuift), en de cache per bestand van ESLint
// ziet dat niet. Daarom is de sleutel hier één hash over ALLES wat de uitkomst kan beïnvloeden (zie inputs-hash.mjs). Is die gelijk aan die van
// een eerdere geslaagde run, dan is de uitkomst dezelfde en slaan we lint over; verandert er iets, dan draait lint volledig, zoals altijd.
//
// Gemeten in de VM van de merge queue: 66 tot 78 s voor een volledige run. Een branch die de frontend niet aanraakt (en elke nieuwe
// poging van de queue) slaat hem nu over.
//
// De marker staat in .angular/eslint-pass. Niet in node_modules (`npm ci` wist dat), en niet in .angular/cache: `ng test` en `ng build`
// ruimen daar alles op wat niet van Angular is, en in de queue draaien die na lint. Gemeten: een bestand in .angular/cache was na een
// `ng test` weg, een in .angular ernaast niet. Alleen een geslaagde volledige run schrijft een marker.
//
// Met argumenten (`npm run lint -- src/app/x.ts`) draait ESLint gewoon, zonder marker te lezen of te schrijven: een gedeeltelijke run
// zegt niets over het geheel. Met --force draait hij ook als de marker er is.

import { spawnSync } from 'node:child_process';
import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';

import { inputsHash } from './inputs-hash.mjs';

const root = join(import.meta.dirname, '..');
const markers = join(root, '.angular', 'eslint-pass');

const args = process.argv.slice(2);
const force = args.includes('--force');
const passthrough = args.filter((arg) => arg !== '--force');
const full = passthrough.length === 0;

const key = full ? inputsHash(root) : '';
const marker = join(markers, key);

if (full && !force && existsSync(marker)) {
  console.log(`lint: sinds de laatste geslaagde run is er niets veranderd (${key.slice(0, 12)}); overgeslagen. Met --force draait hij toch.`);
  process.exit(0);
}

const eslint = join(root, 'node_modules', 'eslint', 'bin', 'eslint.js');
const result = spawnSync(process.execPath, [eslint, '.', ...passthrough], { cwd: root, stdio: 'inherit' });

if (result.status === 0 && full) {
  // Eén marker tegelijk: een oudere hoort bij een invoer die er niet meer is.
  rmSync(markers, { recursive: true, force: true });
  mkdirSync(markers, { recursive: true });
  writeFileSync(marker, `${new Date().toISOString()}\n`);
}

process.exit(result.status ?? 1);
