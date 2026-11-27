import { IssueDetails } from '../../core/wails/backend';
import { issueAgentName, issueInitial, issueTask, parseIssueKey, parseIssueNumber } from './issue-task';
import { MAX_TASK } from './new-agent-dialog';

function issue(overrides: Partial<IssueDetails> = {}): IssueDetails {

  return {
    supported: true, found: true, number: 12, url: 'https://codeberg.org/me/app/issues/12', title: 'Retry on 503',
    body: 'It gives up too early.', state: 'open', author: 'ann', key: '', status: '', ...overrides,
  };
}

describe('issueTask', () => {
  it('maakt van de titel, de beschrijving en het adres een opdracht', () => {
    expect(issueTask(issue())).toBe(
      'Work on issue #12: Retry on 503\n\nIt gives up too early.\n\nIssue: https://codeberg.org/me/app/issues/12',
    );
  });

  it('laat het adres weg als de forge er geen gaf', () => {
    expect(issueTask(issue({ url: '', body: '' }))).toBe('Work on issue #12: Retry on 503\n\n');
  });

  it('kapt een te lange beschrijving af en houdt de opdracht binnen de grens', () => {
    const task = issueTask(issue({ body: 'x'.repeat(MAX_TASK * 2) }));

    expect(task.length).toBeLessThanOrEqual(MAX_TASK);
    expect(task).toContain('[The description was cut here.]');
    expect(task.endsWith('Issue: https://codeberg.org/me/app/issues/12')).toBe(true);
  });
});

describe('een issue van een tracker', () => {
  const jira = issue({ number: 0, key: 'PROJ-45', url: 'https://acme.atlassian.net/browse/PROJ-45', title: 'Fix the login', status: 'In Progress' });

  it('noemt de sleutel in de opdracht, de naam en het kaartje', () => {
    expect(issueTask(jira)).toContain('Work on issue PROJ-45: Fix the login');

    const initial = issueInitial(jira);

    expect(initial.name).toBe('issue-proj-45');
    expect(initial.issue?.key).toBe('PROJ-45');
  });
});

describe('parseIssueKey', () => {
  it.each([
    ['PROJ-45', 'PROJ-45'],
    ['proj-45', 'PROJ-45'],
    ['https://acme.atlassian.net/browse/PROJ-45', 'PROJ-45'],
    ['12', null],
    ['#12', null],
    ['twelve', null],
  ])('%s geeft %s', (text, expected) => {
    expect(parseIssueKey(text)).toBe(expected);
  });
});

describe('parseIssueNumber', () => {
  it.each([
    ['12', 12],
    ['#12', 12],
    ['  #7 ', 7],
    ['https://github.com/o/r/issues/345', 345],
    ['https://gitlab.example/g/sub/r/-/issues/9', 9],
  ])('leest %s als %i', (text, expected) => {
    expect(parseIssueNumber(text)).toBe(expected);
  });

  it.each(['', 'abc', '#', '0', '12 abc'])('weigert %j', (text) => {
    expect(parseIssueNumber(text)).toBeNull();
  });
});

describe('issueAgentName', () => {
  it('geeft een naam die als worktree kan', () => {
    expect(issueAgentName(12)).toMatch(/^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$/);
  });
});
