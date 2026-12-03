// De tokens staan in SCSS; de testomgeving heeft geen Node-types, maar draait wel in Node.
// @ts-expect-error geen typedefinities voor node:fs in de app
import { readFileSync } from 'node:fs';

import { FileDiff, LineKind } from '../../core/wails/backend';
import { TWO_HUNKS } from '../../testing/diff-fixture';
import { HEAVY_TEST_TIMEOUT } from '../../testing/heavy-spec';
import { MAX_COLORED_LINES, diffTokens, mergePieces } from './diff-syntax';
import { lineSegments } from './word-diff';

type Line = { kind: LineKind; content: string };

function diffOf(path: string, hunks: Line[][]): FileDiff {

  return {
    ...TWO_HUNKS,
    oldPath: path,
    newPath: path,
    hunks: hunks.map((lines) => ({
      header: '@@ -1 +1 @@',
      oldStart: 1,
      oldLines: lines.length,
      newStart: 1,
      newLines: lines.length,
      lines: lines.map((line, i) => ({ ...line, oldNumber: i + 1, newNumber: i + 1, noNewline: false })),
    })),
  };
}

const del = (content: string): Line => ({ kind: LineKind.LineDeleted, content });
const add = (content: string): Line => ({ kind: LineKind.LineAdded, content });
const ctx = (content: string): Line => ({ kind: LineKind.LineContext, content });

describe('diffTokens', () => {
  it('kleurt toegevoegde, verwijderde en ongewijzigde regels naar de taal van het bestand', () => {

    const diff = diffOf('main.go', [[ctx('func main() {'), del('\tx := 60 // oud'), add('\tx := 90 // nieuw'), ctx('}')]]);
    const tokens = diffTokens(diff);

    expect(tokens.get('0:0')?.[0]).toEqual({ text: 'func', kind: 'keyword' });
    expect(tokens.get('0:1')?.some((token) => token.kind === 'number' && token.text === '60')).toBe(true);
    expect(tokens.get('0:2')?.some((token) => token.kind === 'number' && token.text === '90')).toBe(true);
    expect(tokens.get('0:2')?.at(-1)).toEqual({ text: '// nieuw', kind: 'comment' });
  });

  it('neemt de toestand mee binnen een hunk: een opmerking over meer regels blijft opmerking', () => {

    const diff = diffOf('a.ts', [[ctx('/* begin'), del('   het oude'), add('   het nieuwe'), ctx('   einde */ const x = 1;')]]);
    const tokens = diffTokens(diff);

    expect(tokens.get('0:1')).toEqual([{ text: '   het oude', kind: 'comment' }]);
    expect(tokens.get('0:2')).toEqual([{ text: '   het nieuwe', kind: 'comment' }]);
    expect(tokens.get('0:3')?.[0]).toEqual({ text: '   einde */', kind: 'comment' });
  });

  it('kleurt een verwijderde regel niet met de toestand van de nieuwe kant', () => {

    // Aan de oude kant is de string dicht; aan de nieuwe kant opent de toegevoegde regel een backtick.
    const diff = diffOf('a.ts', [[del('const a = 1;'), add('const a = `'), ctx('const b = 2;')]]);
    const tokens = diffTokens(diff);

    expect(tokens.get('0:0')?.map((token) => token.kind)).toContain('number');
    expect(tokens.get('0:2')?.map((token) => token.kind)).toEqual(['string']);
  });

  it('geeft niets voor een taal die de kleurder niet kent', () => {

    expect(diffTokens(diffOf('notes.xyz', [[add('if 1')]])).size).toBe(0);
  });

  it('gebruikt het oude pad bij een verwijderd bestand', () => {

    const diff = { ...diffOf('a.go', [[del('return 1')]]), newPath: '/dev/null' };

    expect(diffTokens(diff).get('0:0')?.[0]).toEqual({ text: 'return', kind: 'keyword' });
  });

  it('kleurt een groot bestand maar tot de grens en blijft snel', () => {

    const lines = Array.from({ length: 50 }, (_, i) => add(`const n${i} = ${i}; // regel`));
    const hunks = Array.from({ length: (MAX_COLORED_LINES * 3) / lines.length }, () => lines);
    const diff = diffOf('big.ts', hunks);
    let tokens = new Map<string, unknown>();
    // De snelste van drie: een hapering van een drukke testmachine (2055 ms in de merge-wachtrij, hier 10 ms) telt zo niet, code
    // die echt traag is wel, want die is dat elke keer.
    let fastest = Infinity;

    for (let attempt = 0; attempt < 3 && fastest >= 2000; attempt++) {
      const started = performance.now();

      tokens = diffTokens(diff);
      fastest = Math.min(fastest, performance.now() - started);
    }

    expect(tokens.size).toBe(MAX_COLORED_LINES);
    expect(tokens.has(`${MAX_COLORED_LINES / lines.length - 1}:49`)).toBe(true);
    expect(tokens.has(`${MAX_COLORED_LINES / lines.length}:0`)).toBe(false);
    expect(fastest).toBeLessThan(2000);
    // Drie pogingen van elk meer dan 2000 ms passen niet in de 5 s van Vitest: dan viel de test om op de tijdgrens, juist op de
    // hapering die hij met die pogingen wil opvangen. De eis aan de snelheid staat hierboven en wordt hier niet ruimer van.
  }, HEAVY_TEST_TIMEOUT);

  it('slaat een hunk met een enorme regel over (geminificeerd)', () => {

    const diff = diffOf('min.js', [[add('var a=' + '1+'.repeat(2000) + '1;')], [add('var b = 2;')]]);
    const tokens = diffTokens(diff);

    expect(tokens.has('0:0')).toBe(false);
    expect(tokens.has('1:0')).toBe(true);
  });
});

describe('mergePieces', () => {
  it('geeft null zonder kleur en zonder woordverschil', () => {

    expect(mergePieces('x = 1', undefined, null)).toBeNull();
  });

  it('houdt de woordmarkering boven de kleur: knipt op de grenzen van allebei', () => {

    const before = diffOf('a.go', [[del('timeout = 60 // oud'), add('timeout = 90 // oud')]]);
    const key = '0:1';
    const pieces = mergePieces('timeout = 90 // oud', diffTokens(before).get(key), lineSegments(before).get(key) ?? null);

    expect(pieces?.map((piece) => piece.text).join('')).toBe('timeout = 90 // oud');
    expect(pieces?.find((piece) => piece.text === '90')).toEqual({ text: '90', kind: 'number', changed: true });
    expect(pieces?.find((piece) => piece.text.startsWith('timeout'))).toEqual({ text: 'timeout = ', kind: '', changed: false });
    expect(pieces?.find((piece) => piece.kind === 'comment')?.changed).toBe(false);
  });

  it('knipt een gewijzigd stuk dat over twee soorten loopt in twee stukken met dezelfde markering', () => {

    const pieces = mergePieces(
      'abcd',
      [{ text: 'ab', kind: 'keyword' }, { text: 'cd', kind: '' }],
      [{ text: 'a', changed: false }, { text: 'bc', changed: true }, { text: 'd', changed: false }],
    );

    expect(pieces).toEqual([
      { text: 'a', kind: 'keyword', changed: false },
      { text: 'b', kind: 'keyword', changed: true },
      { text: 'c', kind: '', changed: true },
      { text: 'd', kind: '', changed: false },
    ]);
  });

  it('valt terug op alleen woordverschil als de kleur niet bij de regel past', () => {

    const pieces = mergePieces('abc', [{ text: 'zz', kind: 'keyword' }], [{ text: 'abc', changed: true }]);

    expect(pieces).toEqual([{ text: 'abc', kind: '', changed: true }]);
  });
});

describe('contrast van de kleuren in de diff', () => {
  const scss = (readFileSync as (path: string, encoding: string) => string)('src/styles/_tokens.scss', 'utf8');
  const themes = { light: block(scss, '$light'), dark: block(scss, '$dark') };

  for (const [name, theme] of Object.entries(themes)) {
    it(`haalt 4,5:1 op elke achtergrond in het ${name === 'light' ? 'lichte' : 'donkere'} thema`, () => {

      const backgrounds: Record<string, number[]> = {
        added: rgb(theme['diff-added-bg']),
        deleted: rgb(theme['diff-deleted-bg']),
        'added word': mixed(theme['success'], theme['diff-added-bg'], 0.32),
        'deleted word': mixed(theme['danger'], theme['diff-deleted-bg'], 0.32),
        plain: rgb(theme['bg']),
        zebra: rgb(theme['bg-subtle']),
        selected: rgb(theme['bg-selected']),
        match: mixed(theme['warning'], theme['bg'], 0.18),
      };

      for (const [background, color] of Object.entries(backgrounds)) {
        for (const kind of ['comment', 'keyword', 'string', 'number']) {
          expect(contrast(rgb(theme[`diff-syntax-${kind}`]), color), `${kind} op ${background}`).toBeGreaterThanOrEqual(4.5);
        }
      }
    });
  }
});

/** De waarden van een Sass-map `$naam: ( sleutel: #kleur, ... );` uit de tokens. */
function block(scss: string, name: string): Record<string, string> {

  const start = scss.indexOf(`${name}: (`);
  const body = scss.slice(start, scss.indexOf(');', start));

  return Object.fromEntries([...body.matchAll(/^\s+([\w-]+): (#[0-9a-fA-F]{6}),/gm)].map((match) => [match[1], match[2]]));
}

function rgb(hex: string): number[] {

  return [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16));
}

/** `front` met de dekking `alpha` over `back`, zoals color-mix(in srgb, front alpha%, transparent) op die achtergrond. */
function mixed(front: string, back: string, alpha: number): number[] {

  const f = rgb(front);
  const b = rgb(back);

  return f.map((value, i) => value * alpha + b[i] * (1 - alpha));
}

function luminance(color: number[]): number {

  const [r, g, b] = color.map((value) => {
    const s = value / 255;

    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
  });

  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

function contrast(a: number[], b: number[]): number {

  const x = luminance(a);
  const y = luminance(b);

  return (Math.max(x, y) + 0.05) / (Math.min(x, y) + 0.05);
}
