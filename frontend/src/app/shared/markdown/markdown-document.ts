import { Token as MarkedToken, Tokens, lexer } from 'marked';

import { Token as CodeToken, canHighlight, highlight } from '../syntax/highlight';

/** Een stuk tekst binnen een alinea, kopje, lijstpunt of tabelcel. */
export type DocInline =
  | { kind: 'text'; text: string }
  | { kind: 'code'; text: string }
  | { kind: 'strong' | 'em' | 'del'; children: DocInline[] }
  | { kind: 'link'; href: string; title: string; children: DocInline[] }
  | { kind: 'image'; src: string; alt: string; title: string }
  | { kind: 'break' };

/** Een punt van een lijst; een taak heeft een vinkje. */
export interface DocListItem {
  task: boolean;
  checked: boolean;
  blocks: DocBlock[];
}

/** Hoe een kolom van een tabel uitlijnt; leeg is de standaard. */
export type DocAlign = '' | 'left' | 'center' | 'right';

/** Een blok van een Markdown-document. */
export type DocBlock =
  | { kind: 'heading'; depth: number; anchor: string; inline: DocInline[] }
  | { kind: 'paragraph' | 'plain'; inline: DocInline[] }
  | { kind: 'code'; lines: CodeToken[][] }
  | { kind: 'quote'; blocks: DocBlock[] }
  | { kind: 'list'; ordered: boolean; start: number; items: DocListItem[] }
  | { kind: 'table'; align: DocAlign[]; header: DocInline[][]; rows: DocInline[][][] }
  | { kind: 'rule' }
  | { kind: 'html'; text: string };

/**
 * Leest een heel Markdown-bestand (GitHub Flavored Markdown) met de lexer van marked, en maakt er gewone gegevens van die
 * een template als elementen neerzet. Er komt nergens HTML uit de tekst in de pagina: HTML in een blok blijft als bron
 * zichtbaar, en van HTML binnen een regel telt alleen `<br>`; van andere tags blijft alleen de tekst ertussen.
 */
export function parseDocument(text: string): DocBlock[] {

  const anchors = new Map<string, number>();

  return blocksOf(lexer(text), anchors);
}

function blocksOf(tokens: readonly MarkedToken[], anchors: Map<string, number>): DocBlock[] {

  const blocks: DocBlock[] = [];

  for (const token of tokens) {
    const block = blockOf(token, anchors);

    if (block !== null) {
      blocks.push(block);
    }
  }

  return blocks;
}

function blockOf(token: MarkedToken, anchors: Map<string, number>): DocBlock | null {

  switch (token.type) {
    case 'heading': {
      const heading = token as Tokens.Heading;
      const inline = inlineOf(heading.tokens);

      return { kind: 'heading', depth: heading.depth, anchor: uniqueAnchor(plainText(inline), anchors), inline };
    }

    case 'paragraph':
      return { kind: 'paragraph', inline: inlineOf((token as Tokens.Paragraph).tokens) };
    case 'text': {
      // Tekst als blok staat in een lijstpunt zonder lege regels: geen alinea, dus zonder ruimte eromheen.
      const text = token as Tokens.Text;

      return { kind: 'plain', inline: text.tokens === undefined ? [{ kind: 'text', text: decodeEntities(text.text) }] : inlineOf(text.tokens) };
    }

    case 'code': {
      const code = token as Tokens.Code;
      const language = (code.lang ?? '').trim().split(/\s+/)[0];
      const path = `snippet.${language}`;

      return { kind: 'code', lines: language !== '' && canHighlight(path) ? highlight(code.text, path) : code.text.split('\n').map((line) => [{ text: line, kind: '' }]) };
    }

    case 'blockquote':
      return { kind: 'quote', blocks: blocksOf((token as Tokens.Blockquote).tokens, anchors) };
    case 'list': {
      const list = token as Tokens.List;
      const items = list.items.map((item) => ({
        task: item.task,
        checked: item.checked === true,
        blocks: blocksOf(item.tokens.filter((part) => part.type !== 'checkbox'), anchors),
      }));

      return { kind: 'list', ordered: list.ordered, start: typeof list.start === 'number' ? list.start : 1, items };
    }

    case 'table': {
      const table = token as Tokens.Table;

      return {
        kind: 'table',
        align: table.align.map((align) => align ?? ''),
        header: table.header.map((cell) => inlineOf(cell.tokens)),
        rows: table.rows.map((row) => row.map((cell) => inlineOf(cell.tokens))),
      };
    }

    case 'hr':
      return { kind: 'rule' };
    case 'html':
      return { kind: 'html', text: (token as Tokens.HTML).text.replace(/\n+$/, '') };
    default:
      // Lege regels en linkdefinities (`[naam]: url`) laten zelf niets zien.
      return null;
  }
}


function inlineOf(tokens: readonly MarkedToken[] | undefined): DocInline[] {

  const parts: DocInline[] = [];

  for (const part of (tokens ?? []).flatMap(inlineParts)) {
    const last = parts.at(-1);

    // Aan elkaar, zodat de template niet om elk escape-teken een eigen stuk zet.
    if (part.kind === 'text' && last?.kind === 'text') {
      last.text += part.text;
    } else {
      parts.push(part);
    }
  }

  return parts;
}

function inlineParts(token: MarkedToken): DocInline[] {

  switch (token.type) {
    case 'text': {
      const text = token as Tokens.Text;

      // Tekst kan zelf weer stukken hebben; dan tellen die.
      return text.tokens !== undefined && text.tokens.length > 0 ? inlineOf(text.tokens) : [{ kind: 'text', text: decodeEntities(text.text) }];
    }

    case 'escape':
      return [{ kind: 'text', text: decodeEntities((token as Tokens.Escape).text) }];
    case 'codespan':
      return [{ kind: 'code', text: (token as Tokens.Codespan).text }];
    case 'strong':
    case 'em':
    case 'del':
      return [{ kind: token.type, children: inlineOf((token as Tokens.Strong | Tokens.Em | Tokens.Del).tokens) }];
    case 'link': {
      const link = token as Tokens.Link;

      return [{ kind: 'link', href: link.href, title: link.title ?? '', children: inlineOf(link.tokens) }];
    }

    case 'image': {
      const image = token as Tokens.Image;

      return [{ kind: 'image', src: image.href, alt: decodeEntities(image.text), title: image.title ?? '' }];
    }

    case 'br':
      return [{ kind: 'break' }];
    case 'html':
      return /^<br\s*\/?>$/i.test((token as Tokens.Tag).text.trim()) ? [{ kind: 'break' }] : [];
    default:
      return [];
  }
}

/** De tekst van een kopje zonder opmaak, voor zijn anker. */
function plainText(parts: readonly DocInline[]): string {

  return parts
    .map((part) => {
      switch (part.kind) {
        case 'text':
        case 'code':
          return part.text;
        case 'image':
          return part.alt;
        case 'break':
          return ' ';
        default:
          return plainText(part.children);
      }
    })
    .join('');
}

/**
 * Het anker van een kopje zoals GitHub het maakt, zodat `[zie](#mijn-kopje)` uit een README hier ook werkt: kleine letters,
 * leestekens weg, spaties worden streepjes. Een tweede kopje met dezelfde tekst krijgt `-1`, een derde `-2`.
 */
export function anchorOf(text: string): string {

  return text
    .trim()
    .toLowerCase()
    .replace(/[^\p{L}\p{N}\s_-]/gu, '')
    .replace(/\s/g, '-');
}

function uniqueAnchor(text: string, anchors: Map<string, number>): string {

  const anchor = anchorOf(text);
  const seen = anchors.get(anchor) ?? 0;

  anchors.set(anchor, seen + 1);

  return seen === 0 ? anchor : `${anchor}-${seen}`;
}

const NAMED: Readonly<Record<string, string>> = {
  amp: '&',
  lt: '<',
  gt: '>',
  quot: '"',
  apos: "'",
  nbsp: ' ',
  copy: '©',
  reg: '®',
  trade: '™',
  hellip: '…',
  mdash: '—',
  ndash: '–',
  laquo: '«',
  raquo: '»',
  middot: '·',
  times: '×',
  rarr: '→',
  larr: '←',
};

/**
 * Zet tekens als `&amp;` en `&#169;` om naar wat ze zijn: marked laat ze in de tekst staan, voor een browser die HTML
 * leest. Zonder DOM, zodat er niets uit de tekst als HTML gelezen wordt. Een naam die hier niet staat, blijft zoals hij was.
 */
export function decodeEntities(text: string): string {

  if (!text.includes('&')) {
    return text;
  }

  return text.replace(/&(#x[0-9a-f]{1,6}|#[0-9]{1,7}|[a-z]{2,8});/gi, (whole: string, name: string) => {
    if (name.startsWith('#')) {
      const code = name[1] === 'x' || name[1] === 'X' ? parseInt(name.slice(2), 16) : parseInt(name.slice(1), 10);

      return code > 0 && code <= 0x10ffff ? String.fromCodePoint(code) : whole;
    }

    return NAMED[name.toLowerCase()] ?? whole;
  });
}

/** Waar een link in een Markdown-bestand heen gaat. */
export type LinkTarget =
  | { kind: 'anchor'; anchor: string }
  | { kind: 'web'; url: string }
  | { kind: 'repository'; path: string; directory: boolean; anchor: string }
  | { kind: 'other' };

/**
 * Leest het doel van een link in het bestand `from`: een kopje in hetzelfde document, een webadres, of een pad in de
 * repository. Een relatief pad gaat uit van de map van `from`, een pad met `/` ervoor van de root. Wat buiten de repository
 * uitkomt, of een ander schema heeft (`mailto:`, `javascript:`), is `other`.
 */
export function linkTarget(href: string, from: string): LinkTarget {

  const trimmed = href.trim();

  if (trimmed.startsWith('#')) {
    return { kind: 'anchor', anchor: safeDecode(trimmed.slice(1)) };
  }

  if (/^https?:\/\//i.test(trimmed)) {
    return { kind: 'web', url: trimmed };
  }

  if (/^[a-z][a-z0-9+.-]*:/i.test(trimmed) || trimmed.startsWith('//')) {
    return { kind: 'other' };
  }

  const hash = trimmed.indexOf('#');
  const anchor = hash < 0 ? '' : safeDecode(trimmed.slice(hash + 1));
  const location = (hash < 0 ? trimmed : trimmed.slice(0, hash)).split('?')[0];
  const path = repositoryPath(safeDecode(location), from);

  if (path === null) {
    return { kind: 'other' };
  }

  return { kind: 'repository', path, directory: location === '' ? false : location.endsWith('/') || path === '', anchor };
}

/**
 * Het pad in de repository van `relative` vanuit het bestand `from`; null als het boven de root uitkomt. Een leeg pad is
 * het bestand zelf.
 */
export function repositoryPath(relative: string, from: string): string | null {

  if (relative === '') {
    return from;
  }

  const parts = relative.startsWith('/') ? [] : from.split('/').slice(0, -1);

  for (const part of relative.split('/')) {
    if (part === '' || part === '.') {
      continue;
    }

    if (part === '..') {
      if (parts.length === 0) {
        return null;
      }

      parts.pop();
    } else {
      parts.push(part);
    }
  }

  return parts.join('/');
}

function safeDecode(text: string): string {

  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}
