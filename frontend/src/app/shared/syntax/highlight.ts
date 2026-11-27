/** Wat voor soort tekst een stuk code is; leeg is gewone code, die geen kleur krijgt. */
export type TokenKind = '' | 'comment' | 'string' | 'number' | 'keyword';

/** Een stuk van één regel met zijn soort. */
export interface Token {
  text: string;
  kind: TokenKind;
}

/**
 * Hoe een taal eruitziet voor de kleurder: geen grammatica, alleen wat je aan de kleur wilt zien (commentaar, tekst,
 * getallen, sleutelwoorden). Dat is voor het lezen van een bestand in de Browse-weergave genoeg, en het kost geen
 * bibliotheek.
 */
interface Language {
  /** Begin van commentaar tot het einde van de regel. */
  lineComments: string[];
  /** Begin en einde van commentaar over meer regels. */
  blockComments?: [string, string][];
  /** Tekens die een tekst openen en sluiten, op één regel. */
  quotes: string[];
  /** Tekst die over meer regels loopt: een backtick, of drie aanhalingstekens. */
  multiline?: string[];
  keywords: ReadonlySet<string>;
  /** Of `true`, `False` en `NULL` hoofdletterongevoelig tellen (SQL). */
  ignoreCase?: boolean;
}

const words = (...lists: string[]): ReadonlySet<string> => new Set(lists.join(' ').split(/\s+/).filter((word) => word !== ''));

const C_LIKE = {
  lineComments: ['//'],
  blockComments: [['/*', '*/']] as [string, string][],
  quotes: ['"', "'"],
};

const GO = words(
  'break case chan const continue default defer else fallthrough for func go goto if import interface map package range ',
  'return select struct switch type var true false nil iota',
);
const JS = words(
  'abstract as async await break case catch class const continue debugger default delete do else enum export extends ',
  'finally for from function get if implements import in instanceof interface let new of private protected public readonly ',
  'return set static super switch this throw try type typeof var void while with yield true false null undefined',
);
const PYTHON = words(
  'and as assert async await break class continue def del elif else except finally for from global if import in is lambda ',
  'nonlocal not or pass raise return try while with yield True False None self',
);
const RUST = words(
  'as async await break const continue crate dyn else enum extern fn for if impl in let loop match mod move mut pub ref ',
  'return self Self static struct super trait type unsafe use where while true false',
);
const JAVA = words(
  'abstract async await break case catch class const continue default do else enum extends final finally for foreach fun ',
  'goto if implements import in instanceof interface internal is namespace new null object override package private ',
  'protected public readonly return sealed static struct super switch this throw throws try typeof using val var virtual ',
  'void volatile when while yield true false',
);
const C = words(
  'auto break case char const continue default do double else enum extern float for goto if inline int long register ',
  'return short signed sizeof static struct switch typedef union unsigned void volatile while class namespace new delete ',
  'template typename public private protected virtual override nullptr true false using',
);
const SHELL = words(
  'if then else elif fi for while until do done case esac in function return exit break continue local export readonly set ',
  'unset true false echo cd',
);
const SQL = words(
  'select from where and or not in is null as join left right inner outer on group by order having limit offset insert ',
  'into values update set delete create table alter drop index primary key foreign references default unique distinct ',
  'union all case when then else end true false',
);
const CSS = words('important and or not from to');
const PHP = words(
  'abstract and as break case catch class const continue default do echo else elseif extends final finally for foreach ',
  'function if implements include interface namespace new null or private protected public require return static switch ',
  'this throw trait try use var while true false',
);
const RUBY = words(
  'alias and begin break case class def defined do else elsif end ensure false for if in module next nil not or redo ',
  'rescue retry return self super then true undef unless until when while yield',
);
const NONE = words('');
const JSON_WORDS = words('true false null');
const YAML = words('true false null yes no on off');

const LANGUAGES: Record<string, Language> = {
  go: { ...C_LIKE, multiline: ['`'], keywords: GO },
  ts: { ...C_LIKE, multiline: ['`'], keywords: JS },
  js: { ...C_LIKE, multiline: ['`'], keywords: JS },
  json: { lineComments: [], quotes: ['"'], keywords: JSON_WORDS },
  py: { lineComments: ['#'], quotes: ['"', "'"], multiline: ['"""', "'''"], keywords: PYTHON },
  // Een aanhalingsteken in Rust kan ook een levensduur zijn ('a): alleen de dubbele tekst kleuren.
  rs: { lineComments: ['//'], blockComments: [['/*', '*/']], quotes: ['"'], keywords: RUST },
  java: { ...C_LIKE, keywords: JAVA },
  c: { ...C_LIKE, keywords: C },
  css: { lineComments: ['//'], blockComments: [['/*', '*/']], quotes: ['"', "'"], keywords: CSS },
  html: { lineComments: [], blockComments: [['<!--', '-->']], quotes: ['"', "'"], keywords: NONE },
  sh: { lineComments: ['#'], quotes: ['"', "'"], keywords: SHELL },
  ps1: { lineComments: ['#'], blockComments: [['<#', '#>']], quotes: ['"', "'"], keywords: SHELL },
  yaml: { lineComments: ['#'], quotes: ['"', "'"], keywords: YAML },
  sql: { lineComments: ['--'], blockComments: [['/*', '*/']], quotes: ["'", '"'], keywords: SQL, ignoreCase: true },
  php: { lineComments: ['//', '#'], blockComments: [['/*', '*/']], quotes: ['"', "'"], keywords: PHP },
  rb: { lineComments: ['#'], quotes: ['"', "'"], keywords: RUBY },
};

/** Welke taal bij welke extensie hoort; wat hier niet staat, blijft gewone tekst. */
const EXTENSIONS: Record<string, string> = {
  go: 'go',
  ts: 'ts', tsx: 'ts', mts: 'ts', cts: 'ts', js: 'js', jsx: 'js', mjs: 'js', cjs: 'js',
  json: 'json', jsonc: 'json', webmanifest: 'json',
  py: 'py',
  rs: 'rs',
  java: 'java', kt: 'java', kts: 'java', cs: 'java', scala: 'java', swift: 'java', dart: 'java',
  c: 'c', h: 'c', cc: 'c', cpp: 'c', cxx: 'c', hpp: 'c', hh: 'c',
  css: 'css', scss: 'css', less: 'css',
  html: 'html', htm: 'html', xml: 'html', svg: 'html', vue: 'html',
  sh: 'sh', bash: 'sh', zsh: 'sh', toml: 'sh', ini: 'sh', conf: 'sh', env: 'sh',
  ps1: 'ps1', psm1: 'ps1',
  yml: 'yaml', yaml: 'yaml',
  sql: 'sql',
  php: 'php',
  rb: 'rb',
};

/** Een bestand zonder extensie waarvan de naam de taal zegt. */
const NAMES: Record<string, string> = {
  dockerfile: 'sh',
  makefile: 'sh',
  '.gitignore': 'sh',
  '.gitattributes': 'sh',
  '.editorconfig': 'sh',
};

/** De taal van een bestand, of `null` als de kleurder die niet kent. */
function languageOf(path: string): Language | null {

  const name = (path.split('/').pop() ?? '').toLowerCase();
  const dot = name.lastIndexOf('.');
  const key = NAMES[name] ?? (dot > 0 ? EXTENSIONS[name.slice(dot + 1)] : undefined);

  return key === undefined ? null : LANGUAGES[key];
}

/** Of de kleurder een bestand met dit pad kent; anders komt het ongekleurd in beeld. */
export function canHighlight(path: string): boolean {

  return languageOf(path) !== null;
}

const IDENTIFIER_START = /[A-Za-z_$]/;
const IDENTIFIER = /[\w$]/;
const NUMBER_START = /[0-9]/;
const NUMBER_PART = /[\w.]/;

/**
 * Deelt `text` van het bestand `path` op in regels van stukken met een soort. De uitkomst zet de tekst terug zoals hij was:
 * achter elkaar geplakt zijn de stukken van een regel die regel. Een bestand dat de kleurder niet kent, geeft per regel één
 * stuk zonder soort.
 */
export function highlight(text: string, path: string): Token[][] {

  const language = languageOf(path);
  const lines = text === '' ? [] : text.replace(/\n$/, '').split('\n');

  if (lines.length === 0) {

    return [];
  }

  if (language === null) {

    return lines.map((line) => [{ text: line, kind: '' }]);
  }

  return splitLines(scan(lines.join('\n'), language));
}

/**
 * Zoals `highlight`, voor de regels van één stuk (een hunk van een diff, of een bestand): de toestand loopt door van regel
 * tot regel, dus een tekst of opmerking over meer regels blijft binnen het stuk één stuk. Een lege regel aan het eind blijft
 * een regel. Een bestand dat de kleurder niet kent, geeft per regel één stuk zonder soort.
 */
export function highlightLines(lines: readonly string[], path: string): Token[][] {

  const language = languageOf(path);

  if (language === null) {

    return lines.map((line) => (line === '' ? [] : [{ text: line, kind: '' }]));
  }

  return splitLines(scan(lines.join('\n'), language));
}

/** Loopt over de tekst en geeft stukken, waarvan een stuk (commentaar, tekst) over meer regels kan lopen. */
function scan(text: string, language: Language): Token[] {

  const tokens: Token[] = [];
  let plain = '';
  let index = 0;

  const flush = (): void => {

    if (plain !== '') {
      tokens.push({ text: plain, kind: '' });
      plain = '';
    }
  };
  const push = (end: number, kind: TokenKind): void => {

    flush();
    tokens.push({ text: text.slice(index, end), kind });
    index = end;
  };

  while (index < text.length) {
    const char = text[index];

    const lineComment = language.lineComments.find((open) => text.startsWith(open, index));
    const block = language.blockComments?.find(([open]) => text.startsWith(open, index));
    const multi = language.multiline?.find((open) => text.startsWith(open, index));

    if (lineComment !== undefined) {
      push(endOfLine(text, index), 'comment');
    } else if (block !== undefined) {
      const close = text.indexOf(block[1], index + block[0].length);

      push(close < 0 ? text.length : close + block[1].length, 'comment');
    } else if (multi !== undefined) {
      push(endOfString(text, index + multi.length, multi, false), 'string');
    } else if (language.quotes.includes(char)) {
      push(endOfString(text, index + 1, char, true), 'string');
    } else if (NUMBER_START.test(char) && !IDENTIFIER.test(text[index - 1] ?? ' ')) {
      let end = index + 1;

      while (end < text.length && NUMBER_PART.test(text[end])) {
        end++;
      }

      push(end, 'number');
    } else if (IDENTIFIER_START.test(char)) {
      let end = index + 1;

      while (end < text.length && IDENTIFIER.test(text[end])) {
        end++;
      }

      const word = text.slice(index, end);
      const known = language.keywords.has(language.ignoreCase === true ? word.toLowerCase() : word);

      if (known) {
        push(end, 'keyword');
      } else {
        plain += word;
        index = end;
      }
    } else {
      plain += char;
      index++;
    }
  }

  flush();

  return tokens;
}

function endOfLine(text: string, from: number): number {

  const end = text.indexOf('\n', from);

  return end < 0 ? text.length : end;
}

/**
 * Waar de tekst eindigt die op `from` begon (na het openen): na het sluitteken, met een backslash als ontsnapping. Een tekst
 * op één regel (`singleLine`) eindigt uiterlijk aan het einde van die regel: een aanhalingsteken dat niet sluit, mag de rest
 * van het bestand niet opeten.
 */
function endOfString(text: string, from: number, close: string, singleLine: boolean): number {

  let index = from;

  while (index < text.length) {
    if (text[index] === '\\') {
      index += 2;
    } else if (text.startsWith(close, index)) {

      return index + close.length;
    } else if (singleLine && text[index] === '\n') {

      return index;
    } else {
      index++;
    }
  }

  return text.length;
}

/** Knipt stukken met een regeleinde erin in stukken per regel, met dezelfde soort. */
function splitLines(tokens: Token[]): Token[][] {

  const lines: Token[][] = [[]];

  for (const token of tokens) {
    const parts = token.text.split('\n');

    parts.forEach((part, position) => {

      if (position > 0) {
        lines.push([]);
      }

      if (part !== '') {
        lines[lines.length - 1].push({ text: part, kind: token.kind });
      }
    });
  }

  return lines;
}
