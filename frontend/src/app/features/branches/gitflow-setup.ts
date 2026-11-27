import { GitFlowSettings } from '../../core/wails/backend';

/** De voorvoegsels die git flow gewoonlijk gebruikt. */
export const USUAL_PREFIXES = { feature: 'feature/', bugfix: 'bugfix/', release: 'release/', hotfix: 'hotfix/', support: 'support/' } as const;

/**
 * Wat er mis is met een branchnaam, of `null` als hij kan; de regels van `git check-ref-format`, kort. Leeg kan niet: git flow
 * heeft beide branches nodig.
 */
export function branchNameError(name: string): string | null {

  if (name === '') {
    return 'A branch needs a name.';
  }

  if (/[\s~^:?*[\\]/.test(name) || name.includes('..') || name.includes('@{')) {
    return 'No spaces, and none of ~ ^ : ? * [ \\ or "..".';
  }

  if (name.startsWith('-') || name.startsWith('/') || name.endsWith('/') || name.endsWith('.') || name.endsWith('.lock')) {
    return 'It cannot start with "-" or "/", or end with "/", "." or ".lock".';
  }

  return null;
}

/**
 * Wat er mis is met een voorvoegsel, of `null`. Zonder "/" aan het eind lopen namen in elkaar over: `feat` maakt van
 * featureX een feature.
 */
export function prefixError(prefix: string): string | null {

  if (prefix.trim() === '') {
    return 'A prefix is needed, such as feature/.';
  }

  if (/\s/.test(prefix)) {
    return 'No spaces in a prefix.';
  }

  return prefix.endsWith('/') ? null : `End it with "/", so ${prefix}/login stays apart from other branches.`;
}

/** De sleutels die in de config van de repository komen, uitgelijnd: "gitflow.branch.master    = main". */
export function configKeys(settings: GitFlowSettings): string[] {

  const keys: [string, string][] = [
    ['gitflow.branch.master', settings.master],
    ['gitflow.branch.develop', settings.develop],
    ['gitflow.prefix.feature', settings.feature],
    ['gitflow.prefix.bugfix', settings.bugfix],
    ['gitflow.prefix.release', settings.release],
    ['gitflow.prefix.hotfix', settings.hotfix],
    ['gitflow.prefix.support', settings.support],
    ['gitflow.prefix.versiontag', settings.versionTag],
  ];
  const width = Math.max(...keys.map(([key]) => key.length));

  return keys.map(([key, value]) => `${key.padEnd(width)} = ${value}`);
}
