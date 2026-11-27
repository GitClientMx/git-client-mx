import { gitFlowSettings } from '../../testing/fake-backend';
import { branchNameError, configKeys, prefixError } from './gitflow-setup';

describe('gitflow-setup', () => {
  it('keurt branchnamen af die git niet wil', () => {
    expect(branchNameError('develop')).toBeNull();
    expect(branchNameError('release/next')).toBeNull();
    expect(branchNameError('')).toBe('A branch needs a name.');
    expect(branchNameError('my branch')).not.toBeNull();
    expect(branchNameError('a..b')).not.toBeNull();
    expect(branchNameError('-x')).not.toBeNull();
    expect(branchNameError('x.lock')).not.toBeNull();
  });

  it('wil een voorvoegsel met "/" aan het eind', () => {
    expect(prefixError('feature/')).toBeNull();
    expect(prefixError('feat')).toContain('End it with "/"');
    expect(prefixError('')).toContain('A prefix is needed');
  });

  it('lijnt de config-sleutels uit', () => {
    const keys = configKeys(gitFlowSettings());

    expect(keys[0]).toBe('gitflow.branch.master     = main');
    expect(keys[7]).toBe('gitflow.prefix.versiontag = v');
    expect(new Set(keys.map((key) => key.indexOf('='))).size).toBe(1);
  });
});
