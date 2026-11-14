// Start de app in de servermodus voor de end-to-end-tests; Playwright roept dit aan (webServer in
// playwright.config.ts) en stopt het na de tests. De server krijgt een eigen git-config en eigen
// instellingen, met één voorbeeldrepository in de recente lijst. Niets van de ontwikkelaar
// (~/.gitconfig, %APPDATA%\git-client-mx) doet mee.
import { execFileSync, spawn } from 'node:child_process';
import { existsSync, mkdirSync, rmSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { createInterface } from 'node:readline';

import { serverBinary } from './server-binary.mjs';

const root = process.env.GCMX_E2E_ROOT;

if (root === undefined || root === '') {
  console.error('GCMX_E2E_ROOT ontbreekt; start de tests met `npm run e2e`.');
  process.exit(1);
}

if (!existsSync(serverBinary)) {
  console.error(`${serverBinary} bestaat niet; bouw de server eerst met \`npm run e2e:build\`.`);
  process.exit(1);
}

rmSync(root, { recursive: true, force: true, maxRetries: 5 });
mkdirSync(join(root, 'repos'), { recursive: true });

// Een vaste naam, geen ondertekening, en LF zoals het in de repository staat (ook op Windows).
writeFileSync(
  join(root, 'gitconfig'),
  '[user]\n\tname = E2E\n\temail = e2e@example.invalid\n[commit]\n\tgpgsign = false\n[core]\n\tautocrlf = false\n[init]\n\tdefaultBranch = main\n',
);

const env = {
  ...process.env,
  GIT_CONFIG_GLOBAL: join(root, 'gitconfig'),
  GIT_CONFIG_NOSYSTEM: '1',
  GIT_CLIENT_MX_SETTINGS: join(root, 'settings.json'),
};

// De voorbeeldrepository voor het startscherm: een commit, een gewijzigd en een nieuw bestand.
const example = join(root, 'voorbeeld');
const git = (...args) => execFileSync('git', args, { cwd: example, env, stdio: 'ignore' });

mkdirSync(join(example, 'src'), { recursive: true });
git('init', '--quiet');
writeFileSync(join(example, 'README.md'), '# Voorbeeld\n');
writeFileSync(join(example, 'src', 'app.txt'), 'app\n');
git('add', '--all');
git('commit', '--quiet', '-m', 'Eerste commit');
writeFileSync(join(example, 'README.md'), '# Voorbeeld\n\nMet een tweede alinea.\n');
writeFileSync(join(example, 'notities.txt'), 'nog uitzoeken\n');

writeFileSync(join(root, 'settings.json'), JSON.stringify({ recent: [{ path: example, name: 'voorbeeld', openedAt: new Date().toISOString() }] }, null, 2));

const server = spawn(serverBinary, [], { env, stdio: ['ignore', 'inherit', 'pipe'] });

// Wails meldt elk verzoek met INF; alleen waarschuwingen en fouten zeggen iets over een test.
createInterface({ input: server.stderr }).on('line', (line) => {

  if (!/ INF /.test(line)) {
    process.stderr.write(`${line}\n`);
  }
});

server.on('exit', (code) => process.exit(code ?? 1));

for (const signal of ['SIGINT', 'SIGTERM']) {
  process.on(signal, () => server.kill(signal));
}
