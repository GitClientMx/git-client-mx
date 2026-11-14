// Waar de server voor de end-to-end-tests staat: build-server.mjs zet hem daar, serve.mjs start hem.
import { resolve } from 'node:path';

/** De hoofdmap van de repository: daar staat main.go. */
export const projectRoot = resolve(import.meta.dirname, '..', '..');

/** De app in de servermodus, gebouwd met `-tags server`. */
export const serverBinary = resolve(projectRoot, 'bin', process.platform === 'win32' ? 'git-client-mx-server.exe' : 'git-client-mx-server');
