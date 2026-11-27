import { GitFlowSettings } from '../../core/wails/backend';

/** De soorten git-flow-branches die de app kan starten en afronden. */
export type FlowKind = 'feature' | 'bugfix' | 'release' | 'hotfix';

/** Een git-flow-branch: van welk soort hij is en hoe hij heet zonder voorvoegsel. */
export interface FlowBranch {
  kind: FlowKind;
  name: string;
}

/** Wat een dialoog van git-flow toont. */
export interface FlowDialogText {
  title: string;
  message: string;
  confirm: string;
}

/** Het voorvoegsel van een soort, zoals de configuratie het zegt. */
export function prefixOf(kind: FlowKind, settings: GitFlowSettings): string {

  const prefixes: Record<FlowKind, string> = { feature: settings.feature, bugfix: settings.bugfix, release: settings.release, hotfix: settings.hotfix };

  return prefixes[kind];
}

/** Welke branch een start als basis neemt: een hotfix de productiebranch, de rest de ontwikkelbranch. */
export function baseOf(kind: FlowKind, settings: GitFlowSettings): string {

  return kind === 'hotfix' ? settings.master : settings.develop;
}

/** Zegt of `branch` een git-flow-branch is, op het voorvoegsel; `null` als dat niet zo is. */
export function flowBranchOf(branch: string, settings: GitFlowSettings | null): FlowBranch | null {

  if (settings === null || !settings.configured) {
    return null;
  }

  for (const kind of ['feature', 'bugfix', 'release', 'hotfix'] as const) {
    const prefix = prefixOf(kind, settings);

    if (prefix !== '' && branch.startsWith(prefix) && branch.length > prefix.length) {
      return { kind, name: branch.slice(prefix.length) };
    }
  }

  return null;
}

/** De bevestiging van een start: welke branch er komt en waarvandaan. */
export function startText(kind: FlowKind, name: string, settings: GitFlowSettings): FlowDialogText {

  const branch = prefixOf(kind, settings) + name;

  return {
    title: `Start ${kind} ${name}?`,
    message: `Creates ${branch} from ${baseOf(kind, settings)} and switches to it.`,
    confirm: `Start ${kind}`,
  };
}

/** De bevestiging van een Finish: welke branches er mergen, welke tag er komt en wat er eventueel verdwijnt. */
export function finishText(flow: FlowBranch, branch: string, settings: GitFlowSettings): FlowDialogText {

  if (flow.kind === 'feature' || flow.kind === 'bugfix') {
    return {
      title: `Finish ${flow.kind} ${flow.name}?`,
      message: `Merges ${branch} into ${settings.develop} with a merge commit, and leaves you on ${settings.develop}.\nThe working folder must have no changes.`,
      confirm: 'Finish',
    };
  }

  const tag = settings.versionTag + flow.name;
  const label = flow.kind === 'release' ? 'Release' : 'Hotfix';

  return {
    title: `Finish ${flow.kind} ${flow.name}?`,
    message:
      `1. Merges ${branch} into ${settings.master} with a merge commit.\n` +
      `2. Tags ${settings.master} as ${tag} ("${label} ${flow.name}").\n` +
      `3. Merges ${tag} back into ${settings.develop}, and leaves you on ${settings.develop}.\n` +
      'The working folder must have no changes. If a merge conflicts, it stops there; resolve it and run Finish again to continue.',
    confirm: 'Finish',
  };
}

/** De bevestiging van Initialize: welke sleutels er in de config van de repository komen, en of develop gemaakt wordt. */
export function initText(settings: GitFlowSettings): FlowDialogText {

  const keys = [
    `gitflow.branch.master = ${settings.master}`,
    `gitflow.branch.develop = ${settings.develop}`,
    `gitflow.prefix.feature = ${settings.feature}`,
    `gitflow.prefix.bugfix = ${settings.bugfix}`,
    `gitflow.prefix.release = ${settings.release}`,
    `gitflow.prefix.hotfix = ${settings.hotfix}`,
    `gitflow.prefix.support = ${settings.support}`,
    `gitflow.prefix.versiontag = ${settings.versionTag}`,
  ];
  const develop = settings.developExists ? `${settings.develop} already exists and stays as it is.` : `Also creates the branch ${settings.develop} from ${settings.master}.`;

  return {
    title: 'Set up git flow?',
    message: `Writes these keys to the config of this repository:\n${keys.join('\n')}\n${develop}\nThe app does the work itself; it doesn't run git flow.`,
    confirm: 'Set up git flow',
  };
}

/** Wat Finish deed en wat nog moet, voor de melding bij een conflict. */
export function conflictText(done: string[], remaining: string[]): string {

  const doneText = done.length === 0 ? 'Nothing is done yet.' : `Done: ${done.join('; ')}.`;

  return `${doneText}\nStill to do: ${remaining.join('; ')}.\nResolve the conflicts under Changes and finish the merge, then run Finish again to continue.`;
}
