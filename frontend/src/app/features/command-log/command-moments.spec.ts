import { CommandEntry } from '../../core/wails/backend';
import { commandTitle, groupMoments, subcommand } from './command-moments';

function entry(id: number, command: string, at: string, extra: Partial<CommandEntry> = {}): CommandEntry {

  return { id, start: new Date(`2026-11-23T21:${at}Z`), dir: 'C:\\projects\\demo', command, durationMs: 50, exitCode: 0, readOnly: false, output: '', ...extra };
}

describe('command-moments', () => {
  it('groepeert wat vlak na elkaar draait, en noemt het naar wat het veranderde', () => {
    const moments = groupMoments([
      entry(6, 'git log --all', '58:16.400', { readOnly: true }),
      entry(5, 'git diff-tree -r a b', '58:16.300', { readOnly: true }),
      entry(4, 'git notes --ref=refs/notes/agents add -f -F - a', '58:16.200'),
      entry(3, 'git commit -F - --cleanup=strip', '58:16.000'),
      entry(2, 'git status --porcelain=v2', '58:11.000', { readOnly: true }),
      entry(1, 'git for-each-ref refs/heads', '58:10.900', { readOnly: true }),
    ]);

    expect(moments.map((moment) => moment.title)).toEqual(['Commit', 'Refresh']);
    expect(moments[0].id).toBe(3);
    expect(moments[0].shown.map((item) => item.id)).toEqual([4, 3]);
    expect(moments[0].hint).toBe('2 changes');
    expect(moments[0].readsText).toBe('2 reads · diff-tree, log');
    expect(moments[1].tone).toBe('read');
    expect(moments[1].readsText).toBe('2 reads · for-each-ref, status');
  });

  it('zet een mislukte aanroep voluit, ook als het een read was', () => {
    const [moment] = groupMoments([
      entry(2, 'git rev-parse HEAD', '54:22.100', { readOnly: true }),
      entry(1, 'git fetch --prune origin', '54:02.000', { durationMs: 20000, exitCode: 128 }),
    ]);

    expect(moment.title).toBe('Fetch');
    expect(moment.tone).toBe('failed');
    expect(moment.hint).toBe('1 failed');
    expect(moment.reads.map((item) => item.id)).toEqual([2]);
  });

  it('noemt een vraag aan Claude zo, en Stage voor git add', () => {
    const moments = groupMoments([
      entry(2, 'claude sonnet: Commit message', '58:02.000', { kind: 'claude', sent: 'x' }),
      entry(1, 'git add --pathspec-from-file=- --pathspec-file-nul', '57:40.000'),
    ]);

    expect(moments.map((moment) => moment.title)).toEqual(['Ask Claude', 'Stage']);
    expect(moments[0].hint).toBe('1 call to a model');
    expect(commandTitle(moments[0].shown[0])).toBe('Claude: Commit message');
  });

  it('vindt het subcommando, ook na opties', () => {
    expect(subcommand('git -c core.quotepath=false commit -m x')).toBe('commit');
    expect(subcommand('git --no-pager log')).toBe('log');
    expect(commandTitle(entry(1, 'git push origin main', '00:00.000', { exitCode: 1 }))).toBe('git push failed');
  });
});
