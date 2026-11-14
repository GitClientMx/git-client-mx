// Bouwt de app in de servermodus voor de end-to-end-tests. Go bedt frontend/dist in, dus de
// frontend moet eerst gebouwd zijn: `npm run e2e:build` doet allebei.
//
// Zonder cgo: op Linux halen een paar interne pakketten van Wails anders ook in de servermodus de
// GTK- en WebKit-headers erbij, en die heeft een server zonder venster niet nodig.
import { execFileSync } from 'node:child_process';

import { projectRoot, serverBinary } from './server-binary.mjs';

execFileSync('go', ['build', '-tags', 'server', '-o', serverBinary, '.'], {
  cwd: projectRoot,
  env: { ...process.env, CGO_ENABLED: '0' },
  stdio: 'inherit',
});
console.log(`Server gebouwd: ${serverBinary}`);
