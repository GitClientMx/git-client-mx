import { keepName, moveAddress, outcomeText } from './move-remote-dialog';

describe('move-remote-dialog', () => {
  it('maakt het nieuwe adres in hetzelfde protocol, onder de gekozen eigenaar', () => {
    expect(moveAddress('https://github.com/me/app.git', 'Codeberg.org', 'team')).toBe('https://codeberg.org/team/app.git');
    expect(moveAddress('git@github.com:me/app.git', 'codeberg.org', 'me')).toBe('git@codeberg.org:me/app.git');
    expect(moveAddress('C:\\repos\\app', 'codeberg.org', 'me')).toBeNull();
    expect(moveAddress('https://github.com/me/app.git', '', 'me')).toBeNull();
  });

  it('noemt de remote met het oude adres naar zijn host, en anders met -old', () => {
    expect(keepName({ key: 'a', repository: 'app', remote: 'origin', url: 'https://github.com/me/app.git' })).toBe('github');
    expect(keepName({ key: 'a', repository: 'app', remote: 'github', url: 'https://github.com/me/app.git' })).toBe('github-old');
    expect(keepName({ key: 'a', repository: 'app', remote: 'origin', url: 'git@git.schimmel.dev:me/app.git' })).toBe('schimmel');
  });

  it('zegt in een paar woorden wat een verhuizing deed', () => {
    const base = { address: '', created: false, existed: false, branches: 0, tags: 0, rejected: [], switched: true, problem: '' };

    expect(outcomeText({ ...base, created: true, branches: 9, tags: 4 })).toBe('created · 9 branches, 4 tags · switched');
    expect(outcomeText({ ...base, existed: true, branches: 1 })).toBe('was there · 1 branch · switched');
    expect(outcomeText(base)).toBe('switched');
  });
});
