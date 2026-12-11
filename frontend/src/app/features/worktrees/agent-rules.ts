/** Het grootste aantal pogingen van één opdracht; zoals `MaxAttempts` in Go. */
export const MAX_ATTEMPTS = 3;

/** Hoe lang een opdracht mag zijn, in tekens; zoals `MaxAgentTask` in Go. */
export const MAX_TASK = 6000;

/** Een geldige naam voor een worktree; zoals `worktreeName` in Go. */
const NAME = /^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/;

/**
 * Wat er mis is met de naam, of `null` als hij kan. Met meer pogingen komt er "-1" achter, en
 * moet die naam ook passen.
 */
export function agentNameError(name: string, attempts: number): string | null {

  const full = attempts > 1 ? `${name}-${attempts}` : name;

  if (name === '' || NAME.test(full)) {
    return null;
  }

  return NAME.test(name)
    ? `With ${attempts} attempts the name gets "-${attempts}" at the end: keep it at most ${64 - 1 - String(attempts).length} characters.`
    : 'Use letters, digits, "-" and "_", starting with a letter or digit.';
}

/**
 * Wat er mis is met de opdracht, of `null` als hij kan; leeg mag. Eén woord niet: Claude Code leest
 * een eerste argument als "update" als een eigen commando (zie `validTask` in Go). `reserved` is de
 * ruimte voor wat de app er zelf nog achter zet.
 */
export function taskError(task: string, reserved = 0): string | null {

  const text = task.trim();
  const max = MAX_TASK - reserved;

  if (text === '') {
    return null;
  }

  if ([...text].length > max) {
    return `Keep the task at most ${max} characters.`;
  }

  return /\s/.test(text) ? null : 'Describe the task in more than one word.';
}
