import { RecentRepository } from '../../core/wails/backend';
import { cloneUrlError, defaultLocation, folderNameError, joinPath, parentOf, rememberLocation } from './new-repository';
import { repositoryNameFromUrl } from '../../shared/paths';

describe('new-repository', () => {
  it('leidt de mapnaam af uit een adres van elke forge, zoals git', () => {
    const cases: [string, string][] = [
      ['https://github.com/owner/repo.git', 'repo'],
      ['https://codeberg.org/owner/repo', 'repo'],
      ['https://gitlab.example.com/group/sub/repo.git/', 'repo'],
      ['https://dev.azure.com/org/project/_git/repo', 'repo'],
      ['ssh://git@host:2222/owner/repo.git', 'repo'],
      ['git@github.com:owner/repo.git', 'repo'],
      ['git@host:repo.git', 'repo'],
      ['file:///C:/srv/git/project.git', 'project'],
      ['C:\\code\\project', 'project'],
      ['/srv/git/project.git/', 'project'],
      ['/srv/git/project/.git', 'project'],
      ['https://user@host:8443', 'host'],
      ['  https://host/owner/spaties.git  ', 'spaties'],
      ['', ''],
    ];

    for (const [url, name] of cases) {
      expect(repositoryNameFromUrl(url), url).toBe(name);
    }
  });

  it('weigert een adres dat git als optie zou lezen of dat regeleinden heeft', () => {
    expect(cloneUrlError('https://host/owner/repo.git')).toBeNull();
    expect(cloneUrlError('C:\\Mijn projecten\\repo')).toBeNull();
    expect(cloneUrlError('--upload-pack=touch x')).toContain('cannot start with "-"');
    expect(cloneUrlError('https://host/a\nb')).toContain('line breaks');
  });

  it('controleert de mapnaam zoals de backend', () => {
    for (const ok of ['', 'repo', 'mijn-repo_2', 'a.b', 'één']) {
      expect(folderNameError(ok), ok).toBeNull();
    }

    for (const bad of ['.', '..', 'a/b', 'a\\b', 'a:b', 'a*b', 'a?b', 'a"b', 'a<b', 'a|b', 'a\tb']) {
      expect(folderNameError(bad), bad).toContain('without');
    }

    expect(folderNameError(' naam')).toContain('space');
    expect(folderNameError('naam ')).toContain('space');
    expect(folderNameError('naam.')).toContain('"."');
    expect(folderNameError('NUL')).toContain('reserves');
    expect(folderNameError('com1.txt')).toContain('reserves');
  });

  it('voegt map en naam samen met het scheidingsteken van de map', () => {
    expect(joinPath('C:\\code', 'repo')).toBe('C:\\code\\repo');
    expect(joinPath('C:\\', 'repo')).toBe('C:\\repo');
    expect(joinPath('C:/code', 'repo')).toBe('C:/code/repo');
    expect(joinPath('/home/ann', 'repo')).toBe('/home/ann/repo');
    expect(joinPath('/', 'repo')).toBe('/repo');
  });

  it('vindt de bovenliggende map, met de wortel heel', () => {
    expect(parentOf('C:\\code\\repo')).toBe('C:\\code');
    expect(parentOf('C:\\code\\repo\\')).toBe('C:\\code');
    expect(parentOf('C:\\repo')).toBe('C:\\');
    expect(parentOf('/home/ann/repo')).toBe('/home/ann');
    expect(parentOf('/repo')).toBe('/');
    expect(parentOf('repo')).toBe('');
  });

  it('begint waar de vorige nieuwe repository kwam, of naast de laatst geopende', () => {
    const recent: RecentRepository[] = [
      { path: 'C:\\weg\\oud', name: 'oud', openedAt: new Date(), exists: false },
      { path: 'C:\\code\\app', name: 'app', openedAt: new Date(), exists: true },
    ];

    expect(defaultLocation([])).toBe('');
    expect(defaultLocation(recent)).toBe('C:\\code');

    rememberLocation('D:\\klonen');

    expect(defaultLocation(recent)).toBe('D:\\klonen');
  });
});
