import { RefKind } from '../../core/wails/backend';
import { shortHash } from '../../shared/format';

/** Wat er gesleept wordt: de kop van een branch (zijn label) of een commit. */
export type DragSource =
  | { kind: 'branch'; name: string; refKind: RefKind; current: boolean }
  | { kind: 'commit'; hash: string; subject: string; merge: boolean };

/** Waarop het is losgelaten: een lokale branch. */
export interface DropTarget {
  name: string;
  current: boolean;
}

/** Een sleep die op een branch is losgelaten, met de plek van de muis voor het menu. */
export interface GraphDrop {
  source: DragSource;
  target: DropTarget;
  x: number;
  y: number;
}

/** Wat het menu na het loslaten kan doen. */
export type DropAction = 'merge' | 'rebase' | 'cherry-pick';

/** Een regel van het menu na het loslaten. */
export interface DropChoice {
  action: DropAction;
  label: string;
  hint: string;
  disabled: boolean;
}

/** Het label bij de muis tijdens het slepen. */
export function dragLabel(source: DragSource): string {

  return source.kind === 'branch' ? source.name : `${shortHash(source.hash)} ${source.subject}`;
}

/** Kan dit als doel? Alleen een lokale branch, en niet de branch die je sleept. */
export function isDropTarget(source: DragSource, name: string, refKind: RefKind): boolean {

  return refKind === RefKind.RefBranch && !(source.kind === 'branch' && source.name === name && source.refKind === RefKind.RefBranch);
}

/**
 * De keuzes in het menu na het loslaten. Een merge van A in B en een cherry-pick op B gebeuren op B, dus staat B niet
 * uitgecheckt, dan wisselt de app er eerst naartoe. Een rebase van A op B gebeurt op A: A moet uitgecheckt zijn, en
 * is dus een lokale branch.
 */
export function dropChoices(drop: GraphDrop, busy = false): DropChoice[] {

  const choices = baseChoices(drop);

  return busy ? choices.map((choice) => ({ ...choice, disabled: true, hint: 'Another operation is running' })) : choices;
}

function baseChoices(drop: GraphDrop): DropChoice[] {

  const { source, target } = drop;
  const switchTarget = target.current ? '' : `The app switches to ${target.name} first.`;

  if (source.kind === 'commit') {
    const hash = shortHash(source.hash);

    return [
      {
        action: 'cherry-pick',
        label: `Cherry-pick ${hash} onto ${target.name}`,
        hint: source.merge ? 'A merge commit cannot be cherry-picked' : switchTarget || 'Add these changes as a new commit',
        disabled: source.merge,
      },
    ];
  }

  const local = source.refKind === RefKind.RefBranch;

  return [
    { action: 'merge', label: `Merge ${source.name} into ${target.name}`, hint: switchTarget || 'You confirm the merge next', disabled: false },
    {
      action: 'rebase',
      label: `Rebase ${source.name} onto ${target.name}`,
      hint: !local ? `${source.name} is a remote branch; rebase a local branch` : source.current ? 'You confirm the rebase next' : `The app switches to ${source.name} first.`,
      disabled: !local,
    },
  ];
}
