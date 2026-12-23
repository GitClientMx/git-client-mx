import { FORGE_KIND_NAMES, forgeByHost } from './forges';

describe('forgeByHost', () => {

  it('herkent een forge aan zijn naam in de host, ook op een eigen domein', () => {

    expect(forgeByHost('github.com')).toEqual({ name: 'GitHub', tone: 'gh' });
    expect(forgeByHost('GitLab.example.invalid')).toEqual({ name: 'GitLab', tone: 'gl' });
    expect(forgeByHost('gitea.example.invalid')).toEqual({ name: 'Gitea', tone: 'fj' });
  });

  it('kent een host zonder forgenaam niet', () => {

    expect(forgeByHost('git.example.invalid')).toBeNull();
    expect(forgeByHost('')).toBeNull();
  });
});

describe('FORGE_KIND_NAMES', () => {

  it('noemt Forgejo en Gitea samen, omdat ze één soort zijn', () => {

    expect(FORGE_KIND_NAMES['forgejo']).toBe('Forgejo or Gitea');
  });
});
