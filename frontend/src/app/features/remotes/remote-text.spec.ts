import { BranchInfo, Remote } from '../../core/wails/backend';
import { branchList } from '../../testing/fake-backend';
import {
  factsOf,
  forgeOf,
  httpsAddress,
  parseAddress,
  pushRemoteOf,
  removeImpact,
  remotesSentence,
  shortList,
  sshAddress,
  suggestName,
  trackText,
  webAddress,
  withHost,
} from './remote-text';

const ORIGIN: Remote = { name: 'origin', url: 'https://codeberg.org/me/app.git', pushUrl: '', default: false };
const GITHUB: Remote = { name: 'github', url: 'https://github.com/me/app.git', pushUrl: '', default: false };

function branch(name: string, extra: Partial<BranchInfo> = {}): BranchInfo {

  const base = branchList().branches[0];

  return { ...base, name, remote: name.includes('/'), current: false, upstream: '', ahead: 0, behind: 0, ...extra };
}

describe('remote-text', () => {
  it('leest https-, ssh- en scp-adressen, en een map als geen host', () => {
    expect(parseAddress('https://codeberg.org/me/app.git')).toEqual({ host: 'codeberg.org', project: 'me/app', protocol: 'https' });
    expect(parseAddress('ssh://git@GitHub.com:22/org/app.git')).toEqual({ host: 'github.com', project: 'org/app', protocol: 'ssh' });
    expect(parseAddress(' git@gitlab.com:group/sub/app.git ')).toEqual({ host: 'gitlab.com', project: 'group/sub/app', protocol: 'ssh' });
    expect(parseAddress('C:\\repos\\app')).toEqual({ host: '', project: '', protocol: 'other' });
    expect(parseAddress('../sibling.git').protocol).toBe('other');
  });

  it('zet een adres om tussen HTTPS en SSH, en naar een andere host', () => {
    expect(sshAddress('https://codeberg.org/me/app')).toBe('git@codeberg.org:me/app.git');
    expect(httpsAddress('git@codeberg.org:me/app.git')).toBe('https://codeberg.org/me/app.git');
    expect(sshAddress('git@codeberg.org:me/app.git')).toBeNull();
    expect(httpsAddress('../map')).toBeNull();
    expect(withHost('https://github.com/me/app.git', 'https://Codeberg.org/')).toBe('https://codeberg.org/me/app.git');
    expect(withHost('git@github.com:me/app.git', 'codeberg.org')).toBe('git@codeberg.org:me/app.git');
    expect(withHost('https://github.com/me/app.git', 'github.com')).toBeNull();
    expect(webAddress('git@github.com:me/app.git')).toBe('https://github.com/me/app');
  });

  it('herkent de forge aan de host, en noemt een onbekende host naar zichzelf', () => {
    expect(forgeOf('codeberg.org')).toEqual({ name: 'Codeberg', letter: 'C', tone: 'cb' });
    expect(forgeOf('git.schimmel.dev')).toEqual({ name: 'git.schimmel.dev', letter: 'G', tone: 'other' });
  });

  it('stelt origin, upstream voor het origineel van een fork, en anders de host voor', () => {
    expect(suggestName('https://github.com/me/app.git', []).name).toBe('origin');
    expect(suggestName('https://github.com/forgejo/app', [ORIGIN])).toEqual({ name: 'upstream', reason: 'the usual name for the original of a fork' });
    expect(suggestName('https://github.com/me/other', [ORIGIN]).name).toBe('github');
    expect(suggestName('https://github.com/x/y', [ORIGIN, GITHUB]).name).toBe('github-2');
  });

  it('telt per remote de branches, wie hem volgt en wat alleen daar staat', () => {
    const branches = [
      branch('main', { upstream: 'origin/main', current: true }),
      branch('origin/main', { commitTime: new Date('2026-12-01T10:00:00Z') }),
      branch('origin/HEAD'),
      branch('github/main'),
      branch('github/gh-pages', { commitTime: new Date('2026-12-02T10:00:00Z') }),
    ];
    const github = factsOf('github', branches, ['origin', 'github']);

    expect(github.branches).toBe(2);
    expect(github.onlyHere).toEqual(['gh-pages']);
    expect(github.trackedBy).toEqual([]);
    expect(github.newest).toEqual(new Date('2026-12-02T10:00:00Z'));
    expect(factsOf('origin', branches, ['origin', 'github']).trackedBy.map((b) => b.name)).toEqual(['main']);
    expect(factsOf('none', [], ['none']).newest).toBeNull();
    expect(pushRemoteOf([GITHUB, ORIGIN], branches)).toBe('origin');
    expect(pushRemoteOf([{ ...GITHUB, default: true }, ORIGIN], [])).toBe('github');
  });

  it('zegt in één zin waar je naartoe pusht en waar je van ophaalt', () => {
    expect(remotesSentence([], null)).toContain('No remotes yet');
    expect(remotesSentence([ORIGIN], 'origin')).toBe('1 remote: origin on Codeberg.');
    expect(remotesSentence([GITHUB, ORIGIN], 'origin')).toBe('2 remotes: you push to origin on Codeberg, and fetch from github too.');
    expect(remotesSentence([{ ...GITHUB, default: true }, ORIGIN], 'origin')).toContain('too. New branches go to github.');
  });

  it('zegt hoe een branch tot zijn upstream staat', () => {
    expect(trackText(branch('main'))).toEqual({ text: 'up to date', tone: 'ok' });
    expect(trackText(branch('main', { ahead: 1, behind: 2 })).text).toBe('1 to push · 2 to pull');
    expect(trackText(branch('main', { upstreamGone: true })).tone).toBe('warning');
  });

  it('somt op wat Remove meeneemt', () => {
    const impact = removeImpact('github', { branches: 21, newest: null, trackedBy: [], onlyHere: ['gh-pages', 'dependabot/npm'] });

    expect(impact.lines).toEqual([
      '21 remote branches (github/…)',
      'the only copy here of gh-pages and dependabot/npm: check out what you need as a local branch first',
    ]);
    expect(impact.upstreams).toBe('No local branch tracks github, so none loses its upstream.');
    expect(removeImpact('origin', { branches: 1, newest: null, trackedBy: [branch('main')], onlyHere: [] }).upstreams).toBe('main loses its upstream; the commits stay.');
    expect(shortList(['a', 'b', 'c', 'd'])).toEqual(['a', 'b', '2 more']);
  });
});
