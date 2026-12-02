import { ChangeDetectionStrategy, Component, computed, input, linkedSignal } from '@angular/core';

import { Structure } from '../../core/wails/backend';
import { plural } from '../format';
import { splitPath } from '../paths';
import { Icon } from '../ui/icon';

/** Hoeveel regels "Show where" hoogstens noemt voor er "and N more" staat. */
const SHOWN = 8;

/** Eén regel onder "Show where": wat er staat, met het volle pad als tooltip. */
interface Detail {
  text: string;
  title: string;
}

/** De melding: één zin over het bestand in beeld, en wat er onder "Show where" staat. */
interface Note {
  text: string;
  details: Detail[];
}

/**
 * Wat git zelf herkent aan de wijzigingen, zonder parser (docs/ONTWIKKELEN.md, De diff): één regel
 * boven de diff over het bestand in beeld, met één actie. "12 lines came from other files" zegt
 * waarom die regels gedempt staan; de rest van de wijziging (bestanden die alleen verplaatst of
 * alleen opnieuw ingesprongen zijn) staat er kort achter. **Show where** klapt open waar de blokken
 * vandaan kwamen of heen gingen.
 *
 * Wat hier niet staat, blijft gewoon in de regel-diff: die is altijd volledig.
 */
@Component({
  selector: 'app-structure-summary',
  imports: [Icon],
  template: `
    @let current = note();
    <div class="note" role="group" aria-label="Structure">
      <app-icon class="note__icon" name="switch" [size]="13" />
      <span class="note__text">{{ current.text }}</span>
      @if (current.details.length > 0) {
        <button type="button" class="note__action" [attr.aria-expanded]="open()" (click)="open.set(!open())">{{ open() ? 'Hide' : 'Show where' }}</button>
      }
    </div>
    @if (open() && current.details.length > 0) {
      <ul class="details">
        @for (detail of current.details; track $index) {
          <li class="details__item mono selectable" [title]="detail.title">{{ detail.text }}</li>
        }
      </ul>
    }
  `,
  styles: `
    :host {
      display: block;
      border-bottom: 1px solid var(--color-border);
      background: var(--color-bg-subtle);
      font-size: var(--font-size-sm);
    }

    .note {
      display: flex;
      align-items: center;
      gap: var(--space-2);
      min-height: 32px;
      padding: var(--space-1) var(--space-4);
      color: var(--color-text-muted);

      &__icon {
        flex: none;
        color: inherit;
      }

      &__text {
        flex: 1;
        min-width: 0;
      }

      &__action {
        flex: none;
        padding: 0;
        border: 0;
        background: none;
        color: var(--color-accent);
        font: inherit;
        cursor: pointer;

        &:hover {
          text-decoration: underline;
        }
      }
    }

    .details {
      margin: 0;
      padding: 0 var(--space-4) var(--space-2) calc(var(--space-4) + 13px + var(--space-2));
      list-style: none;
      color: var(--color-text-muted);

      &__item {
        overflow: hidden;
        font-size: 11.5px;
        line-height: 20px;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StructureSummary {

  readonly structure = input.required<Structure>();
  /** Het bestand in beeld; de melding gaat daarover. */
  readonly path = input<string | null>(null);

  /** Of "Show where" open staat; een ander bestand begint weer dicht. */
  protected readonly open = linkedSignal({ source: this.path, computation: () => false });

  protected readonly note = computed<Note>(() => {
    const structure = this.structure();
    const path = this.path();
    const here: string[] = [];
    const details: Detail[] = [];

    const move = structure.moved.find((m) => m.newPath === path);

    if (move !== undefined) {
      here.push(`This file was only ${move.copy ? 'copied' : 'moved'}, from ${short(move.oldPath)}; the content is the same`);
    } else if (path !== null && structure.reformatted.includes(path)) {
      here.push('Only whitespace changed in this file');
    }

    // De verplaatste blokken van dit bestand: erin, eruit, of binnen het bestand.
    const blocks = structure.blocks.filter((b) => b.toPath === path || b.fromPath === path);
    const count = (keep: (b: (typeof blocks)[number]) => boolean): number => blocks.filter(keep).reduce((sum, b) => sum + b.lines, 0);
    const inward = count((b) => b.toPath === path && b.fromPath !== path);
    const outward = count((b) => b.fromPath === path && b.toPath !== path);
    const within = count((b) => b.fromPath === path && b.toPath === path);
    const moves = [
      inward > 0 ? `${plural(inward, 'line')} came from other files` : '',
      outward > 0 ? `${plural(outward, 'line')} moved to other files` : '',
      within > 0 ? `${plural(within, 'line')} moved within this file` : '',
    ].filter((part) => part !== '');

    if (moves.length > 0) {
      here.push(`${moves.join(', ')}; shown muted`);
    } else {
      // Git markeerde regels als verplaatst, maar wist niet waarvandaan (geen blok met herkomst).
      const lines = structure.lines.find((entry) => entry.path === path);
      const marked = lines === undefined ? 0 : [...lines.old, ...lines.new].reduce((sum, span) => sum + span.end - span.start + 1, 0);

      if (marked > 0) {
        here.push(`${plural(marked, 'line')} moved; shown muted`);
      }
    }

    // Go-functies die alleen van naam of van bestand veranderden (herkend met een parser).
    const functions = structure.functions.filter((f) => f.newPath === path || f.oldPath === path);

    for (const fn of functions) {
      here.push(describeFunction(fn, path));
    }

    for (const block of blocks) {
      const from = block.fromPath === path ? 'here' : `${short(block.fromPath)}:${block.fromStart}`;
      const to = block.toPath === path ? `line ${block.toStart}` : `${short(block.toPath)}:${block.toStart}`;

      details.push({ text: `${plural(block.lines, 'line')}: ${from} → ${to}`, title: `${block.fromPath}:${block.fromStart} → ${block.toPath}:${block.toStart}` });
    }

    // De rest van de wijziging, kort.
    const otherMoves = structure.moved.filter((m) => m.newPath !== path);
    const otherReformatted = structure.reformatted.filter((p) => p !== path);
    const otherFunctions = structure.functions.filter((f) => !functions.includes(f));
    const elsewhere = [
      otherMoves.length > 0 ? `${plural(otherMoves.length, 'file')} only moved` : '',
      otherReformatted.length > 0 ? `${plural(otherReformatted.length, 'file')} only reformatted` : '',
      otherFunctions.length > 0 ? `${plural(otherFunctions.length, 'function')} renamed or moved` : '',
    ].filter((part) => part !== '');

    for (const m of otherMoves) {
      details.push({ text: `${short(m.oldPath)} → ${short(m.newPath)}${m.copy ? ' (copy)' : ''}`, title: `${m.oldPath} → ${m.newPath}` });
    }

    for (const fn of structure.functions) {
      details.push({ text: `${fn.oldName} → ${fn.name} (${fn.kind})`, title: `${fn.oldPath} → ${fn.newPath}` });
    }

    for (const p of otherReformatted) {
      details.push({ text: `${short(p)}: only whitespace`, title: p });
    }

    const parts = [here.length > 0 ? here.join('. ') : 'Nothing moved or reformatted in this file'];

    if (elsewhere.length > 0) {
      parts.push(`elsewhere ${elsewhere.join(', ')}`);
    }

    if (structure.tooLarge) {
      parts.push('too large to look for moved blocks');
    }

    const shown = details.slice(0, SHOWN);

    if (details.length > SHOWN) {
      shown.push({ text: `and ${details.length - SHOWN} more`, title: '' });
    }

    return { text: parts.join(' · '), details: shown };
  });
}

/** Eén zin over een functie in dit bestand die alleen van naam of van bestand veranderde. */
function describeFunction(fn: Structure['functions'][number], path: string | null): string {

  const from = fn.oldPath === path ? 'here' : short(fn.oldPath);
  const to = fn.newPath === path ? 'here' : short(fn.newPath);

  switch (fn.kind) {
    case 'renamed':
      return `${fn.oldName} was renamed to ${fn.name}; the body is the same`;
    case 'moved':
      return fn.newPath === path ? `${fn.name} was moved here from ${from}; the body is the same` : `${fn.name} was moved to ${to}; the body is the same`;
    default:
      return `${fn.oldName} was moved and renamed to ${fn.name} (${from} → ${to}); the body is the same`;
  }
}

/** Een pad kort: de naam, met de map erbij als die er is (`changes/commit-panel.ts`). */
function short(path: string): string {

  const { dir, name } = splitPath(path);
  const parent = dir.split('/').pop() ?? '';

  return parent === '' ? name : `${parent}/${name}`;
}
