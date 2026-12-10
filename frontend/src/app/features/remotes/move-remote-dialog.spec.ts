import { MoveItem, keepNames, moveAddress, outcomeText } from './move-remote-dialog';

function item(key: string, remote: string, url: string, taken: string[]): MoveItem {

  return { key, repository: 'app', folder: '/app', remote, url, taken };
}

describe('move-remote-dialog', () => {
  it('maakt het nieuwe adres in hetzelfde protocol, onder de gekozen eigenaar', () => {
    expect(moveAddress('https://github.com/me/app.git', 'Codeberg.org', 'team')).toBe('https://codeberg.org/team/app.git');
    expect(moveAddress('git@github.com:me/app.git', 'codeberg.org', 'me')).toBe('git@codeberg.org:me/app.git');
    expect(moveAddress('C:\\repos\\app', 'codeberg.org', 'me')).toBeNull();
    expect(moveAddress('https://github.com/me/app.git', '', 'me')).toBeNull();
  });

  it('maakt voor Azure DevOps het adres met _git, en over ssh de vorm v3', () => {
    const https = 'https://github.com/me/app.git';
    const ssh = 'git@github.com:me/app.git';

    expect(moveAddress(https, 'dev.azure.com/Org', 'My Project')).toBe('https://dev.azure.com/org/My%20Project/_git/app');
    expect(moveAddress(ssh, 'dev.azure.com/org', 'My Project')).toBe('git@ssh.dev.azure.com:v3/org/My%20Project/app');
    expect(moveAddress(https, 'team.visualstudio.com', 'p')).toBe('https://team.visualstudio.com/p/_git/app');
    expect(moveAddress(ssh, 'team.visualstudio.com', 'p')).toBe('git@vs-ssh.visualstudio.com:v3/team/p/app');
    expect(moveAddress(https, 'dev.azure.com', 'p')).toBeNull();
    expect(moveAddress(https, 'dev.azure.com/org', 'p/sub')).toBeNull();
  });

  it('noemt de remote met het oude adres naar zijn host, en anders met -old', () => {
    const keep = (remote: string, url: string, taken: string[] = [remote]): string | undefined => keepNames([item('a', remote, url, taken)]).get('a');

    expect(keep('origin', 'https://github.com/me/app.git')).toBe('github');
    expect(keep('github', 'https://github.com/me/app.git')).toBe('github-old');
    expect(keep('origin', 'git@git.schimmel.dev:me/app.git')).toBe('schimmel');
  });

  it('kiest geen naam die de repository al heeft of die een andere regel net kreeg', () => {
    const names = keepNames([
      item('a', 'origin', 'https://github.com/me/app.git', ['origin', 'mirror', 'github']),
      item('b', 'mirror', 'https://github.com/me/mirror.git', ['origin', 'mirror', 'github']),
    ]);

    expect([...names.values()]).toEqual(['github-2', 'github-3']);
  });

  it('zegt in een paar woorden wat een verhuizing deed', () => {
    const base = { address: '', created: false, existed: false, branches: 0, tags: 0, rejected: [], switched: true, problem: '' };

    expect(outcomeText({ ...base, created: true, branches: 9, tags: 4 })).toBe('created · 9 branches, 4 tags · switched');
    expect(outcomeText({ ...base, existed: true, branches: 1 })).toBe('was there · 1 branch · switched');
    expect(outcomeText(base)).toBe('switched');
  });
});
