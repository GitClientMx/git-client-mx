/** Woorden die vóór een '(' staan maar geen naam van een functie zijn, zoals `import (` in Go. */
const KEYWORDS = new Set([
  'func', 'function', 'def', 'fn', 'sub', 'if', 'for', 'while', 'switch', 'catch', 'return', 'new', 'async', 'await', 'typeof', 'sizeof',
  'import', 'var', 'const', 'let', 'require', 'include',
]);

/** Een declaratie zonder haakjes: een klasse, struct, type of module, met de naam erachter. */
const DECLARATION = /\b(?:class|struct|interface|type|enum|impl|trait|module|namespace|object)\s+([A-Za-z_$][\w$]*)/;

/**
 * De naam in de kopregel van een functie, om te tonen: het eerste woord vóór een '(' dat geen
 * trefwoord is ("func (s *T) Blame(ctx …" geeft "Blame"), of de naam van een klasse of type.
 * `null` als de regel er niet zo uitziet.
 */
export function functionName(line: string): string | null {

  for (const match of line.matchAll(/([A-Za-z_$][\w$]*)\s*\(/g)) {
    if (!KEYWORDS.has(match[1])) {
      return match[1];
    }
  }

  return DECLARATION.exec(line)?.[1] ?? null;
}

/**
 * Zoekt vanaf regel `index` (vanaf 0) omhoog de eerste regel die git standaard als kopregel van
 * een functie ziet: hij begint met een letter, `_` of `$`. Is dat een functie of declaratie, dan
 * die regel; is het iets anders (zoals `import (` of `var x = 1`), dan `null`: de regel staat in
 * geen functie. `undefined` als er boven index geen kopregel is.
 *
 * Een diff-driver uit `.gitattributes` kan andere kopregels kiezen; vindt git de functie dan niet,
 * dan meldt het dat.
 */
export function functionLineAt(lines: readonly string[], index: number): string | null | undefined {

  for (let i = Math.min(index, lines.length - 1); i >= 0; i--) {
    const line = lines[i];

    if (/^[A-Za-z_$]/.test(line)) {
      return functionName(line) === null ? null : line.trimEnd();
    }
  }

  return undefined;
}

/** De kopregel van de functie waar regel `index` in staat (zie functionLineAt); `null` als die er niet is. */
export function functionLineAbove(lines: readonly string[], index: number): string | null {

  return functionLineAt(lines, index) ?? null;
}
