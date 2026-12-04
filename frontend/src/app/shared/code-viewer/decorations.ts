import type * as Monaco from 'monaco-editor/editor/editor.api';

/** De klasse van een regel die "Find in this file" vond; de opmaak staat bij `CodeViewer`. */
export const MATCH_CLASS = 'code-viewer__match';

/**
 * De gevonden regels als decorations van Monaco, in volgorde van het bestand. `found` telt vanaf 0, zoals een lijst; Monaco
 * telt regels vanaf 1.
 */
export function matchDecorations(found: ReadonlySet<number>): Monaco.editor.IModelDeltaDecoration[] {

  return [...found]
    .sort((a, b) => a - b)
    .map((index) => ({
      range: { startLineNumber: index + 1, startColumn: 1, endLineNumber: index + 1, endColumn: 1 },
      // De hele regel, ook het regelnummer ervoor.
      options: { isWholeLine: true, className: MATCH_CLASS, marginClassName: MATCH_CLASS },
    }));
}
