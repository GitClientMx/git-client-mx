import { defineConfig, devices } from '@playwright/test';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

// Hier zet de server zijn instellingen en git-config en maken de tests hun repositories. Elke run
// begint met een lege map (serve.mjs), en wat er na een run staat, blijft staan om na te kijken.
// Via process.env, zodat de server en de workers dezelfde map zien.
process.env['GCMX_E2E_ROOT'] ??= join(tmpdir(), 'git-client-mx-e2e');

const port = Number(process.env['GCMX_E2E_PORT'] ?? 9877);
const ci = process.env['CI'] !== undefined;

/**
 * End-to-end-tests met Playwright tegen de app in de servermodus. Bouw eerst de server
 * (`npm run e2e:build`); zie End-to-end-tests in docs/ONTWIKKELEN.md.
 */
export default defineConfig({
  testDir: './e2e',
  testMatch: '**/*.e2e.ts',
  fullyParallel: true,
  forbidOnly: ci,
  retries: ci ? 1 : 0,
  // Elke test start veel git-processen; met meer workers tegelijk wordt vooral Windows traag.
  workers: ci ? 2 : 4,
  reporter: ci ? [['list'], ['html', { open: 'never' }]] : 'list',
  // Elke actie start een paar git-processen, en dat is op Windows met een paar workers tegelijk
  // traag: een repository openen kan dan een paar seconden duren.
  expect: { timeout: 10_000 },
  use: {
    ...devices['Desktop Chrome'],
    // Op Windows de geïnstalleerde Edge, zodat er lokaal geen browser gedownload hoeft te worden.
    channel: process.env['GCMX_E2E_CHANNEL'] ?? (process.platform === 'win32' ? 'msedge' : undefined),
    baseURL: `http://localhost:${port}`,
    viewport: { width: 1300, height: 800 },
    locale: 'nl-NL',
    trace: 'retain-on-failure',
    screenshot: 'only-on-failure',
  },
  projects: [
    // Eerst het startscherm: elke andere test zet zijn repository in de recente lijst, en die
    // houdt er twaalf. Daarna zou de voorbeeldrepository eruit kunnen zijn.
    { name: 'startscherm', testMatch: 'start.e2e.ts' },
    { name: 'app', testIgnore: 'start.e2e.ts', dependencies: ['startscherm'] },
  ],
  webServer: {
    command: 'node e2e/serve.mjs',
    url: `http://localhost:${port}/`,
    reuseExistingServer: false,
    env: { WAILS_SERVER_PORT: String(port) },
    stdout: 'ignore',
    stderr: 'pipe',
    timeout: 30_000,
  },
});
