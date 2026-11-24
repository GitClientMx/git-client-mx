// Geeft de *.spec.ts-bestanden (relatief aan frontend/) die een van de opgegeven bestanden
// direct of via imports raken. Gebruik: node scripts/related-specs.mjs <bestand>...
// Uitvoer: een pad per regel, of "ALL" als de reikwijdte niet te bepalen is.
import { readdirSync, readFileSync, statSync, existsSync } from 'node:fs';
import { join, dirname, relative, resolve } from 'node:path';

const frontend = resolve('frontend');
const norm = (p) => p.replaceAll(String.fromCharCode(92), '/');
const walk = (dir) => readdirSync(dir).flatMap((n) => {
  if (n === 'node_modules') return [];
  const p = join(dir, n);
  return statSync(p).isDirectory() ? walk(p) : [p];
});

const files = [...walk(join(frontend, 'src')), ...walk(join(frontend, 'bindings'))]
  .filter((f) => f.endsWith('.ts')).map(norm);
const known = new Set(files);

function resolveImport(from, spec) {
  let base;
  if (spec.startsWith('@bindings/')) base = norm(join(frontend, 'bindings', spec.slice(10)));
  else if (spec.startsWith('.')) base = norm(resolve(dirname(from), spec));
  else return null;
  for (const c of [base, `${base}.ts`, `${base}/index.ts`]) if (known.has(c)) return c;
  return null;
}

// importer-graaf omgekeerd: bestand -> wie importeert het
const importedBy = new Map();
const re = /(?:import|export)\s[^'";]*?from\s*['"]([^'"]+)['"]|import\s*\(\s*['"]([^'"]+)['"]\s*\)|import\s*['"]([^'"]+)['"]/g;
for (const f of files) {
  const src = readFileSync(f, 'utf8');
  for (const m of src.matchAll(re)) {
    const t = resolveImport(f, m[1] ?? m[2] ?? m[3]);
    if (t) (importedBy.get(t) ?? importedBy.set(t, new Set()).get(t)).add(f);
  }
}

// html/scss/css van een component horen bij het .ts-bestand met dezelfde naam
const seeds = [];
for (const arg of process.argv.slice(2)) {
  let p = norm(resolve(arg));
  if (/\.(html|scss|css)$/.test(p)) p = p.replace(/\.[^.]+$/, '.ts');
  if (known.has(p)) seeds.push(p);
  else if (/\/frontend\/(src|bindings)\//.test(p) && !existsSync(p)) continue; // verwijderd
  else { console.log('ALL'); process.exit(0); }
}

const seen = new Set(seeds);
const queue = [...seeds];
while (queue.length) for (const up of importedBy.get(queue.pop()) ?? []) if (!seen.has(up)) { seen.add(up); queue.push(up); }
for (const f of [...seen].filter((f) => f.endsWith('.spec.ts')).sort()) console.log(norm(relative(frontend, f)));
