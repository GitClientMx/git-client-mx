import type * as Monaco from 'monaco-editor/editor/editor.api';

/** Maakt van `#rgb`, `#rgba`, `#rrggbb` of `#rrggbbaa` de lange vorm die Monaco wil; iets anders is `null`. */
export function hexColor(value: string): string | null {

  const hex = /^#([0-9a-f]{3,4}|[0-9a-f]{6}|[0-9a-f]{8})$/i.exec(value.trim())?.[1];

  if (hex === undefined) {
    return null;
  }

  return '#' + (hex.length < 6 ? [...hex].map((digit) => digit + digit).join('') : hex);
}

/**
 * Het thema van Monaco uit de CSS-tokens van de app. Monaco kent geen `var(--…)`, dus de waarden worden hier uitgelezen, en bij
 * een ander thema opnieuw. `read` geeft de waarde van een custom property zoals die nu geldt.
 *
 * Alleen de soorten hieronder krijgen kleur (`inherit: false`): anders brengt het basisthema van Monaco
 * zijn eigen kleuren mee die niet bij de app horen.
 */
export function viewerTheme(read: (name: string) => string, dark: boolean): Monaco.editor.IStandaloneThemeData {

  const color = (name: string): string | null => hexColor(read(name));
  const text = color('--color-text');
  const background = color('--color-bg');
  const muted = color('--color-text-muted');
  const accent = color('--color-accent');

  // Een kleur die ontbreekt, laat Monaco bij zijn eigen waarde.
  const colors = Object.fromEntries(
    Object.entries({
      'editor.background': background,
      'editor.foreground': text,
      'editorGutter.background': background,
      'editorLineNumber.foreground': muted,
      'editorLineNumber.activeForeground': text,
      'editorCursor.foreground': accent,
      'editor.selectionBackground': accent === null ? null : accent.slice(0, 7) + '40',
      'editor.inactiveSelectionBackground': accent === null ? null : accent.slice(0, 7) + '26',
      'editor.lineHighlightBorder': '#00000000',
      'editorGutter.foldingControlForeground': muted,
      focusBorder: accent,
      // Monaco kleurt haakjes per diepte, los van de regels hieronder; hier zijn het gewone tekens. De editor-optie
      // `bracketPairColorization` alleen deed het in de app niet.
      ...Object.fromEntries([1, 2, 3, 4, 5, 6].map((depth) => [`editorBracketHighlight.foreground${depth}`, text])),
    }).filter((entry): entry is [string, string] => entry[1] !== null),
  );

  const rule = (token: string, name: string, fontStyle = ''): Monaco.editor.ITokenThemeRule[] => {

    const foreground = color(name);

    // Regels willen de kleur zonder #.
    return foreground === null ? [] : [{ token, foreground: foreground.slice(1), fontStyle }];
  };

  return {
    base: dark ? 'vs-dark' : 'vs',
    inherit: false,
    rules: [
      ...rule('', '--color-text'),
      ...rule('comment', '--color-text-muted', 'italic'),
      ...rule('string', '--color-syntax-string'),
      // Een waarde van een attribuut in HTML en XML is ook tekst.
      ...rule('attribute.value', '--color-syntax-string'),
      ...rule('regexp', '--color-syntax-string'),
      ...rule('constant', '--color-syntax-number'),
      ...rule('type', '--color-syntax-type'),
      ...rule('variable', '--color-syntax-type'),
      ...rule('predefined', '--color-syntax-type'),
      ...rule('tag', '--color-syntax-tag'),
      ...rule('metatag', '--color-syntax-tag'),
      ...rule('attribute.name', '--color-syntax-attribute'),
      ...rule('annotation', '--color-syntax-attribute'),
      // De namen in JSON; de waarden vallen onder `string`.
      ...rule('string.key', '--color-syntax-attribute'),
      ...rule('number', '--color-syntax-number'),
      ...rule('keyword', '--color-syntax-keyword', 'bold'),
    ],
    colors,
  };
}
