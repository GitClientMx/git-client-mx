// Maakt de screenshots in docs/screenshots voor de README. Het script bouwt een demo-repository
// (een verzonnen project, tidewatch, met een geschiedenis, branches, een stash en agent-worktrees),
// start de app in de servermodus met eigen instellingen en git-config en fotografeert de
// weergaven in Edge of Chromium. Niets van de ontwikkelaar doet mee.
//
// Eerst `npm run e2e:build`, dan `npm run screenshots`.
//
// `npm run screenshots:guide` maakt in plaats daarvan de screenshots voor de handleiding
// (site/src/assets/screenshots): dezelfde demo-repository, plus een repository midden in een bisect
// en een repository met commits die op geen branch meer staan. De README-screenshots blijven dan
// zoals ze zijn, want een nieuwe run geeft andere datums en dus een ander bestand.
//
// Met GCMX_SCREENSHOT_ONLY (namen met komma's, zoals `search,blame`) schrijft het alleen die plaatjes; de rest
// blijft staan, ook al loopt het script dezelfde weg.

/* eslint-disable max-len -- de demo-inhoud bestaat uit regels code in strings */
import { execFileSync, spawn } from 'node:child_process';
import { appendFileSync, existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join, resolve } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { chromium } from '@playwright/test';

import { serverBinary } from '../e2e/server-binary.mjs';

// Een korte, neutrale map: het pad staat in de statusbalk en in de cockpit in beeld.
const root = process.env.GCMX_SCREENSHOT_ROOT ?? (process.platform === 'win32' ? 'C:\\demo' : join(tmpdir(), 'demo'));
const guide = process.argv[2] === 'guide';
const repositoryRoot = resolve(import.meta.dirname, '..', '..');
const output = guide ? join(repositoryRoot, 'site', 'src', 'assets', 'screenshots') : join(repositoryRoot, 'docs', 'screenshots');
const port = Number(process.env.GCMX_SCREENSHOT_PORT ?? 9878);
const only = (process.env.GCMX_SCREENSHOT_ONLY ?? '').split(',').map((name) => name.trim()).filter((name) => name !== '');
const demo = join(root, 'tidewatch');
const conflict = join(root, 'conflict', 'tidewatch');
const origin = join(root, 'origin.git');
const bisecting = join(root, 'bisect', 'tidewatch');
const lost = join(root, 'lost', 'tidewatch');
const unhealthy = join(root, 'health', 'tidewatch');
const home = join(root, 'home');
const unpublished = join(root, 'publish', 'tidewatch');
const flow = join(root, 'flow', 'tidewatch');
// Een kopie met een origin en een upstream op een forge, voor de weergave Remotes.
const forked = join(root, 'remotes', 'tidewatch');
// De groep Harbour (Repository groups): een repository waarvan de remote niet bestaat, en een map die verdwenen is.
// Een agent-groep van drie pogingen (Best of N), voor het paneel waarin je de beste kiest.
const attempts = join(root, 'attempts', 'tidewatch');
const attemptGroups = {};
const unreachable = join(root, 'group', 'harbour-lights');
const vanished = join(root, 'group', 'old-charts');

if (!existsSync(serverBinary)) {
  console.error(`${serverBinary} bestaat niet; bouw de server eerst met \`npm run e2e:build\`.`);
  process.exit(1);
}

rmSync(root, { recursive: true, force: true, maxRetries: 5 });
mkdirSync(output, { recursive: true });
mkdirSync(root, { recursive: true });

writeFileSync(
  join(root, 'gitconfig'),
  '[user]\n\tname = Sam Visser\n\temail = sam@tidewatch.example\n[commit]\n\tgpgsign = false\n[core]\n\tautocrlf = false\n[init]\n\tdefaultBranch = main\n[merge]\n\tconflictstyle = diff3\n',
);

const baseEnv = { ...process.env, GIT_CONFIG_GLOBAL: join(root, 'gitconfig'), GIT_CONFIG_NOSYSTEM: '1' };
const people = {
  sam: ['Sam Visser', 'sam@tidewatch.example'],
  priya: ['Priya Nair', 'priya@tidewatch.example'],
  jo: ['Jo Bakker', 'jo@tidewatch.example'],
};

/** Draait git in `cwd`; `who` en `daysAgo` bepalen auteur en datum van een commit. */
function git(cwd, args, { who = 'sam', daysAgo = 0, hour = 10 } = {}) {

  const [name, email] = people[who];
  const date = new Date(Date.now() - daysAgo * 86_400_000);

  date.setHours(hour, 15, 0, 0);

  const stamp = date.toISOString();

  return execFileSync('git', args, {
    cwd,
    encoding: 'utf8',
    env: { ...baseEnv, GIT_AUTHOR_NAME: name, GIT_AUTHOR_EMAIL: email, GIT_AUTHOR_DATE: stamp, GIT_COMMITTER_NAME: name, GIT_COMMITTER_EMAIL: email, GIT_COMMITTER_DATE: stamp },
  }).trim();
}

/** Schrijft bestanden (met de mappen ervoor) in `cwd`. */
function write(cwd, files) {

  for (const [file, content] of Object.entries(files)) {
    mkdirSync(dirname(join(cwd, file)), { recursive: true });
    writeFileSync(join(cwd, file), content);
  }
}

/** Schrijft de bestanden en commit alles. */
function commit(cwd, message, files, when) {

  write(cwd, files);
  git(cwd, ['add', '--all'], when);
  git(cwd, ['commit', '--quiet', '-m', message], when);
}

const tides = (extra = '') => `import { Station } from './stations';

const HOUR = 3_600_000;

/** One harmonic constituent of the tide: amplitude in metres, phase in degrees. */
export interface Constituent {
  name: string;
  amplitude: number;
  phase: number;
  speed: number;
}

/** The water level in metres at \`time\`, summed over the harmonic constituents. */
export function waterLevel(station: Station, time: Date): number {

  const hours = time.getTime() / HOUR;
  let level = station.meanSeaLevel;

  for (const constituent of station.constituents) {
    const angle = (constituent.speed * hours - constituent.phase) * (Math.PI / 180);

    level += constituent.amplitude * Math.cos(angle);
  }

  return level;
}

/** The next high or low tide after \`from\`, to the minute. */
export function nextExtreme(station: Station, from: Date): { time: Date; level: number; kind: 'high' | 'low' } {

  let previous = waterLevel(station, from);
  let rising = waterLevel(station, new Date(from.getTime() + 60_000)) > previous;

  for (let minutes = 1; minutes < 24 * 60; minutes++) {
    const time = new Date(from.getTime() + minutes * 60_000);
    const level = waterLevel(station, time);

    if ((level > previous) !== rising) {
      return { time, level: previous, kind: rising ? 'high' : 'low' };
    }

    previous = level;
    rising = level > previous;
  }

  throw new Error('No high or low tide within a day');
}
${extra}`;

/** tides.ts met de UTC-opmerking en de oplossing voor een vlakke curve. */
const tidesFixed = () => tides('\n// All times are UTC.\n').replace('(level > previous) !== rising', '(level > previous) !== rising && level !== previous');

/** En met het afronden op centimeters. */
const tidesRounded = () => tidesFixed().replace('return level;', 'return Math.round(level * 100) / 100;');

const server = (variant = 'base') => `import { createServer } from 'node:http';

import { nextExtreme, waterLevel } from '../tides';
import { findStation } from '../stations';
${variant === 'limit' ? "import { RateLimiter } from './rate-limit';\n" : ''}
const PORT = Number(process.env.PORT ?? 3000);
${variant === 'limit' ? 'const limiter = new RateLimiter({ perMinute: 60 });\n' : ''}
/** The HTTP API: /tides/<station> returns the water level now and the next high or low tide. */
export const api = createServer((request, response) => {

  const url = new URL(request.url ?? '/', \`http://\${request.headers.host}\`);
  const [, resource, id] = url.pathname.split('/');
${variant === 'limit' ? '\n  if (!limiter.allow(request.socket.remoteAddress ?? "unknown")) {\n    response.writeHead(429, { "Retry-After": "60" });\n    response.end();\n\n    return;\n  }\n' : ''}
  if (resource !== 'tides' || id === undefined) {
    response.writeHead(404).end();

    return;
  }

  const station = findStation(id);

  if (station === undefined) {
    response.writeHead(404).end(${variant === 'first' ? '' : "JSON.stringify({ error: 'Unknown station' })"});

    return;
  }

  const now = new Date();

  response.setHeader('Content-Type', 'application/json');
  response.end(JSON.stringify({ station: station.name, level: waterLevel(station, now)${variant === 'first' || variant === 'message' ? '' : ', next: nextExtreme(station, now)'} }));
});

api.listen(PORT);
`;

const stations = (extra = '') => `import { Constituent } from './tides';

export interface Station {
  id: string;
  name: string;
  meanSeaLevel: number;
  constituents: Constituent[];
}

export const STATIONS: Station[] = [
  { id: 'scheveningen', name: 'Scheveningen', meanSeaLevel: 0.05, constituents: [{ name: 'M2', amplitude: 0.78, phase: 112, speed: 28.984 }, { name: 'S2', amplitude: 0.21, phase: 148, speed: 30 }] },
  { id: 'vlissingen', name: 'Vlissingen', meanSeaLevel: 0.02, constituents: [{ name: 'M2', amplitude: 1.74, phase: 85, speed: 28.984 }, { name: 'S2', amplitude: 0.52, phase: 120, speed: 30 }] },
  { id: 'delfzijl', name: 'Delfzijl', meanSeaLevel: 0.11, constituents: [{ name: 'M2', amplitude: 1.2, phase: 190, speed: 28.984 }, { name: 'S2', amplitude: 0.33, phase: 233, speed: 30 }] },
];

export function findStation(id: string): Station | undefined {

  return STATIONS.find((station) => station.id === id);
}
${extra}`;

const readme = (extra = '') => `# tidewatch

A tiny tide-table service. Ask for a station, get the water level and the next high or low tide.

\`\`\`
GET /tides/scheveningen
\`\`\`
${extra}`;

const cache = (ttl = 60) => `/** A small cache where every entry expires. */
export class Cache<T> {

  private readonly items = new Map<string, { value: T; expires: number }>();

  constructor(private readonly ttlSeconds = ${ttl}) {}

  get(key: string): T | undefined {

    const item = this.items.get(key);

    if (item === undefined || item.expires < Date.now()) {
      this.items.delete(key);

      return undefined;
    }

    return item.value;
  }

  set(key: string, value: T): void {

    this.items.set(key, { value, expires: Date.now() + this.ttlSeconds * 1000 });
  }
}
`;

const rateLimit = `/** Counts how often each client calls the API, and refuses above the limit. */
export class RateLimiter {

  private readonly hits = new Map<string, number[]>();

  constructor(private readonly options: { perMinute: number }) {}

  allow(client: string): boolean {

    const now = Date.now();
    const recent = (this.hits.get(client) ?? []).filter((time) => now - time < 60_000);

    if (recent.length >= this.options.perMinute) {
      return false;
    }

    this.hits.set(client, [...recent, now]);

    return true;
  }
}
`;

/** De geschiedenis van tidewatch, vijf weken lang, met feature-branches en merges. */
function buildHistory() {

  mkdirSync(demo, { recursive: true });
  git(demo, ['init', '--quiet']);

  commit(demo, 'Set up the project', { 'README.md': readme(), 'package.json': '{\n  "name": "tidewatch",\n  "version": "0.1.0",\n  "type": "module"\n}\n' }, { who: 'sam', daysAgo: 35 });
  commit(demo, 'Add the tide calculation', { 'src/tides.ts': tides(), 'src/stations.ts': stations() }, { who: 'sam', daysAgo: 33 });
  commit(demo, 'Add harmonic constituents for three Dutch stations', { 'src/stations.ts': stations('\nexport const COUNT = STATIONS.length;\n') }, { who: 'priya', daysAgo: 31 });

  git(demo, ['switch', '--quiet', '-c', 'feature/cache']);
  commit(demo, 'Add an in-memory cache', { 'src/cache.ts': cache(30) }, { who: 'priya', daysAgo: 29 });
  commit(demo, 'Let cache entries expire after a minute', { 'src/cache.ts': cache(60) }, { who: 'priya', daysAgo: 28, hour: 15 });

  git(demo, ['switch', '--quiet', 'main']);
  commit(demo, 'Add the /tides endpoint', { 'src/api/server.ts': server('first') }, { who: 'sam', daysAgo: 27 });
  git(demo, ['merge', '--quiet', '--no-ff', 'feature/cache', '-m', 'Merge branch feature/cache'], { who: 'sam', daysAgo: 26 });
  git(demo, ['tag', '-a', 'v0.1.0', '-m', 'First release'], { who: 'sam', daysAgo: 26 });

  git(demo, ['switch', '--quiet', '-c', 'fix/timezone']);
  commit(demo, 'Use UTC internally', { 'src/tides.ts': tides('\n// All times are UTC.\n') }, { who: 'jo', daysAgo: 22 });
  commit(demo, 'Convert to local time only when formatting', { 'src/format.ts': 'export function localTime(time: Date): string {\n\n  return time.toLocaleTimeString(\'nl-NL\', { hour: \'2-digit\', minute: \'2-digit\' });\n}\n' }, { who: 'jo', daysAgo: 21, hour: 16 });

  git(demo, ['switch', '--quiet', 'main']);
  commit(demo, 'Return 404 with a message for unknown stations', { 'src/api/server.ts': server('message') }, { who: 'sam', daysAgo: 20 });
  git(demo, ['merge', '--quiet', '--no-ff', 'fix/timezone', '-m', 'Merge branch fix/timezone'], { who: 'sam', daysAgo: 19 });
  commit(demo, 'Document the API', { 'README.md': readme('\nReturns `station`, `level` (metres) and `next` (the next high or low tide).\n') }, { who: 'priya', daysAgo: 14 });
  git(demo, ['tag', '-a', 'v0.2.0', '-m', 'Time zones and a cache'], { who: 'sam', daysAgo: 13 });
  git(demo, ['branch', 'release/0.2']);

  git(demo, ['switch', '--quiet', '-c', 'feature/station-search']);
  commit(demo, 'Search stations by name', { 'src/stations.ts': stations('\nexport const search = (text: string) => STATIONS.filter((s) => s.name.toLowerCase().includes(text.toLowerCase()));\n') }, { who: 'priya', daysAgo: 9 });
  git(demo, ['switch', '--quiet', 'main']);
  commit(demo, 'Show the next tide in the response', { 'src/api/server.ts': server() }, { who: 'sam', daysAgo: 8 });
  commit(demo, 'Fix the low tide detection on a flat curve', { 'src/tides.ts': tidesFixed() }, { who: 'jo', daysAgo: 6 });
}

/** Twee agents in .claude/worktrees, zoals Claude Code ze maakt. */
function buildAgents() {

  const limit = join(demo, '.claude', 'worktrees', 'rate-limit');
  const docs = join(demo, '.claude', 'worktrees', 'api-docs');

  // Zoals de app doet, anders neemt `git add --all` de mappen van de agents mee.
  appendFileSync(join(demo, '.git', 'info', 'exclude'), '/.claude/worktrees/\n');
  git(demo, ['worktree', 'add', '--quiet', '-b', 'agent/rate-limit', limit]);
  git(demo, ['worktree', 'add', '--quiet', '-b', 'agent/api-docs', docs]);

  commit(limit, 'Add a rate limiter', { 'src/api/rate-limit.ts': rateLimit }, { who: 'sam', daysAgo: 1 });
  commit(limit, 'Reject clients over the limit with a 429', { 'src/api/server.ts': server('limit') }, { who: 'sam', daysAgo: 1, hour: 14 });
  commit(docs, 'Describe the response format and the error codes', { 'README.md': readme('\n## Responses\n\n| Status | Meaning |\n|---|---|\n| 200 | The station and its tide |\n| 404 | Unknown station |\n'), 'src/api/server.ts': server().replace("'Unknown station'", "'Unknown station, try /tides/scheveningen'") }, { who: 'sam', daysAgo: 0, hour: 9 });
  write(limit, { 'src/api/rate-limit.test.ts': '// TODO\n' });
  // Claude Code locked een worktree zolang de agent erin werkt; daaraan ziet de cockpit "Running".
  git(demo, ['worktree', 'lock', limit]);
}

/** Wat er op main nog niet gecommit is, en een stash. */
function buildWork() {

  write(demo, { 'src/stations.ts': stations('\nexport const favourites = new Set<string>();\n') });
  git(demo, ['stash', 'push', '--quiet', '-m', 'WIP: station favourites']);

  git(demo, ['remote', 'add', 'origin', origin]);
  git(demo, ['push', '--quiet', '--all', 'origin']);
  git(demo, ['push', '--quiet', '--tags', 'origin']);

  for (const branch of git(demo, ['for-each-ref', '--format=%(refname:short)', 'refs/heads']).split('\n')) {
    git(demo, ['branch', '--quiet', `--set-upstream-to=origin/${branch}`, branch]);
  }

  commit(demo, 'Round water levels to centimetres', { 'src/tides.ts': tidesRounded() }, { who: 'sam', daysAgo: 1 });
  commit(demo, 'Cache the response per station', { 'src/api/server.ts': server().replace("import { findStation } from '../stations';", "import { Cache } from '../cache';\nimport { findStation } from '../stations';\n\nconst cache = new Cache<string>(60);") }, { who: 'sam', daysAgo: 0, hour: 8 });

  // Staged: the cache in the API. Not staged: the tide code, the README and a new file.
  write(demo, {
    'src/api/server.ts': server()
      .replace("import { findStation } from '../stations';", "import { Cache } from '../cache';\nimport { findStation } from '../stations';\nimport { localTime } from '../format';\n\nconst cache = new Cache<string>(60);")
      .replace('const now = new Date();', 'const now = new Date();\n  const cached = cache.get(station.id);\n\n  if (cached !== undefined) {\n    response.end(cached);\n\n    return;\n  }'),
    'src/cache.ts': cache(120),
  });
  git(demo, ['add', 'src/api/server.ts', 'src/cache.ts']);

  write(demo, {
    'src/tides.ts': tidesRounded()
      .replace('const HOUR = 3_600_000;', 'const HOUR = 3_600_000;\nconst MINUTE = 60_000;')
      .replace('new Date(from.getTime() + 60_000)', 'new Date(from.getTime() + MINUTE)')
      .replace('minutes * 60_000', 'minutes * MINUTE')
      .replace("throw new Error('No high or low tide within a day');", "throw new Error('No high or low tide within a day of ' + from.toISOString());"),
    'README.md': readme('\nReturns `station`, `level` (metres) and `next` (the next high or low tide).\n\n## Running\n\n```\nnpm start\n```\n'),
    'src/api/health.ts': 'export const health = () => ({ status: \'ok\', uptime: process.uptime() });\n',
  });
}

/** Een tweede kopie met een merge die op een conflict stukloopt, voor de merge-editor. */
function buildConflict() {

  mkdirSync(dirname(conflict), { recursive: true });
  git(dirname(conflict), ['clone', '--quiet', origin, 'tidewatch']);
  git(conflict, ['switch', '--quiet', 'main']);

  // Op main veranderde dezelfde regels anders dan de agent api-docs.
  commit(conflict, 'Say which stations exist when one is unknown', {
    'README.md': readme('\n## Errors\n\nAn unknown station gives a 404 with a JSON body.\n'),
    'src/api/server.ts': server().replace("'Unknown station'", "'No such station: ' + id"),
  }, { who: 'priya', daysAgo: 0, hour: 11 });

  try {
    git(conflict, ['merge', '--no-edit', 'origin/agent/api-docs']);
  } catch {
    // Het conflict is precies de bedoeling.
  }
}

/** Een kopie met één opdracht die drie agents probeerden: de ene met twee commits, de ander met één, de derde nog zonder. */
function buildAttempts() {

  mkdirSync(dirname(attempts), { recursive: true });
  git(dirname(attempts), ['clone', '--quiet', origin, 'tidewatch']);
  git(attempts, ['switch', '--quiet', 'main']);
  appendFileSync(join(attempts, '.git', 'info', 'exclude'), '/.claude/worktrees/\n');

  const folders = [1, 2, 3].map((n) => join(attempts, '.claude', 'worktrees', `request-logging-${n}`));

  folders.forEach((folder, index) => git(attempts, ['worktree', 'add', '--quiet', '-b', `agent/request-logging-${index + 1}`, folder, 'main']));

  const logged = server().replace("response.setHeader('Content-Type', 'application/json');", "console.log(`${request.method} ${request.url}`);\n  response.setHeader('Content-Type', 'application/json');");

  commit(folders[0], 'Log every request with its station', { 'src/api/server.ts': logged }, { who: 'sam', daysAgo: 0, hour: 9 });
  commit(folders[0], 'Log how long a request took', {
    'src/api/server.ts': logged.replace('const now = new Date();', 'const now = new Date();\n  const started = Date.now();'),
    'src/api/logger.ts': 'export function logRequest(station: string, started: number): void {\n\n  console.log(`${station} took ${Date.now() - started} ms`);\n}\n',
  }, { who: 'sam', daysAgo: 0, hour: 10 });
  commit(folders[1], 'Add request logging middleware', {
    'src/api/logging.ts': Array.from({ length: 24 }, (_unused, line) => `// logging step ${line + 1}`).join('\n') + '\nexport const logging = true;\n',
    'src/api/server.ts': logged,
  }, { who: 'sam', daysAgo: 0, hour: 9 });
  write(folders[1], { 'src/api/logging.test.ts': '// TODO\n' });

  return folders;
}

/** Maakt de kopie met pogingen en onthoudt de groep zoals de app dat in zijn instellingen doet. */
function buildAttemptsGroup() {

  const folders = buildAttempts();

  attemptGroups[process.platform === 'win32' ? attempts.toLowerCase() : attempts] = [{
    name: 'request-logging',
    task: 'Log every request with its station and how long it took.',
    created: new Date(Date.now() - 3 * 3_600_000).toISOString(),
    paths: folders,
    branches: folders.map((_folder, index) => `agent/request-logging-${index + 1}`),
  }];
}

/** Een kopie die midden in een bisect staat: een goede en een foute kant, en één antwoord gegeven. */
function buildBisect() {

  mkdirSync(dirname(bisecting), { recursive: true });
  git(dirname(bisecting), ['clone', '--quiet', origin, 'tidewatch']);
  git(bisecting, ['bisect', 'start', 'main', 'v0.1.0']);
  git(bisecting, ['bisect', 'good']);
}

/** Een kopie met twee commits die op geen branch meer staan, en ongecommit werk voor een snapshot. */
function buildLost() {

  mkdirSync(dirname(lost), { recursive: true });
  git(dirname(lost), ['clone', '--quiet', origin, 'tidewatch']);
  commit(lost, 'Add favourite stations to the API', { 'src/favourites.ts': 'export const favourites = new Set<string>();\n' }, { who: 'sam', daysAgo: 0, hour: 9 });
  commit(lost, 'Remember the favourites between restarts', { 'src/favourites.ts': 'import { readFileSync } from \'node:fs\';\n\nexport const favourites = new Set<string>(JSON.parse(readFileSync(\'favourites.json\', \'utf8\')));\n' }, { who: 'sam', daysAgo: 0, hour: 10 });
  git(lost, ['reset', '--quiet', '--hard', 'origin/main']);
  write(lost, { 'README.md': readme('\nWork in progress: the station favourites.\n'), 'src/notes.ts': '// TODO: persist the favourites\n' });
}

/**
 * Een kopie met bestanden waar git op Windows over struikelt. Ze staan alleen in de index (`update-index
 * --cacheinfo`): een pad van meer dan 260 tekens of twee namen die alleen in hoofdletters verschillen
 * kunnen niet eens op schijf staan.
 */
function buildUnhealthy() {

  mkdirSync(dirname(unhealthy), { recursive: true });
  git(dirname(unhealthy), ['clone', '--quiet', origin, 'tidewatch']);

  const blob = (
    text,
  ) => execFileSync('git', ['hash-object', '-w', '--stdin'], { cwd: unhealthy, encoding: 'utf8', input: text, env: baseEnv }).trim();
  const track = (
    path,
    text,
  ) => git(unhealthy, ['-c', 'core.protectNTFS=false', 'update-index', '--add', '--cacheinfo', `100644,${blob(text)},${path}`]);
  const folder = Array.from({ length: 4 }, (_, i) => `generated-tide-tables-for-every-station-and-every-year-part-${i + 1}`).join('/');

  track(`${folder}/scheveningen-2026.json`, '{}');
  track('docs/Readme.md', '# Readme');
  track('docs/readme.md', '# readme');
  track('docs/aux.txt', 'reserved');
  git(unhealthy, ['commit', '--quiet', '-m', 'Add generated tables and docs'], { who: 'jo', daysAgo: 0, hour: 12 });
}

/** Een repository met één commit en zonder remote, om te publiceren. */
function buildUnpublished() {

  mkdirSync(unpublished, { recursive: true });
  git(unpublished, ['init', '--quiet', '--initial-branch=main']);
  commit(unpublished, 'Start the tide tables', { 'README.md': readme(''), 'src/tides.ts': tides() }, { who: 'sam', daysAgo: 1, hour: 9 });
}

/**
 * Een kopie zoals een fork eruitziet: origin op Codeberg, upstream op GitHub. De adressen bestaan niet en er gaat niets het
 * net op (de app krijgt in de handleidingsmodus een dode HTTPS-proxy); de remote-branches zijn die van de lokale origin.
 */
function buildRemotes() {

  mkdirSync(dirname(forked), { recursive: true });
  git(dirname(forked), ['clone', '--quiet', origin, 'tidewatch']);
  git(forked, ['remote', 'set-url', 'origin', 'https://codeberg.org/sam/tidewatch.git']);
  git(forked, ['remote', 'add', 'upstream', 'https://github.com/tidewatch/tidewatch.git']);
  git(forked, ['update-ref', 'refs/remotes/upstream/main', 'refs/remotes/origin/main']);
  git(forked, ['branch', '--quiet', 'feature/next-tide']);
}

/** Een repository met main, develop en een release-branch, nog zonder git-flow-configuratie. */
function buildFlow() {

  mkdirSync(flow, { recursive: true });
  git(flow, ['init', '--quiet', '--initial-branch=main']);
  commit(flow, 'Start the tide tables', { 'README.md': readme(''), 'src/tides.ts': tides() }, { who: 'sam', daysAgo: 6, hour: 9 });
  git(flow, ['switch', '--quiet', '-c', 'develop']);
  commit(flow, 'Show the next high tide', { 'src/next.ts': 'export const next = 1;\n' }, { who: 'priya', daysAgo: 4, hour: 11 });
  git(flow, ['switch', '--quiet', '-c', 'release/1.2.0']);
  commit(flow, 'Bump the version to 1.2.0', { 'VERSION': '1.2.0\n' }, { who: 'sam', daysAgo: 1, hour: 15 });
  git(flow, ['switch', '--quiet', 'develop']);
}

/** Git flow zetten, starten en afronden: de bevestigingen die zeggen welke branches en welke tag het raakt. */
async function flowShots() {

  const page = await open(flow);

  await goTo(page, 'Branches');
  await page.locator('.row', { hasText: 'develop' }).first().locator('.row__main').click();
  await page.locator('.dossier__more').click();
  await page.getByRole('menuitem', { name: /Set up git flow/ }).click();
  await page.locator('app-gitflow-dialog').waitFor();
  await shot(page, 'gitflow-init');
  await page.getByRole('button', { name: 'Set up git flow' }).click();
  await page.locator('app-gitflow-dialog').waitFor({ state: 'detached' });

  await page.locator('.row', { hasText: 'release/1.2.0' }).first().locator('.row__main').click();
  await page.locator('.dossier__more').click();
  await page.getByRole('menuitem', { name: /Finish release/ }).waitFor();
  await shot(page, 'gitflow-menu');
  await page.getByRole('menuitem', { name: /Finish release/ }).click();
  await page.locator('app-confirm-dialog').waitFor();
  await shot(page, 'gitflow-finish');
  await page.context().close();
}

/**
 * Laat de app denken dat er een token is voor twee hosts en antwoordt zelf op Publish to…: de screenshots mogen niets naar een
 * echte forge sturen. De nummers zijn de methode-ID's uit frontend/bindings (PublishHosts, PublishOwners, PublishRepository).
 */
async function fakePublishForge(page, { pushed }) {

  const answers = {
    36504628: [
      { host: 'codeberg.org', kind: 'forgejo', supported: true, ownerName: 'organization', note: '' },
      { host: 'github.com', kind: 'github', supported: true, ownerName: 'organization', note: '' },
    ],
    1520921221: [
      { path: 'sam', group: false },
      { path: 'tidewatch', group: true },
    ],
    1339614773: {
      name: 'sam/tidewatch',
      url: 'https://codeberg.org/sam/tidewatch',
      remoteUrl: 'https://codeberg.org/sam/tidewatch.git',
      private: true,
      branch: 'main',
      created: true,
      pushed,
      pushError: pushed ? '' : 'The forge did not accept your login. Sign in again, perhaps with another account or a new token.',
    },
  };

  await page.route('**/wails/runtime', async (route) => {

    const body = JSON.parse(route.request().postData() ?? '{}');
    const answer = body.object === 0 ? answers[body.args?.methodID] : undefined;

    if (answer === undefined) {
      await route.continue();

      return;
    }

    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(answer) });
  });
}

/** Een repository waarvan de remote niet te bereiken is: Fetch van de groep Harbour mislukt hier, en gaat bij de andere door. */
function buildGroup() {

  mkdirSync(unreachable, { recursive: true });
  git(unreachable, ['init', '--quiet', '--initial-branch=main']);
  commit(unreachable, 'Chart the harbour lights', { 'lights.txt': 'Hoek van Holland: 2 flashes every 10 s' + String.fromCharCode(10) }, { who: 'priya', daysAgo: 3, hour: 11 });
  git(unreachable, ['remote', 'add', 'origin', join(root, 'group', 'no-such-remote.git')]);
}

/**
 * Across repositories met een verzonnen antwoord van de forge: de demo-repositories hebben geen forge. De nummers zijn de methode-ID's
 * uit frontend/bindings (AcrossService.Members en AcrossService.Repository).
 */
async function fakeAcross(page) {

  const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
  const request = (
    number,
    title,
    author,
    head,
    draft = false,
  ) => ({ number, url: `https://codeberg.org/sam/tidewatch/pulls/${number}`, title, author, draft, head, base: 'main', updated: ago(90) });
  const forge = (
    extra,
  ) => ({ reason: '', host: 'codeberg.org', name: 'pull request', user: 'sam', base: 'main', ci: null, review: [], mine: [], issues: [], ...extra });
  const run = (state, title) => ({ name: 'ci', title, branch: 'main', sha: 'c0ffee1234567890', event: 'push', state, url: 'https://codeberg.org/sam/tidewatch/actions/runs/7', started: ago(40) });
  const local = (extra) => ({ branch: 'main', detached: false, changes: 0, upstream: 'origin/main', ahead: 0, behind: 0, ...extra });
  const answers = new Map([
    [
      demo,
      {
        path: demo,
        name: 'tidewatch',
        problem: '',
        local: local({ branch: 'feature/next-tide', changes: 2, upstream: 'origin/feature/next-tide', ahead: 1 }),
        forge: forge({
          ci: run('failed', 'Round tide heights to centimetres'),
          review: [request(34, 'Show the next high tide on the start page', 'priya', 'feature/next-tide')],
          mine: [request(36, 'Cache station data between runs', 'sam', 'feature/cache', true)],
          issues: [{ number: 31, url: 'https://codeberg.org/sam/tidewatch/issues/31', title: 'Tide table is one hour off after the clocks change', author: 'jo', comments: 4, updated: ago(300) }],
        }),
      },
    ],
    [
      conflict,
      {
        path: conflict,
        name: 'tidewatch',
        problem: '',
        local: local({ behind: 3 }),
        forge: forge({ host: 'github.com', reason: 'rate-limited', ci: run('passed', 'Say which stations exist when one is unknown') }),
      },
    ],
    [unreachable, { path: unreachable, name: 'harbour-lights', problem: '', local: local({ upstream: '' }), forge: forge({ reason: 'no-token', user: '', base: 'main' }) }],
    [vanished, { path: vanished, name: 'old-charts', problem: 'missing', local: null, forge: forge({ host: '', name: '', user: '', base: '' }) }],
  ]);

  await page.route('**/wails/runtime', async (route) => {
    let call;

    try {
      call = JSON.parse(route.request().postData() ?? '{}').args;
    } catch {
      call = undefined;
    }

    if (call?.methodID === 1730017751) {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify([...answers.keys()]) });
    } else if (call?.methodID === 959917904) {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(answers.get(call.args?.[1])) });
    } else {
      await route.continue();
    }
  });
}

/** Een thuismap met een SSH-sleutel, zodat Settings niets uit de echte ~/.ssh toont. */
function buildHome() {

  mkdirSync(join(home, '.ssh'), { recursive: true });
  execFileSync('ssh-keygen', ['-q', '-t', 'ed25519', '-N', '', '-C', 'sam@tidewatch.example', '-f', join(home, '.ssh', 'id_ed25519')], { env: baseEnv });
}

/**
 * Een forge voor de gestapelde pull requests: de app kent de keten van de agents zelf niet in de demo, dus de lijst met
 * worktrees krijgt een ouder voor api-docs (agent/rate-limit), en het plan en de uitkomst komen uit een nagebootste forge.
 */
async function fakeStackForge(page, { plan, outcome }) {

  const answers = {
    306517841: { supported: true, name: 'pull request', host: 'codeberg.org', hasToken: true },
    2789316320: plan,
    2582863013: outcome,
  };

  await page.route('**/wails/runtime', async (route) => {

    const body = JSON.parse(route.request().postData() ?? '{}');
    const methodID = body.object === 0 ? body.args?.methodID : undefined;

    if (methodID === 2382043776) {
      try {
        const response = await route.fetch();
        const list = await response.json();

        for (const worktree of list.worktrees ?? []) {
          if (worktree.branch === 'agent/api-docs') {
            Object.assign(worktree, { parent: 'agent/rate-limit', parentName: 'rate-limit', parentPending: true });
          }
        }

        await route.fulfill({ response, json: list });
      } catch {
        // De pagina sloot terwijl de lijst nog onderweg was: er is niemand meer die antwoord wil.
      }

      return;
    }

    if (answers[methodID] === undefined) {
      await route.continue();

      return;
    }

    await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(answers[methodID]) });
  });

  // De pagina vroeg de lijst en de steun van de forge al voordat de route er was: opnieuw laden.
  await page.reload();
}

const stackWhere = 'codeberg.org/sam/tidewatch';

/** Het plan voor rate-limit en api-docs, onderaan begonnen. */
function stackPlan(steps) {

  return {
    supported: true,
    hasToken: true,
    name: 'pull request',
    where: stackWhere,
    main: 'main',
    mode: 'Ordinary pull requests, each with its parent branch as its base. GitHub\'s own stacked pull requests are not used: there is no API for them that this app can rely on, so every forge gets the same.',
    steps,
    blockers: [],
    key: 'demo',
  };
}

/** Open de dialoog Open stacked pull requests voor api-docs. */
async function openStackDialog(page) {

  await page.getByRole('link', { name: 'Worktrees' }).click();
  await page.locator('.worktree__name', { hasText: 'api-docs' }).click();
  await page.locator('app-worktree-details button[aria-label="More actions"]').click();
  await page.getByRole('menuitem', { name: /Open stacked pull requests/ }).click();
  await page.locator('app-stack-dialog').waitFor();
}

/** Een repository met de keten rate-limit en api-docs, en wat de app daarmee doet op de forge. */
async function stackShots() {

  const create = [
    { branch: 'agent/rate-limit', base: 'main', currentBase: '', action: 'create', title: 'Reject clients over the limit with a 429', number: 0, url: '', note: '' },
    { branch: 'agent/api-docs', base: 'agent/rate-limit', currentBase: '', action: 'create', title: 'Describe the response format and the error codes', number: 0, url: '', note: '' },
  ];
  const done = [
    { branch: 'agent/rate-limit', action: 'create', status: 'done', number: 41, url: '', base: 'main', detail: '' },
    { branch: 'agent/api-docs', action: 'create', status: 'done', number: 42, url: '', base: 'agent/rate-limit', detail: '' },
  ];

  let page = await open(demo);
  await fakeStackForge(page, { plan: stackPlan(create), outcome: { name: 'pull request', where: stackWhere, steps: done, failed: false, message: '', warnings: [] } });
  await openStackDialog(page);
  await shot(page, 'stack-confirm');
  await page.getByRole('button', { name: 'Create 2 pull requests' }).click();
  await page.getByText('The stack is open on').waitFor();
  await shot(page, 'stack-done');
  await page.context().close();

  const failed = {
    name: 'pull request',
    where: stackWhere,
    steps: [
      { ...done[0] },
      { branch: 'agent/api-docs', action: 'create', status: 'failed', number: 0, url: '', base: 'agent/rate-limit', detail: 'The forge says: Base branch does not exist' },
    ],
    failed: true,
    message: `Already on ${stackWhere} and still open: agent/rate-limit (#41). Stopped at agent/api-docs. The app removes nothing: fix the reason and open the stack again, or close the pull requests on the forge.`,
    warnings: [],
  };

  page = await open(demo);
  await fakeStackForge(page, { plan: stackPlan(create), outcome: failed });
  await openStackDialog(page);
  await page.getByRole('button', { name: 'Create 2 pull requests' }).click();
  await page.getByText('Stopped at agent/api-docs').first().waitFor();
  await shot(page, 'stack-failed');
  await page.context().close();

  const landed = [
    { branch: 'agent/rate-limit', base: 'main', currentBase: 'main', action: 'landed', title: 'Reject clients over the limit with a 429', number: 41, url: '', note: 'Already merged.' },
    { branch: 'agent/api-docs', base: 'main', currentBase: 'agent/rate-limit', action: 'retarget', title: 'Describe the response format and the error codes', number: 42, url: '', note: '' },
  ];

  page = await open(demo);
  await fakeStackForge(page, { plan: stackPlan(landed), outcome: failed });
  await openStackDialog(page);
  await shot(page, 'stack-landed');
  await page.context().close();
}

buildHistory();
buildAgents();
mkdirSync(origin, { recursive: true });
git(origin, ['init', '--quiet', '--bare']);
buildWork();

buildConflict();

if (guide) {
  buildBisect();
  buildLost();
  buildAttemptsGroup();
  buildUnhealthy();
  buildHome();
  buildGroup();
  buildUnpublished();
  buildFlow();
  buildRemotes();
}

// Geen verkeer naar de verzonnen adressen van de fork, ook niet door automatisch fetchen.
const offline = guide ? { HTTPS_PROXY: 'http://127.0.0.1:9' } : {};

const env = { ...baseEnv, GIT_CLIENT_MX_SETTINGS: join(root, 'settings.json'), WAILS_SERVER_PORT: String(port), ...(guide ? { HOME: home, USERPROFILE: home } : {}), ...offline };

writeFileSync(
  join(root, 'settings.json'),
  JSON.stringify(
    {
      recent: [{ path: demo, name: 'tidewatch', openedAt: new Date().toISOString() }],
      ...(guide ? { agentGroups: attemptGroups } : {}),
      ...(guide ? { repositoryGroups: [{ name: 'Harbour', paths: [demo, conflict, unreachable, vanished] }, { name: 'Coast', paths: [] }] } : {}),
    },
    null,
    2,
  ),
);

const app = spawn(serverBinary, [], { env, stdio: 'ignore' });
const browser = await chromium.launch({ channel: process.env.GCMX_E2E_CHANNEL ?? (process.platform === 'win32' ? 'msedge' : undefined) });

/** Opent `repository` in een nieuwe pagina, zoals de app de tabs na een herstart terugzet. */
async function open(repository, { theme = 'light', width = 1400, height = 860 } = {}) {

  const context = await browser.newContext({ viewport: { width, height }, locale: 'en-US', colorScheme: theme });
  const page = await context.newPage();
  const url = `http://localhost:${port}/`;

  for (let attempt = 0; ; attempt++) {
    try {
      await page.goto(url);
      break;
    } catch (error) {
      if (attempt > 40) {
        throw error;
      }

      await sleep(500);
    }
  }

  await page.evaluate(([path, value]) => {
    globalThis.localStorage.setItem('open-repositories', JSON.stringify({ roots: [path], active: path }));
    globalThis.localStorage.setItem('theme', value);
  }, [repository, theme]);
  await page.reload();
  await page.getByRole('navigation', { name: 'Views' }).waitFor();

  // De demo staat op Windows met CRLF; de melding over regeleinden komt kort na het openen rechtsonder en valt over knoppen.
  // Hier wegklikken: later, met een menu open, sluit dat ook het menu.
  await closeHealthToast(page);

  // Komt hij toch nog, dan klikt Playwright hem weg zodra hij een actie in de weg zit; shot() haalt hem van het plaatje.
  await page.addLocatorHandler(healthToast(page), async (toast) => {
    // Sluit het script de pagina terwijl de handler loopt, dan valt er niets meer weg te klikken.
    await closeToast(toast).catch((error) => {
      if (!page.isClosed()) {
        throw error;
      }
    });
  });

  return page;
}

/** Wacht even op de melding van Repository health en legt hem weg als hij komt. */
async function closeHealthToast(page) {

  if (await healthToast(page).waitFor({ timeout: 10_000 }).then(() => true, () => false)) {
    await closeToast(healthToast(page));
  }
}

/** De melding van Repository health rechtsonder. */
function healthToast(page) {

  return page.locator('app-toast-item', { hasText: 'Repository health found something to look at' });
}

/**
 * Het kruisje legt de melding weg; Repository health vergeet hem dan voor deze repository. Een gewone klik zou zelf de
 * handler van open() wekken, die de melding al weghaalt, waarna de klik vergeefs op het kruisje wacht.
 */
async function closeToast(toast) {

  await toast.locator('.toast__close').dispatchEvent('click');
  await toast.waitFor({ state: 'detached' });
}

/** Het startscherm: een pagina zonder open repository, met de lijst van recente repositories. */
async function openStart({ width = 1400, height = 860 } = {}) {

  const context = await browser.newContext({ viewport: { width, height }, locale: 'en-US', colorScheme: 'light' });
  const page = await context.newPage();
  const url = `http://localhost:${port}/`;

  for (let attempt = 0; ; attempt++) {
    try {
      await page.goto(url);
      break;
    } catch (error) {
      if (attempt > 40) {
        throw error;
      }

      await sleep(500);
    }
  }

  await page.getByRole('button', { name: /^Open folder/ }).waitFor();

  return page;
}

/** Wacht tot de weergave klaar is met laden en neemt de screenshot. */
async function shot(page, name, clip) {

  if (only.length > 0 && !only.includes(name)) {
    return;
  }

  // Een diff of paneel dat nog laadt hoort niet op een plaatje: wacht tot geen "Loading…" meer zichtbaar is. Blijft er een staan,
  // dan faalt het schot hier in plaats van een halve pagina vast te leggen.
  // Alleen een zichtbare: de eerste in de DOM kan al verborgen zijn terwijl een andere nog laadt. Een diff begint soms pas
  // na een korte pauze te laden; daarom na de rust nog eens kijken, tot er niets meer laadt.
  const loading = page.getByText(/^Loading/).filter({ visible: true });
  const until = Date.now() + 15_000;

  do {
    await loading.first().waitFor({ state: 'hidden', timeout: Math.max(until - Date.now(), 1) });
    await page.waitForTimeout(700);
  } while (await loading.count() > 0);

  for (const toast of await healthToast(page).all()) {
    await closeToast(toast);
  }

  const image = await page.screenshot({ clip: clip === undefined ? undefined : await clip() });

  await writeLocked(join(output, `${name}.png`), image);
  console.log(`${guide ? 'site/src/assets/screenshots' : 'docs/screenshots'}/${name}.png`);
}

/**
 * Schrijft een bestand en probeert het even opnieuw als Windows het vasthoudt: een virusscanner of de indexer opent een
 * net geschreven plaatje soms een moment, en dan geeft openen UNKNOWN, EBUSY of EPERM.
 */
async function writeLocked(path, data) {

  for (let attempt = 1; ; attempt++) {
    try {
      writeFileSync(path, data);

      return;
    } catch (error) {
      if (attempt >= 10 || !['UNKNOWN', 'EBUSY', 'EPERM'].includes(error.code)) {
        throw error;
      }

      await sleep(300);
    }
  }
}

/** Een weergave die geen vaste tab is, opent uit het menu van Look up; een geopende tab klik je direct. */
async function goTo(page, label) {

  const views = page.getByRole('navigation', { name: 'Views' });
  const tab = views.getByRole('link', { name: label });

  if (await tab.count() > 0) {

    await tab.first().click();
    return;
  }

  await views.getByRole('button', { name: 'Look up' }).click();
  await page.getByRole('menuitem', { name: new RegExp(`^${label}`) }).click();
}

/** De rij van een commit in History, aan de hand van zijn onderwerp. */
function commitRow(page, subject) {

  return page.locator('.commit', { hasText: subject }).first();
}

/** De screenshots voor de handleiding: dezelfde demo, maar gericht op één functie per plaatje. */
async function guideShots() {

  // Het startscherm, met de lijst van recente repositories.
  let page = await openStart();

  await shot(page, 'start-screen');
  await page.getByRole('button', { name: 'Repository groups…' }).click();
  await page.locator('.group').first().waitFor();
  await shot(page, 'groups');

  // Fetch all: de repository zonder bereikbare remote mislukt, de rest gaat door; de map die verdwenen is wordt overgeslagen.
  await page.getByRole('button', { name: 'Fetch all' }).first().click();
  await page.locator('.fetch', { hasText: 'Fetch finished' }).waitFor();
  await shot(page, 'groups-fetch');

  // Across repositories: de CI van main, wat op jou wacht en de stand van elke repository, per host met een eigen "jij".
  await fakeAcross(page);
  await page.getByRole('button', { name: 'Across repositories' }).first().click();
  await page.locator('.repo').nth(3).waitFor();
  await page.locator('.repo__loading').first().waitFor({ state: 'detached' });
  await shot(page, 'across');
  await page.context().close();

  // De gewone weergaven.
  page = await open(demo);
  await page.getByRole('link', { name: 'Changes' }).click();
  await page.locator('[data-path="src/tides.ts"]').first().click();
  // Wacht op de gekleurde diff van tides.ts: anders staat er nog de diff van het vorige bestand.
  await page.locator('app-diff-viewer .tok-keyword').first().waitFor();
  await shot(page, 'changes');

  // De kleur van code in de diff, in het donkere thema (het lichte staat al in 'changes').
  const dark = await open(demo, { theme: 'dark' });

  await dark.getByRole('link', { name: 'Changes' }).click();
  await dark.locator('[data-path="src/tides.ts"]').first().click();
  await dark.locator('app-diff-viewer .tok-keyword').first().waitFor();
  await shot(dark,'diff-colors-dark');
  await dark.context().close();

  await page.keyboard.press('Control+k');
  await shot(page, 'command-palette');
  await page.keyboard.press('Escape');

  await goTo(page, 'Branches');
  await shot(page, 'branches');

  await goTo(page, 'Parked work');
  await shot(page, 'stashes');

  // History met een merge-commit geselecteerd: de open stip en de opmerking over de eerste ouder.
  await page.getByRole('link', { name: 'History' }).click();
  await commitRow(page, 'Merge branch fix/timezone').click();
  await page.getByText(/^Loading/).first().waitFor({ state: 'detached' });
  await shot(page, 'history');

  // Bisect starten: het menu van een commit.
  await commitRow(page, 'Fix the low tide detection').click({ button: 'right' });
  await page.getByRole('menuitem', { name: /Mark as bad \(start bisect\)/ }).waitFor();
  await page.getByText(/^Loading/).waitFor({ state: 'detached' });
  await shot(page, 'history-menu');
  await page.keyboard.press('Escape');

  // Een branch in de graph: het menu met Hide, Show only this en Pin to the left, en daarna de chip met Show all.
  await commitRow(page, 'Search stations by name').locator('[data-ref="feature/station-search"]').click({ button: 'right' });
  await page.getByRole('menuitem', { name: /Pin to the left/ }).waitFor();
  await shot(page, 'history-branch-menu');
  await page.getByRole('menuitem', { name: /^Hide/ }).click();
  await page.getByRole('button', { name: 'Show all' }).waitFor();
  await page.getByText(/^Loading/).first().waitFor({ state: 'detached' });
  await shot(page, 'history-hidden-branch');
  await page.getByRole('button', { name: 'Show all' }).click();
  await page.getByRole('button', { name: 'Show all' }).waitFor({ state: 'detached' });
  await commitRow(page, 'Merge branch fix/timezone').waitFor();

  // Een branch op een branch slepen: het menu na het loslaten (er gebeurt nog niets).
  const dragFrom = (await page.locator('app-commit-list [data-ref="feature/station-search"]').first().boundingBox());
  const dragTo = (await page.locator('app-commit-list [data-ref="main"]').first().boundingBox());

  await page.mouse.move(dragFrom.x + dragFrom.width / 2, dragFrom.y + dragFrom.height / 2);
  await page.mouse.down();
  await page.mouse.move(dragFrom.x + 20, dragFrom.y + 30, { steps: 4 });
  await page.mouse.move(dragTo.x + dragTo.width / 2, dragTo.y + dragTo.height / 2, { steps: 8 });
  await shot(page, 'history-drag');
  await page.mouse.up();
  await page.locator('app-graph-drop-menu').waitFor();
  await shot(page, 'history-drag-menu');
  await page.keyboard.press('Escape');
  await page.locator('app-graph-drop-menu').waitFor({ state: 'detached' });

  // Interactive rebase: de tweede commit samenvoegen met de eerste.
  await commitRow(page, 'Fix the low tide detection').click({ button: 'right' });
  await page.getByRole('menuitem', { name: /Interactive rebase from here/ }).click();
  await page.locator('.rebase').waitFor();
  await page.locator('.rebase__action').nth(1).selectOption({ label: 'Squash into above' });
  await shot(page, 'rebase-editor');
  await page.keyboard.press('Escape');
  await page.locator('.rebase').waitFor({ state: 'detached' });

  // Reset: soft, mixed of hard, met uitleg wat je verliest.
  await commitRow(page, 'Show the next tide in the response').click({ button: 'right' });
  await page.getByRole('menuitem', { name: /Reset main to this commit/ }).click();
  await page.locator('.reset').waitFor();
  await shot(page, 'reset-dialog');
  await page.keyboard.press('Escape');
  await page.locator('.reset').waitFor({ state: 'detached' });

  // Blame, en de geschiedenis van een paar regels: het bestandsmenu in de details van een commit.
  await commitRow(page, 'Fix the low tide detection').click();
  await page.locator('app-commit-details [data-path="src/tides.ts"]').first().click({ button: 'right' });
  await page.getByRole('menuitem', { name: /^Blame/ }).click();
  await page.locator('.row').first().waitFor();
  // Het bestand is 49 regels (980 px): een hoger venster toont het hele bestand, met elke groep van een commit en zijn auteur.
  await page.setViewportSize({ width: 1400, height: 1180 });
  await page.locator('.row[data-line="49"]').waitFor();
  await shot(page, 'blame');
  await page.setViewportSize({ width: 1400, height: 860 });

  await page.locator('.row__number[data-number="38"]').click();
  await page.locator('.row__number[data-number="40"]').click({ modifiers: ['Shift'] });
  await page.locator('.row[data-line="39"]').click({ button: 'right' });
  await page.getByRole('menuitem', { name: /History of these lines/ }).click();
  await page.locator('app-line-history-panel').waitFor();
  await shot(page, 'line-history');

  // Compare: wat een feature-branch heeft sinds hij van main afsplitste.
  await page.getByRole('link', { name: 'History' }).click();
  await commitRow(page, 'Search stations by name').click({ button: 'right' });
  await page.getByRole('menuitem', { name: /Compare with/ }).first().click();
  await page.waitForURL(/\/compare/);
  await page.waitForTimeout(1500);
  await shot(page, 'compare');

  // Search in files: zoeken terwijl je typt; rechts een treffer in de code in zijn bestand, met wie die regel schreef.
  await goTo(page, 'Search');
  await page.getByRole('textbox', { name: 'Search in files' }).fill('station');
  await page.locator('.match', { hasText: 'export function waterLevel' }).first().click();
  await page.locator('.code__line--current', { hasText: 'export function waterLevel' }).waitFor();
  await page.locator('.preview__who-text', { hasText: 'last changed by' }).waitFor();
  await shot(page, 'search');

  // De agent-cockpit en de dialoog voor een nieuwe agent.
  await page.getByRole('link', { name: 'Worktrees' }).click();
  await page.locator('.worktree__name', { hasText: 'rate-limit' }).click();
  await page.getByText(/^Loading/).first().waitFor({ state: 'detached' });
  // Het ongecommitte testbestand staat vanzelf open; het plaatje toont de code zelf.
  await page.getByRole('list', { name: 'Committed changes' }).getByRole('button', { name: 'src/api/rate-limit.ts' }).click();
  await page.getByText('export class RateLimiter').first().waitFor();

  await shot(page, 'cockpit');

  await page.getByRole('button', { name: 'New agent…' }).click();
  await page.getByLabel('Branch').fill('request-logging');
  await page.getByPlaceholder(/What should Claude Code do/).fill('Log every request with its station and how long it took.');
  await shot(page, 'new-agent');
  await page.keyboard.press('Escape');

  // Een taak voor later, met het moment waarop de scheduler hem mag starten.
  await page.getByRole('button', { name: 'Queue task…' }).click();
  await page.getByLabel('Title').fill('Add request logging');
  await page.getByLabel('Task', { exact: true }).fill('Log every request with its station and how long it took.');
  await page.getByLabel('When').selectOption('window');
  await shot(page, 'queue-task');
  await page.keyboard.press('Escape');

  // Het overzicht van de scheduler (verzonnen: de servermodus heeft er geen).
  await fakeScheduler(page, demo);

  // Het testcommando van de merge-wachtrij, met de keuze voor WSL (alleen de desktop-app op Windows heeft
  // WSL; de servermodus niet, dus die twee antwoorden zijn verzonnen).
  await fakeWsl(page);

  // Zolang het (nagemaakte) antwoord van MergeQueue.List er niet is, geldt WSL als niet ondersteund en heeft de
  // dialog hieronder geen vinkje Run in WSL. Wachten tot dat antwoord er is, geeft geen wisselende uitslag.
  const queueLoaded = page.waitForResponse((response) => response.request().postData()?.includes('1340236541') === true);

  await page.reload();
  await page.getByRole('link', { name: 'Worktrees' }).click();
  await page.getByText(/^Loading/).first().waitFor({ state: 'detached' });
  await queueLoaded;
  await page.waitForTimeout(500);

  // Het herladen brengt de melding over regeleinden terug. Wegklikken terwijl het menu hieronder open is, sluit dat menu.
  await closeHealthToast(page);

  await page.locator('button[title^="What the merge queue checks"]').click();
  await shot(page, 'wsl-checks-menu');
  await page.getByRole('menuitem', { name: /^Tests/ }).click();
  await page.getByRole('dialog').getByLabel('Command', { exact: true }).fill('go test ./...');
  await page.locator('.dialog__option', { hasText: 'Run in WSL' }).getByRole('checkbox').check();
  await page.locator('#prompt-select').selectOption('Ubuntu-24.04');
  await shot(page, 'wsl-test-dialog');
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: /^Scheduled/ }).click();
  await page.getByText('Fix newly failing tests').first().waitFor();

  await shot(page, 'scheduled');
  await page.context().close();

  // Eén opdracht, drie pogingen: het paneel waarin je de beste kiest.
  page = await open(attempts, { height: 1000 });
  await page.getByRole('link', { name: 'Worktrees' }).click();
  await page.locator('.pick', { hasText: 'request-logging' }).first().click();
  await page.getByRole('heading', { name: 'Your move: keep the best attempt' }).waitFor();
  await page.getByRole('table', { name: 'Attempts side by side' }).waitFor();
  await shot(page, 'attempts');
  await page.context().close();

  // Een merge die op een conflict stukloopt: de merge-editor.
  page = await open(conflict);
  await page.getByRole('link', { name: 'Changes' }).click();
  await page.locator('.cm-merge-card').first().waitFor();
  await shot(page, 'merge-editor');
  await page.context().close();

  // Midden in een bisect.
  page = await open(bisecting);
  await page.getByRole('link', { name: 'History' }).click();
  await page.locator('.bisect').waitFor();
  await shot(page, 'bisect-bar');
  await page.context().close();

  // Lost & found: de commits die op geen branch meer staan, en de snapshots.
  page = await open(lost);
  await goTo(page, 'Lost & found');
  await page.getByRole('button', { name: /Remember the favourites/ }).first().click();
  await page.getByText('Restore as branch…').first().waitFor();
  await shot(page, 'lost-found');

  await page.getByRole('tab', { name: /Saved work/ }).click();
  await page.getByRole('button', { name: 'Take snapshot' }).click();
  await page.locator('.snapshot').first().waitFor();
  await page.getByRole('button', { name: 'Close' }).click();
  await page.locator('.snapshot').first().click();
  await page.getByText('README.md').first().waitFor();
  await shot(page, 'snapshots');
  await page.context().close();

  // Repository health, op een kopie met bestanden waar Windows over struikelt.
  page = await open(unhealthy);
  await page.keyboard.press('Control+k');
  await page.keyboard.type('Repository health');
  await page.keyboard.press('Enter');
  await page.getByText('Long paths').first().waitFor();
  await shot(page, 'health');
  await page.context().close();

  // De grenzen van de scheduler staan op het tabblad General.
  page = await open(demo);
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByLabel('Agents at the same time').waitFor();
  await page.getByRole('heading', { name: 'Scheduled runs' }).evaluate((element) => element.scrollIntoView({ block: 'start' }));
  await shot(page, 'settings-scheduled');
  await page.context().close();

  // Commits ondertekenen: het plan, voor er iets geschreven is.
  page = await open(demo);
  await page.getByRole('link', { name: 'Settings' }).click();
  await page.getByRole('tab', { name: 'Credentials' }).click();
  await page.getByRole('button', { name: 'Turn on signing…' }).click();
  await page.getByRole('button', { name: 'Apply' }).scrollIntoViewIfNeeded();
  await shot(page, 'signing-settings');

  // De MCP-instelling: het eindpunt aanzetten en de knoppen om een client te koppelen.
  await page.getByRole('tab', { name: 'MCP endpoint' }).click();
  await page.getByRole('switch', { name: 'Enable endpoint' }).check();
  // Een eigen poort: de standaardpoort is bezet als de echte app op deze computer draait.
  // Het formulier ververst zichzelf als het opstarten op de standaardpoort mislukt en wist dan wat er al stond: vul in tot Save aan staat.
  const portField = page.getByRole('textbox', { name: 'Port', exact: true });
  const saveEndpoint = page.locator('.endpoint').getByRole('button', { name: 'Save' });

  for (let attempt = 0; attempt < 10 && await saveEndpoint.isDisabled(); attempt++) {
    await portField.fill('39777');
    await page.waitForTimeout(500);
  }

  await saveEndpoint.click();
  await page.locator('.endpoint__detail', { hasText: '39777' }).waitFor();
  // In servermodus staat hier "cannot be copied to the clipboard"; in de echte app staan er kaarten met knoppen.
  await page.evaluate(() => globalThis.document.querySelector('[aria-labelledby="clients-title"]')?.remove());
  await shot(page, 'settings-mcp');

  // De sneltoetsen: een toets die een ander commando al heeft, met de vraag wat er moet gebeuren.
  await page.getByRole('tab', { name: 'Keyboard shortcuts' }).click();

  const shortcutRow = page.locator('.shortcuts__row', { hasText: 'Go to History' });

  await shortcutRow.getByRole('button', { name: /^Change/ }).click();
  await shortcutRow.getByRole('button', { name: /^Press/ }).press('Control+1');
  await shortcutRow.getByText(/already runs/).waitFor();
  await shortcutRow.evaluate((element) => element.scrollIntoView({ block: 'center' }));
  await shot(page, 'shortcut-settings');
  await page.context().close();

  await repositoryShots();
  await dossierShots();
}

/**
 * De tab Repository. De demo heeft geen forge, dus het antwoord van de forge wordt hier verzonnen: de aanroep
 * RepositoryActivity (methode 2341415131) krijgt vaste runs, pull requests en issues. Daarna Remotes, op de fork.
 */
async function repositoryShots() {

  let page = await open(demo);
  await fakeForge(page);
  await page.evaluate((path) => {
    // Een push van een paar minuten terug waarvan de run nog loopt: de balk bovenin volgt hem.
    globalThis.localStorage.setItem('git-client-mx.followed-push', JSON.stringify({ root: path, sha: 'c0ffee1234567890', at: Date.now() - 60_000 }));
  }, demo);
  await page.reload();
  await page.getByRole('navigation', { name: 'Views' }).waitFor();
  await goTo(page, 'Repository');
  await page.getByText('Add the Scheveningen station').first().waitFor();
  // De zin onder de naam heeft de hoofdbranch uit de branches nodig, die iets later binnen zijn.
  await page.getByText('CI is running on main').waitFor();
  await shot(page, 'repository-tab');

  // Een mislukte run: wat er rechts staat als je een commit onder Runs by commit kiest.
  await page.locator('.row', { hasText: 'Fix the harmonic offset for Den Helder' }).click();
  await page.getByRole('button', { name: 'Open the failed log' }).waitFor();
  await shot(page, 'repository-run');

  // Een pull request van een lokale branch, uit de tab. De demo staat op main; feature/station-search is de keuze.
  await page.getByRole('button', { name: 'New pull request…' }).click();
  await page.locator('#pr-branch').selectOption('feature/station-search');
  await page.locator('#pr-title').click();
  await shot(page, 'repository-pull-request');
  await page.context().close();

  page = await open(forked);
  await goTo(page, 'Repository');
  await page.getByRole('radio', { name: /^Remotes/ }).click();
  await page.getByRole('heading', { name: 'Branches that track it' }).waitFor();
  await shot(page, 'repository-remotes');
  await page.context().close();
}

/**
 * Geeft agents een melding zoals report_status die zou sturen. De meldingen leven alleen in het geheugen van de app, dus
 * komen ze hier in het antwoord van de lijst met worktrees (methode 2382043776).
 */
async function fakeAgentStatuses(page) {

  const at = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
  const statuses = {
    'agent/rate-limit': {
      state: 'waiting',
      message: 'The limiter keeps its counters in memory, so every instance of the API counts for itself. Is that enough?',
      options: ['Yes, we run one instance', 'No, keep the counters in a shared store'],
      plan: ['Add a rate limiter', 'Reject clients over the limit', 'Decide where the counters live', 'Add tests'],
      step: 3,
      checks: [],
      at: at(6),
    },
    'agent/station-names': {
      state: 'working',
      message: 'Matching station names without accents',
      options: [],
      plan: ['Read how stations are searched', 'Normalise the names', 'Add tests', 'Update the README'],
      step: 2,
      checks: [],
      at: at(2),
    },
    'agent/issue-28': {
      state: 'working',
      message: 'Adding the constituents for Vlissingen',
      options: [],
      plan: ['Read how a station is defined', 'Add the constituents for Vlissingen', 'Add tests', 'Update the README'],
      step: 2,
      checks: [],
      at: at(4),
    },
  };

  await page.route('**/wails/runtime', async (route) => {

    const body = JSON.parse(route.request().postData() ?? '{}');

    if (body.object !== 0 || body.args?.methodID !== 2382043776) {
      await route.fallback();

      return;
    }

    try {
      const response = await route.fetch();
      const list = await response.json();

      for (const worktree of list.worktrees ?? []) {
        if (statuses[worktree.branch] !== undefined) {
          worktree.status = statuses[worktree.branch];
        }
      }

      await route.fulfill({ response, json: list });
    } catch {
      // De pagina sloot terwijl de lijst nog onderweg was.
    }
  });

  // De pagina vroeg de lijst al voordat de route er was: opnieuw laden.
  await page.reload();
  await page.getByRole('navigation', { name: 'Views' }).waitFor();

  // De melding over regeleinden komt na het herladen terug.
  const dismiss = page.locator('app-health-notice').getByRole('button', { name: 'Dismiss' });

  if (await dismiss.first().waitFor({ timeout: 10_000 }).then(() => true, () => false)) {

    await dismiss.first().click();
  }
}

/** Opent Dossiers en daarin de rij met `title`. */
async function openDossier(page, title) {

  await page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: /^Dossiers/ }).click();
  await page.locator('.turn', { hasText: title }).first().click();
  await page.locator('app-dossier-layout').waitFor();
  await page.getByText(/^Loading/).first().waitFor({ state: 'detached' });
}

/** De dossiers: de lijst, en van elke soort er een. */
async function dossierShots() {

  // Een derde agent die aan het werk is; pas hier, zodat de eerdere plaatjes er twee houden.
  const names = join(demo, '.claude', 'worktrees', 'station-names');

  if (!existsSync(names)) {
    git(demo, ['worktree', 'add', '--quiet', '-b', 'agent/station-names', names, 'main']);
    write(names, { 'src/names.ts': 'export const plain = (name: string) => name.normalize("NFD");\n' });
    git(demo, ['worktree', 'lock', names]);
  }

  // Een agent op issue 28: de lijst Open issues zegt in die rij hoe ver hij is.
  const vlissingen = join(demo, '.claude', 'worktrees', 'issue-28');

  if (!existsSync(vlissingen)) {
    git(demo, ['worktree', 'add', '--quiet', '-b', 'agent/issue-28', vlissingen, 'main']);
    write(vlissingen, { 'src/vlissingen.ts': 'export const vlissingen = { name: "Vlissingen", constituents: [] };\n' });
    git(demo, ['worktree', 'lock', vlissingen]);
  }

  let page = await open(demo, { height: 1100 });
  await fakeAgentStatuses(page);
  // De demo heeft geen forge: Open issues en Open pull requests krijgen het verzonnen antwoord van de tab Repository.
  await fakeForge(page);
  // De pagina vroeg de forge al voordat de route er was: opnieuw laden.
  await page.reload();
  await page.getByRole('navigation', { name: 'Views' }).waitFor();
  await page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: /^Dossiers/ }).click();
  await page.locator('.turn', { hasText: 'needs an answer' }).waitFor();
  await page.locator('.agent__plan').first().waitFor();
  await page.locator('.graph__day').first().waitFor();

  const issues = page.locator('app-dossier-issues section');
  const requests = page.locator('app-dossier-requests section');

  await issues.getByRole('radio', { name: /^Assigned to me/ }).waitFor();
  await issues.getByText(/^Agent · step 2 of 4/).waitFor();
  await requests.getByRole('radio', { name: /^Awaiting my review/ }).waitFor();

  // Het bovenste plaatje houdt op in de ruimte boven Open issues, zodat er geen halve kaart onder in beeld staat.
  const bar = await page.locator('.statusbar').boundingBox();
  const first = await issues.boundingBox();

  await page.setViewportSize({ width: 1400, height: Math.round(first.y - 8 + bar.height) });
  await shot(page, 'dossiers');

  // De twee lijsten van de forge, onder het vak en de activiteit: alleen die twee kaarten. Het venster is zo hoog dat de hele
  // pagina erin past: een uitsnede buiten het venster plakt Playwright uit stukken aan elkaar, met de statusbalk erdoor.
  await page.setViewportSize({ width: 1400, height: 1900 });
  await shot(page, 'dossiers-forge', async () => {
    const top = await issues.boundingBox();
    const bottom = await requests.boundingBox();
    // Minder dan de ruimte tussen twee kaarten: anders staat de schaduw van de kaart erboven in beeld.
    const margin = 10;

    return { x: top.x - margin, y: top.y - margin, width: top.width + 2 * margin, height: bottom.y + bottom.height - top.y + 2 * margin };
  });
  await page.setViewportSize({ width: 1400, height: 860 });

  await openDossier(page, 'Review api-docs');
  await page.locator('app-diff-viewer').first().waitFor();
  await shot(page, 'dossier-review');

  await openDossier(page, 'rate-limit needs an answer');
  await page.getByRole('radio').first().check();
  // De commits komen uit het merge-dossier, dat na de vraag zelf laadt.
  await page.locator('.order__commit').first().waitFor();
  await shot(page, 'dossier-question');

  // Hoger: de lijst met bestanden en het commitbericht staan onder elkaar.
  await page.setViewportSize({ width: 1400, height: 1000 });
  await openDossier(page, 'Your work on main');
  await page.locator('app-dossier-layout [data-path="src/tides.ts"]').first().click();
  await page.locator('app-diff-viewer .tok-keyword').first().waitFor();
  await shot(page, 'dossier-work');
  await page.context().close();

  page = await open(conflict);
  await openDossier(page, 'Merging');
  await page.locator('.cm-merge-card').first().waitFor();
  await shot(page, 'dossier-conflict');
  await page.context().close();

  // Get something back: een snapshot van het ongecommitte werk, naast de verloren commits.
  page = await open(lost);
  await goTo(page, 'Lost & found');
  await page.getByRole('tab', { name: /Saved work/ }).click();
  await page.getByRole('button', { name: 'Take snapshot' }).click();
  await page.locator('.snapshot').first().waitFor();
  await page.getByRole('button', { name: 'Close' }).click();
  await page.getByRole('navigation', { name: 'Views' }).getByRole('link', { name: /^Dossiers/ }).click();
  await page.getByRole('link', { name: /Get something back/ }).click();
  await page.locator('.moment', { hasText: /snapshot|Saved/i }).first().click();
  await page.locator('.files__tab').first().click();
  await page.locator('app-diff-viewer').first().waitFor();
  await shot(page, 'dossier-restore');
  await page.context().close();
}

/**
 * Laat het overzicht Scheduled zien wat de scheduler deed: de servermodus heeft er geen (de scheduler hoort bij de desktop-app),
 * dus het antwoord van ScheduleOverviewService.Overview is verzonnen. Tijden staan vast op de nacht van vandaag en gisteren.
 */
async function fakeScheduler(page, repository) {

  const moment = (daysAgo, hour, minute) => {
    const date = new Date();

    date.setDate(date.getDate() - daysAgo);
    date.setHours(hour, minute, 0, 0);

    return date.toISOString();
  };
  const run = (daysAgo, hour, minute, source, id, title, result, extra = {}) => (
    { at: moment(daysAgo, hour, minute), root: repository, source, id, title, result, detail: '', paths: [], outcome: '', ...extra }
  );
  const overview = {
    enabled: true,
    paused: false,
    running: 1,
    max: 2,
    upcoming: [
      { at: moment(-1, 6, 30), root: repository, source: 'routines', id: 'tests', title: 'Fix newly failing tests' },
      { at: moment(-1, 1, 0), root: repository, source: 'tasks', id: 'task-docs', title: 'Update the API docs' },
      { at: moment(-1, 3, 0), root: repository, source: 'test-round', id: 'main', title: 'Test round on main' },
    ].sort((a, b) => a.at.localeCompare(b.at)),
    blocked: [],
    history: [
      run(0, 3, 0, 'test-round', 'main', 'Test round on main', 'red', { detail: '2 tests failed in src/tides.test.ts' }),
      run(0, 2, 10, 'tasks', 'task-logging', 'Add request logging', 'started', { outcome: 'working' }),
      run(0, 1, 5, 'tasks', 'task-limit', 'Add a rate limiter', 'failed', { detail: 'The branch name is taken: agent/add-a-rate-limiter' }),
      run(1, 6, 31, 'routines', 'tests', 'Fix newly failing tests', 'started', { outcome: 'merged' }),
      run(1, 3, 0, 'test-round', 'main', 'Test round on main', 'red', { detail: '1 test failed in src/tides.test.ts' }),
      run(1, 2, 20, 'tasks', 'task-docs', 'Update the API docs', 'started', { outcome: 'done' }),
      run(1, 1, 10, 'tasks', 'task-docs', 'Update the API docs', 'started', { outcome: 'rejected' }),
      run(2, 3, 0, 'test-round', 'main', 'Test round on main', 'passed'),
    ],
  };

  await page.route('**/wails/runtime', async (route) => {
    let methodID;

    try {
      methodID = JSON.parse(route.request().postData() ?? '{}').args?.methodID;
    } catch {
      methodID = undefined;
    }

    if (methodID === 2091387960) {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(overview) });
    } else {
      await route.fallback();
    }
  });
}

/** Laat de app denken dat WSL er is: de lijst van de merge-wachtrij meldt het, en er zijn twee distributies. */
async function fakeWsl(page) {

  await page.route('**/wails/runtime', async (route) => {
    let methodID;

    try {
      methodID = JSON.parse(route.request().postData() ?? '{}').args?.methodID;
    } catch {
      methodID = undefined;
    }

    if (methodID === 1217662704) {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(['Ubuntu-24.04', 'Debian']) });
    } else if (methodID === 1340236541) {
      try {
        const response = await route.fetch();
        const list = await response.json();

        await route.fulfill({ response, json: { ...list, wslSupported: true } });
      } catch (error) {
        // De pagina sloot terwijl de lijst nog onderweg was.
        if (!page.isClosed()) {
          throw error;
        }
      }
    } else {
      await route.fallback();
    }
  });
}

/**
 * Laat de tab Repository en de lijsten op Dossiers een verzonnen antwoord van de forge zien (de demo-repository heeft geen
 * forge). De gebruiker van het token is sam: Dossiers vraagt dat via AcrossService.Repository (methode 959917904).
 */
async function fakeForge(page) {

  const ago = (minutes) => new Date(Date.now() - minutes * 60_000).toISOString();
  const run = (
    title,
    branch,
    sha,
    state,
    minutes,
  ) => ({ name: 'ci', title, branch, sha, event: 'push', state, url: 'https://forge.example/tidewatch/actions/runs/' + sha, started: ago(minutes) });
  const activity = {
    supported: true,
    name: 'pull request',
    runs: [
      run('Add the Scheveningen station', 'main', 'c0ffee1234567890', 'running', 1),
      run('Round tide heights to centimetres', 'main', 'b4d5e6f7a8b9c0d1', 'passed', 95),
      run('Fix the harmonic offset for Den Helder', 'fix/den-helder', 'a1b2c3d4e5f60718', 'failed', 240),
      run('Add harmonic constituents for three Dutch stations', 'main', '9e8d7c6b5a493827', 'passed', 1500),
    ],
    issues: [
      { number: 31, url: 'https://forge.example/tidewatch/issues/31', title: 'Tide table is one hour off after the clocks change', author: 'jo', comments: 4, updated: ago(300), assignees: ['sam'] },
      { number: 28, url: 'https://forge.example/tidewatch/issues/28', title: 'Support Vlissingen', author: 'priya', comments: 0, updated: ago(2000), assignees: [] },
    ],
    requests: [
      { number: 34, url: 'https://forge.example/tidewatch/pulls/34', title: 'Show the next high tide on the start page', author: 'priya', draft: false, head: 'feature/next-tide', base: 'main', updated: ago(120), reviewers: ['sam', 'jo'] },
      { number: 33, url: 'https://forge.example/tidewatch/pulls/33', title: 'Cache station data between runs', author: 'jo', draft: true, head: 'feature/cache', base: 'main', updated: ago(900), reviewers: [] },
    ],
    reason: '',
    running: true,
    host: 'forge.example',
    hasToken: true,
  };
  // De beschrijving van een issue (IssueService.Details, methode 513408800), voor de dialoog die een klik op een issue opent.
  const descriptions = {
    31: 'After the switch to winter time, the tide table on the start page shows every high and low tide one hour late.\n\n'
      + '**Steps**\n\n1. Set the clock to 27 October.\n2. Open the table for Hoek van Holland.\n\n'
      + 'The times come from `waterLevel()`, which works in UTC. The table formats them with the offset of today, not with the offset of the day itself.',
  };

  await page.route('**/wails/runtime', async (route) => {
    let call;

    try {
      call = JSON.parse(route.request().postData() ?? '{}').args;
    } catch {
      call = undefined;
    }

    const methodID = call?.methodID;

    if (methodID === 2341415131) {
      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(activity) });
    } else if (methodID === 513408800) {
      const item = activity.issues.find((issue) => issue.number === call?.args?.[1]) ?? activity.issues[0];
      const details = { supported: true, found: true, number: item.number, url: item.url, title: item.title, body: descriptions[item.number] ?? '', state: 'open', author: item.author };

      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(details) });
    } else if (methodID === 959917904) {
      const across = { path: call?.args?.[1] ?? '', name: 'tidewatch', problem: '', local: null, forge: { reason: '', host: activity.host, name: activity.name, user: 'sam', base: 'main', ci: null, review: [], mine: [], issues: [] } };

      await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(across) });
    } else {
      // Niet `continue`: een andere route op dezelfde aanroepen (de meldingen van de agents) moet ook aan de beurt komen.
      await route.fallback();
    }
  });
}

/** De screenshots voor de README. */
async function readmeShots() {

  // Changes: de boom met gestagede en niet-gestagede bestanden, en een diff.
  let page = await open(demo);

  await page.getByRole('link', { name: 'Changes' }).click();
  await page.locator('[data-path="src/tides.ts"]').first().click();
  await shot(page, 'changes');

  await page.keyboard.press('Control+k');
  await shot(page, 'palette');
  await page.keyboard.press('Escape');

  await page.getByRole('link', { name: 'History' }).click();
  await page.getByRole('option').nth(3).click().catch(() => undefined);
  await shot(page, 'history');

  await goTo(page, 'Branches');
  await shot(page, 'branches');

  await page.getByRole('link', { name: 'Worktrees' }).click();
  await page.locator('.worktree__name', { hasText: 'rate-limit' }).click();
  await shot(page, 'worktrees');

  await page.context().close();

  page = await open(demo, { theme: 'dark' });
  await page.getByRole('link', { name: 'Changes' }).click();
  await page.locator('[data-path="src/tides.ts"]').first().click();
  await shot(page, 'changes-dark');
  await page.context().close();

  page = await open(conflict);
  await page.getByRole('link', { name: 'Changes' }).click();
  await page.locator('.cm-merge-card').first().waitFor();
  await shot(page, 'merge-editor');
  await page.context().close();

  // Publish to… bij een repository zonder remote: het formulier, de bevestiging en een push die niet lukte.
  page = await open(unpublished);
  await fakePublishForge(page, { pushed: false });
  await page.keyboard.press('Control+k');
  await page.getByPlaceholder(/Type a command/).fill('publish to');
  await page.getByText('Publish to…').first().click();
  await page.locator('.publish select').nth(1).waitFor();
  await page.locator('.publish textarea').fill('Tide tables for the Dutch coast.');
  await shot(page, 'publish-form');
  await page.locator('.publish input[type="checkbox"]').uncheck();
  await page.getByRole('button', { name: 'Publish…' }).click();
  await page.locator('app-confirm-dialog').waitFor();
  await shot(page, 'publish-confirm');
  await page.getByRole('button', { name: 'Create public repository' }).click();
  await page.getByText('was created, but main was not pushed').waitFor();
  await shot(page, 'publish-push-failed');
  await page.context().close();

  await flowShots();

  // Gestapelde pull requests bij een keten van agents: de bevestiging, de uitkomst, een mislukking en het omzetten na het landen.
  await stackShots();
}

try {
  // De plaatjes van de gestapelde pull requests hebben de rest van de handleiding niet nodig.
  const stackOnly = guide && only.length > 0 && only.every((name) => name.startsWith('stack-'));

  const flowOnly = guide && only.length > 0 && only.every((name) => name.startsWith('gitflow-'));

  const pagesOnly = guide && only.length > 0 && only.every((name) => name.startsWith('dossier') || name.startsWith('repository-'));
  const pages = async () => {

    await repositoryShots();
    await dossierShots();
  };

  await (stackOnly ? stackShots() : flowOnly ? flowShots() : pagesOnly ? pages() : guide ? guideShots() : readmeShots());
} finally {
  await browser.close();
  app.kill();
}
