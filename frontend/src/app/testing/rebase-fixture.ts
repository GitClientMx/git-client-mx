import { RebaseCommit, RebasePlan } from '../core/wails/backend';

/** Een commit in het plan van een interactieve rebase; de hash is standaard 40 keer "a". */
export function rebaseCommit(overrides: Partial<RebaseCommit> = {}): RebaseCommit {

  const subject = overrides.subject ?? 'Werk';

  return {
    hash: 'a'.repeat(40),
    subject,
    message: subject,
    author: 'Jan',
    date: new Date('2026-11-19T09:00:00Z'),
    pushed: false,
    branches: [],
    held: [],
    ...overrides,
  };
}

/** Een plan met drie commits ("one", "two", "three" met hashes van 1, 2 en 3) op main. */
export function rebasePlan(overrides: Partial<RebasePlan> = {}): RebasePlan {

  const commits = overrides.commits ?? [
    rebaseCommit({ hash: '1'.repeat(40), subject: 'one', message: 'one\n\nbody of one' }),
    rebaseCommit({ hash: '2'.repeat(40), subject: 'two' }),
    rebaseCommit({ hash: '3'.repeat(40), subject: 'three' }),
  ];

  return {
    branch: 'main',
    head: commits[commits.length - 1]?.hash ?? '',
    base: '0'.repeat(40),
    upstream: '',
    ...overrides,
    commits,
  };
}
