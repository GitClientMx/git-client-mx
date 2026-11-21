import { describe, expect, it } from 'vitest';

import { Token, canHighlight, highlight } from './highlight';

/** De stukken van een regel als `soort:tekst`, zonder het gewone: zo zie je wat er kleur krijgt. */
function colours(line: Token[]): string[] {

  return line.filter((token) => token.kind !== '').map((token) => `${token.kind}:${token.text}`);
}

function joined(line: Token[]): string {

  return line.map((token) => token.text).join('');
}

describe('highlight', () => {

  it('colours keywords, strings, numbers and comments of Go', () => {
    const lines = highlight('func main() {\n\tx := "a\\"b" // klaar\n\treturn 0x1F\n}\n', 'cmd/main.go');

    expect(colours(lines[0])).toEqual(['keyword:func']);
    expect(colours(lines[1])).toEqual(['string:"a\\"b"', 'comment:// klaar']);
    expect(colours(lines[2])).toEqual(['keyword:return', 'number:0x1F']);
    expect(lines).toHaveLength(4);
  });

  it('keeps every line exactly as it was, so nothing is lost or added', () => {
    const source = 'const a = `een\ntwee ${x}`;\n/* blok\n   over regels */\nlet b = 1.5; // c\n\n';
    const lines = highlight(source, 'a.ts');

    expect(lines.map(joined)).toEqual(source.replace(/\n$/, '').split('\n'));
  });

  it('carries a comment and a template string over several lines', () => {
    const lines = highlight('/* a\nb */ x\n`p\nq` y', 'a.ts');

    expect(colours(lines[0])).toEqual(['comment:/* a']);
    expect(colours(lines[1])).toEqual(['comment:b */']);
    expect(colours(lines[2])).toEqual(['string:`p']);
    expect(colours(lines[3])).toEqual(['string:q`']);
  });

  it('does not let a quote that never closes eat the rest of the file', () => {
    const lines = highlight("let a = 'open\nlet b = 2", 'a.js');

    expect(colours(lines[0])).toEqual(['keyword:let', "string:'open"]);
    expect(colours(lines[1])).toEqual(['keyword:let', 'number:2']);
  });

  it('does not take the digits inside a name for a number, nor a keyword inside a longer word', () => {
    const lines = highlight('const x2 = format1 + interfaces', 'a.ts');

    expect(colours(lines[0])).toEqual(['keyword:const']);
  });

  it('knows Python docstrings, hash comments and Rust lifetimes', () => {
    expect(colours(highlight('def f():\n    """doc\n    meer"""\n    # x', 'a.py')[2])).toEqual(['string:    meer"""']);
    expect(colours(highlight('x = 1  # een', 'a.py')[0])).toEqual(['number:1', 'comment:# een']);
    expect(colours(highlight("fn f<'a>(x: &'a str) {}", 'a.rs')[0])).toEqual(['keyword:fn']);
  });

  it('reads SQL keywords in any case', () => {
    expect(colours(highlight('SELECT a FROM t -- x', 'q.sql')[0])).toEqual(['keyword:SELECT', 'keyword:FROM', 'comment:-- x']);
  });

  it('leaves a file it does not know as plain text, line by line', () => {
    const lines = highlight('een\ntwee\n', 'notes.xyz');

    expect(lines).toEqual([[{ text: 'een', kind: '' }], [{ text: 'twee', kind: '' }]]);
    expect(canHighlight('notes.xyz')).toBe(false);
    expect(canHighlight('src/Main.GO')).toBe(true);
    expect(canHighlight('Dockerfile')).toBe(true);
  });

  it('gives no lines for an empty file', () => {
    expect(highlight('', 'a.go')).toEqual([]);
    expect(highlight('', 'a.xyz')).toEqual([]);
  });
});
