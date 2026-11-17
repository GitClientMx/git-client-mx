import { Login } from '../../core/wails/backend';

/** Waar git een naam of e-mailadres vandaan haalt, voor in een zin: "from …". */
const SCOPES: Record<string, string> = {
  global: 'your global git config',
  local: 'the config of this repository',
  worktree: 'the config of this worktree',
  system: 'the system git config',
  command: 'a setting on the command line',
};

/**
 * Zegt in woorden waar een waarde uit de git-config vandaan komt.
 */
export function scopeText(scope: string): string {

  return SCOPES[scope] ?? 'the git config';
}

/**
 * Een e-mailadres zoals git het in een commit kan zetten: met een @, zonder spaties of punthaken.
 */
export function validEmail(email: string): boolean {

  return /^[^\s<>@]+@[^\s<>]+$/.test(email.trim());
}

/** De gebruikersnaam die de Git Credential Manager bewaart bij een login via de browser. */
const OAUTH_USER = 'OAUTH_USER';

/**
 * Wie er bij een opgeslagen login hoort, in woorden.
 */
export function loginUser(login: Login): string {

  if (login.username === '' || login.username === OAUTH_USER) {
    return 'Signed in with the browser';
  }

  return login.oauth ? `${login.username}, signed in with the browser` : login.username;
}
