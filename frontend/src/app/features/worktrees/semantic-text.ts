import { SemanticWarning } from '../../core/wails/backend';

/** De naam van de andere agent in een paar, gezien vanaf de worktree op `path`. */
export function otherAgent(warning: SemanticWarning, path: string): string {

  return warning.first.path === path ? warning.second.name : warning.first.name;
}

/** De kop van een waarschuwing: "one and two cannot build together". */
export function semanticTitle(warning: SemanticWarning): string {

  return `${warning.first.name} and ${warning.second.name} cannot build together`;
}

/** Kort voor in de lijst, gezien vanaf de worktree op `path`: "Cannot build together with two". */
export function semanticShort(warning: SemanticWarning, path: string): string {

  return `Cannot build together with ${otherAgent(warning, path)}`;
}

/** Wat de knop van de controle zegt: of er een commando is, en hoeveel paren er onder controle staan. */
export function semanticStatus(command: string, pairs: number, checking: boolean, skipped: number): string {

  if (command === '') {
    return 'No build check';
  }

  const state = checking ? 'Checking' : 'Checked';
  const pairText = pairs === 1 ? '1 pair' : `${pairs} pairs`;
  const extra = skipped > 0 ? `, ${skipped} not checked` : '';

  return `${state} ${pairText}${extra}`;
}
