/** Een forge die de app aan zijn hostnaam herkent. */
export interface KnownForge {
  name: string;
  /** De kleur van zijn badge (`remote__badge--<tone>`); Forgejo en Gitea delen er een. */
  tone: string;
}

/** Waaraan de app een forge in een hostnaam herkent, in volgorde: de eerste die past, telt. */
const BY_HOST: readonly (readonly [string, KnownForge])[] = [
  ['github', { name: 'GitHub', tone: 'gh' }],
  ['gitlab', { name: 'GitLab', tone: 'gl' }],
  ['bitbucket', { name: 'Bitbucket', tone: 'bb' }],
  ['codeberg', { name: 'Codeberg', tone: 'cb' }],
  ['forgejo', { name: 'Forgejo', tone: 'fj' }],
  ['gitea', { name: 'Gitea', tone: 'fj' }],
];

/** De forge waarvan de naam in `host` staat, zoals github.com of git.example.org/gitea; `null` als de app hem niet herkent. */
export function forgeByHost(host: string): KnownForge | null {

  const lower = host.toLowerCase();

  return BY_HOST.find(([needle]) => lower.includes(needle))?.[1] ?? null;
}

/**
 * De naam bij de soort forge die Go geeft (`forge.Kind`). Forgejo en Gitea hebben één API, dus één soort; `none` is
 * een host die de app niet kent.
 */
export const FORGE_KIND_NAMES: Readonly<Record<string, string>> = {
  github: 'GitHub',
  gitlab: 'GitLab',
  forgejo: 'Forgejo or Gitea',
  bitbucket: 'Bitbucket',
  azure: 'Azure DevOps',
  none: 'Not a forge the app knows',
};
