import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** Een stuk tekst: wat de zoekopdracht raakte (`hit`) of de tekst ertussen. */
export interface TextPart {
  text: string;
  hit: boolean;
}

/** De tekst in stukken, met wat `pattern` (met de vlag g) raakte apart. */
export function highlightParts(text: string, pattern: RegExp | null): TextPart[] {

  const parts: TextPart[] = [];
  let from = 0;

  if (pattern !== null) {
    pattern.lastIndex = 0;

    for (let found = pattern.exec(text); found !== null && found[0] !== ''; found = pattern.exec(text)) {
      if (found.index > from) {
        parts.push({ text: text.slice(from, found.index), hit: false });
      }

      parts.push({ text: found[0], hit: true });
      from = found.index + found[0].length;
    }
  }

  return from < text.length || parts.length === 0 ? [...parts, { text: text.slice(from), hit: false }] : parts;
}

/** De tekst in stukken, met de eerste plek van elk woord apart; zonder hoofdletters vergeleken, de woorden al in kleine letters. */
export function wordParts(text: string, words: readonly string[]): TextPart[] {

  const lower = text.toLowerCase();
  const marked = new Array<boolean>(text.length).fill(false);

  for (const word of words) {
    const at = lower.indexOf(word);

    if (at >= 0) {
      marked.fill(true, at, at + word.length);
    }
  }

  const parts: TextPart[] = [];

  for (let i = 0; i < text.length; i++) {
    const last = parts.at(-1);

    if (last !== undefined && last.hit === marked[i]) {
      last.text += text[i];
    } else {
      parts.push({ text: text[i], hit: marked[i] });
    }
  }

  return parts;
}

/**
 * Tekst met wat de zoekopdracht raakte opgelicht, voor zoekresultaten, hun voorvertoning en de command palette. Rekent alleen
 * opnieuw als de tekst of wat er gezocht wordt verandert: een lijst die per regel zelf stukte, deed dat bij elke pijltoets
 * en elke muisbeweging opnieuw voor alle regels.
 */
@Component({
  selector: 'app-highlight',
  template: '@for (part of parts(); track $index) {@if (part.hit) {<mark>{{ part.text }}</mark>} @else {{{ part.text }}}}',
  styles: `
    mark {
      border-radius: 2px;
      background: color-mix(in srgb, #f5c518 55%, transparent);
      color: inherit;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class Highlight {

  readonly text = input.required<string>();
  /** Wat oplicht: een patroon met de vlag g, of woorden in kleine letters. */
  readonly find = input<RegExp | readonly string[] | null>(null);

  protected readonly parts = computed(() => {
    const find = this.find();

    return Array.isArray(find) ? wordParts(this.text(), find) : highlightParts(this.text(), find as RegExp | null);
  });
}
