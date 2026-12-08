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

