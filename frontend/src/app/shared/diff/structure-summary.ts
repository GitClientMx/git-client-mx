import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

import { Structure } from '../../core/wails/backend';
import { listText, plural } from '../format';

/** Hoeveel namen of blokken de samenvatting noemt voor er "and N more" staat. */
const SHOWN = 4;

/** Een regel van de samenvatting: een kop en wat eronder valt. */
interface Line {
  title: string;
  /** Uitleg bij de muis over de kop: wat git hiermee wel en niet zegt. */
  hint: string;
  items: string[];
}

/**
 * De samenvatting boven de diff: wat git zelf herkent aan de wijzigingen, zonder parser. Bestanden die
 * alleen verplaatst zijn, bestanden waarvan alleen witruimte veranderde, en blokken die verplaatst zijn
 * (die staan gedempt in de diff). Wat hier niet staat, blijft gewoon in de regel-diff: die is altijd
 * volledig, ook als deze samenvatting leeg is.
 */
@Component({
  selector: 'app-structure-summary',
  template: `
    <div class="structure" role="group" aria-label="Structure">
      @for (line of lines(); track line.title) {
        <p class="structure__line">
          <span class="structure__title" [title]="line.hint">{{ line.title }}</span>
          @for (item of line.items; track $index) {
            <span class="structure__item mono selectable">{{ item }}</span>
          }
        </p>
      } @empty {
        <p class="structure__line structure__line--muted">Nothing recognised as moved or reformatted; the line diff below is complete.</p>
      }
      @if (structure().tooLarge) {
        <p class="structure__line structure__line--muted">This change is too large to look for moved blocks.</p>
      }
    </div>
  `,
  styles: `
    .structure {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-2) var(--space-3);
      border-bottom: 1px solid var(--color-border);
      background: var(--color-bg-sunken);
      font-size: var(--font-size-sm);

      &__line {
        display: flex;
        flex-wrap: wrap;
        align-items: baseline;
        gap: var(--space-1) var(--space-3);

        &--muted {
          color: var(--color-text-muted);
        }
      }

      &__title {
        font-weight: 600;
      }

      &__item {
        color: var(--color-text-muted);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class StructureSummary {

  readonly structure = input.required<Structure>();

  protected readonly lines = computed<Line[]>(() => {
    const structure = this.structure();
    const lines: Line[] = [];

    if (structure.moved.length > 0) {
      lines.push({
        title: `Moved: ${plural(structure.moved.length, 'file')}`,
        hint: 'The content is identical; only the path changed (git: 100% rename or copy, same file mode).',
        items: shown(structure.moved.map((move) => `${move.oldPath} ${move.copy ? 'copied to' : 'to'} ${move.newPath}`)),
      });
    }

    if (structure.reformatted.length > 0) {
      lines.push({
        title: `Only reformatting: ${plural(structure.reformatted.length, 'file')}`,
        hint: 'Only whitespace differs (git diff -w). Files where indentation matters, such as Python or YAML, are never listed here.',
        items: shown(structure.reformatted),
      });
    }

    if (structure.movedLines > 0) {
      lines.push({
        title: `Moved blocks: ${plural(structure.movedLines, 'line')}`,
        hint: 'Shown muted in the diff. Git detects blocks of at least 20 characters that are identical, including whitespace; smaller moves stay as plain changes.',
        items: shown(structure.blocks.map((block) => `${plural(block.lines, 'line')}: ${block.fromPath}:${block.fromStart} to ${block.toPath}:${block.toStart}`)),
      });
    }

    return lines;
  });
}

/** De eerste namen, met een telling van de rest. */
function shown(items: string[]): string[] {

  if (items.length <= SHOWN) {
    return [listText(items)];
  }

  return [`${items.slice(0, SHOWN).join(', ')} and ${items.length - SHOWN} more`];
}
