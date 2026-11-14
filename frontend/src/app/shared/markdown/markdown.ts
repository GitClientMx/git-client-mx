import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** Een stuk tekst binnen een alinea of lijstpunt. */
export interface Inline {
  kind: 'text' | 'code' | 'bold';
  text: string;
}

/** Een blok van een Markdown-tekst. */
export type Block =
  | { kind: 'paragraph' | 'heading'; inline: Inline[] }
  | { kind: 'list'; ordered: boolean; items: Inline[][] }
  | { kind: 'code'; text: string };

const FENCE = /^\s*(```|~~~)/;
const HEADING = /^\s{0,3}#{1,6}\s+(.*)$/;
const BULLET = /^\s*[-*+]\s+(.*)$/;
const NUMBERED = /^\s*\d+[.)]\s+(.*)$/;
const INLINE = /`([^`\n]+)`|\*\*([^*\n]+)\*\*/g;

/**
 * Leest het deel van Markdown dat Claude in een antwoord gebruikt: alinea's, kopjes, lijsten,
 * codeblokken, `code` en **vet**. De rest blijft gewone tekst. Werkt ook op een half binnengekomen
 * antwoord: een codeblok zonder einde loopt tot het eind van de tekst.
 */
export function parseMarkdown(text: string): Block[] {

  const blocks: Block[] = [];
  const lines = text.replace(/\r\n?/g, '\n').split('\n');
  let paragraph: string[] = [];
  let list: { ordered: boolean; items: string[] } | null = null;

  const flush = (): void => {

    if (paragraph.length > 0) {
      blocks.push({ kind: 'paragraph', inline: parseInline(paragraph.join('\n')) });
      paragraph = [];
    }

    if (list !== null) {
      blocks.push({ kind: 'list', ordered: list.ordered, items: list.items.map(parseInline) });
      list = null;
    }
  };

  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];

    if (FENCE.test(line)) {
      flush();

      const code: string[] = [];

      while (i + 1 < lines.length && !FENCE.test(lines[i + 1])) {
        code.push(lines[++i]);
      }

      i++;
      blocks.push({ kind: 'code', text: code.join('\n') });
      continue;
    }

    if (line.trim() === '') {
      flush();
      continue;
    }

    const heading = HEADING.exec(line);

    if (heading !== null) {
      flush();
      blocks.push({ kind: 'heading', inline: parseInline(heading[1]) });
      continue;
    }

    const bullet = BULLET.exec(line);
    const numbered = bullet === null ? NUMBERED.exec(line) : null;
    const item = bullet ?? numbered;

    if (item !== null) {
      const ordered = numbered !== null;

      if (paragraph.length > 0 || (list !== null && list.ordered !== ordered)) {
        flush();
      }

      list ??= { ordered, items: [] };
      list.items.push(item[1]);
      continue;
    }

    if (list !== null) {
      // Een ingesprongen regel na een lijstpunt hoort er nog bij.
      if (/^\s/.test(line)) {
        list.items[list.items.length - 1] += ` ${line.trim()}`;
        continue;
      }

      flush();
    }

    paragraph.push(line);
  }

  flush();

  return blocks;
}

/** Splitst tekst in gewone tekst, `code` en **vet**. */
export function parseInline(text: string): Inline[] {

  const parts: Inline[] = [];
  let last = 0;

  for (const match of text.matchAll(INLINE)) {
    if (match.index > last) {
      parts.push({ kind: 'text', text: text.slice(last, match.index) });
    }

    parts.push(match[1] === undefined ? { kind: 'bold', text: match[2] } : { kind: 'code', text: match[1] });
    last = match.index + match[0].length;
  }

  if (last < text.length) {
    parts.push({ kind: 'text', text: text.slice(last) });
  }

  return parts;
}

/**
 * Een Markdown-tekst als gewone elementen; nooit als HTML, zodat niets uit de tekst als opmaak of
 * script kan gaan werken.
 */
@Component({
  selector: 'app-markdown',
  imports: [NgTemplateOutlet],
  template: `
    <!-- Op één regel: witruimte tussen de blokken zou met pre-wrap als spatie in de tekst komen. -->
    <ng-template #inline let-parts
      >@for (part of parts; track $index) {@switch (part.kind) {@case ('code') {<code class="md__code">{{ part.text }}</code>}@case ('bold') {<strong>{{
        part.text
      }}</strong>}@default {<ng-container>{{ part.text }}</ng-container>}}}</ng-template
    >

    @for (block of blocks(); track $index) {
      @switch (block.kind) {
        @case ('heading') {
          <p class="md__heading"><ng-container *ngTemplateOutlet="inline; context: { $implicit: block.inline }" /></p>
        }
        @case ('paragraph') {
          <p class="md__paragraph"><ng-container *ngTemplateOutlet="inline; context: { $implicit: block.inline }" /></p>
        }
        @case ('list') {
          @if (block.ordered) {
            <ol class="md__list">
              @for (item of block.items; track $index) {
                <li><ng-container *ngTemplateOutlet="inline; context: { $implicit: item }" /></li>
              }
            </ol>
          } @else {
            <ul class="md__list">
              @for (item of block.items; track $index) {
                <li><ng-container *ngTemplateOutlet="inline; context: { $implicit: item }" /></li>
              }
            </ul>
          }
        }
        @case ('code') {
          <pre class="md__block mono">{{ block.text }}</pre>
        }
      }
    }
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      overflow-wrap: anywhere;
    }

    .md__paragraph {
      white-space: pre-wrap;
    }

    .md__heading {
      font-weight: 600;
    }

    .md__list {
      display: flex;
      flex-direction: column;
      gap: 2px;
      margin: 0;
      padding-left: 20px;
    }

    .md__code {
      padding: 0 3px;
      border-radius: var(--radius-sm);
      background: var(--color-bg-sunken);
      font-family: var(--font-mono);
      font-size: 0.92em;
    }

    .md__block {
      margin: 0;
      padding: var(--space-2);
      overflow-x: auto;
      border-radius: var(--radius-sm);
      background: var(--color-bg-sunken);
      font-size: var(--font-size-sm);
      white-space: pre;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Markdown {

  readonly text = input.required<string>();

  protected readonly blocks = computed(() => parseMarkdown(this.text()));
}
