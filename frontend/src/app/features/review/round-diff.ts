import { ChangeDetectionStrategy, Component, afterNextRender, computed, inject, input, signal } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, RoundDiffResult, RoundSource } from '../../core/wails/backend';
import { describeCaught } from '../../core/wails/error-messages';
import { plural } from '../../shared/format';
import { ChangedText } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';

/** Hoe een regel van `git range-diff` getekend wordt. */
export type RoundLineKind = 'same' | 'changed' | 'removed' | 'added' | 'hunk' | 'plus' | 'minus' | 'plain';

/** Een regel van de uitvoer met wat hij is. */
export interface RoundLine {
  text: string;
  kind: RoundLineKind;
}

const HEADER = /^ {0,3}(?:\d+|-):\s+(?:[0-9a-f]+|-+)\s+([=!<>])\s+(?:\d+|-):\s+(?:[0-9a-f]+|-+)(?:\s|$)/;
const HEADER_KINDS: Record<string, RoundLineKind> = { '=': 'same', '!': 'changed', '<': 'removed', '>': 'added' };

/**
 * Deelt de uitvoer van `git range-diff` in regels in, om te kleuren: een kopregel per commit ("=" gelijk, "!" veranderd,
 * "<" weg, ">" nieuw), en daaronder, vier spaties ingesprongen, de diff van de twee diffs. Het is geen eigen parser van
 * een diff: alleen herkennen welke regel welke kleur krijgt.
 */
export function roundLines(output: string): RoundLine[] {

  return output.replace(/\n$/, '').split('\n').map((text): RoundLine => {
    const header = HEADER.exec(text);

    if (header !== null) {
      return { text, kind: HEADER_KINDS[header[1]] };
    }

    if (text.startsWith('    @@')) {
      return { text, kind: 'hunk' };
    }

    if (text.startsWith('    +')) {
      return { text, kind: 'plus' };
    }

    if (text.startsWith('    -')) {
      return { text, kind: 'minus' };
    }

    return { text, kind: 'plain' };
  });
}

/** Een zin over wat er veranderde: "1 commit changed, 1 added". */
export function roundSummary(result: RoundDiffResult): string {

  const parts = [
    result.same > 0 ? `${plural(result.same, 'commit')} unchanged` : '',
    result.changed > 0 ? `${result.changed} changed` : '',
    result.added > 0 ? `${result.added} added` : '',
    result.removed > 0 ? `${result.removed} gone` : '',
  ].filter((part) => part !== '');

  return parts.length === 0 ? 'Nothing to compare.' : `${parts.join(', ')}.`;
}

const OUTPUT_STYLES = `
  .round__line {
    margin: 0;
    color: var(--color-text-muted);

    &--warning {
      color: var(--color-warning);
    }
  }

  .round__output {
    align-self: stretch;
    max-height: 22rem;
    margin: 0;
    padding: var(--space-1);
    overflow: auto;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-sm);
    font-family: var(--font-mono);
    font-size: var(--font-size-sm);
  }

  .round__same,
  .round__plain {
    color: var(--color-text-muted);
  }

  .round__changed,
  .round__hunk {
    color: var(--color-warning);
  }

  .round__added,
  .round__plus {
    color: var(--color-success);
  }

  .round__removed,
  .round__minus {
    color: var(--color-danger);
  }
`;

/**
 * De uitkomst van een range-diff: een zin over wat er veranderde, een waarschuwing als git niets kon koppelen, en de gekleurde uitvoer.
 * `note` zegt waartegen is vergeleken. Wordt gebruikt voor de vorige ronde en voor twee gekozen pogingen.
 */
@Component({
  selector: 'app-round-output',
  imports: [ShortHashPipe],
  template: `
    @let found = result();
    <p class="round__line" role="status">{{ summary(found) }} {{ note() }}</p>
    @if (!found.matched) {
      <p class="round__line round__line--warning">
        No commit of {{ oldLabel() }} matches one of {{ newLabel() }}, as after a squash or a large rewrite. Compare the two tips in Compare:
        <span class="mono">{{ found.old | shortHash }}</span> and <span class="mono">{{ found.new | shortHash }}</span>.
      </p>
    }
    <pre class="round__output selectable" aria-label="Output of git range-diff">@for (line of lines(); track $index) {<span [class]="'round__' + line.kind">{{ line.text }}
</span>}</pre>
    @if (found.cut) {
      <p class="round__line">The output was long and is cut off.</p>
    }
  `,
  styles: OUTPUT_STYLES,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoundOutput {

  readonly result = input.required<RoundDiffResult>();
  readonly note = input('');
  /** Hoe de twee kanten heten in de waarschuwing zonder overeenkomst: "No commit of <old> matches one of <new>". */
  readonly oldLabel = input('the previous round');
  readonly newLabel = input('now');

  protected readonly summary = roundSummary;
  protected readonly lines = computed(() => roundLines(this.result().output));
}

/**
 * De knop Compare with previous round (nice 66): `git range-diff` tussen de branch van een agent-worktree zoals hij nu is
 * en zoals hij vorige ronde was, dat is bij de laatste Send to agent, of anders vóór zijn laatste beweging volgens de
 * reflog. Het toont per commit of hij gelijk bleef, veranderde, verdween of nieuw is, en wat er in de verandering zat.
 *
 * Met `rounds`, de tips die de merge-wachtrij per testronde bewaarde, kies je ook een eerdere ronde van de wachtrij als
 * vergelijking.
 */
@Component({
  selector: 'app-round-diff',
  imports: [RoundOutput, ChangedText, ShortHashPipe],
  template: `
    <div class="round">
      <div class="round__choose">
        @if (rounds().length > 1) {
          <label class="round__label" for="round-against">Against</label>
          <select id="round-against" class="round__select" [value]="against()" (appChange)="choose($event)">
            <option value="">The previous round</option>
            @for (tip of rounds(); track tip; let index = $index) {
              <option [value]="tip">Merge queue round {{ index + 1 }} ({{ tip | shortHash }})</option>
            }
          </select>
        }
        <button type="button" class="button button--small" [disabled]="loading()" title="Run git range-diff against an earlier round of this branch" (click)="run()">
          Compare with previous round
        </button>
      </div>
      @if (error(); as failure) {
        <p class="round__line round__line--error" role="alert">Could not compare: {{ failure }}</p>
      } @else if (result(); as found) {
        @if (!found.found) {
          <p class="round__line" role="status">There is no earlier round of this branch to compare with.</p>
        } @else {
          <app-round-output [result]="found" [note]="note(found)" />
        }
      }
    </div>
  `,
  styles: `
    .round {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      align-items: flex-start;
    }

    .round__choose {
      display: flex;
      flex-wrap: wrap;
      gap: var(--space-1);
      align-items: center;
    }

    .round__label {
      color: var(--color-text-muted);
    }

    .round__line {
      margin: 0;
      color: var(--color-text-muted);

      &--error {
        color: var(--color-danger);
      }
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class RoundDiff {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  /** De worktree van de agent. */
  readonly path = input.required<string>();
  /** Draait de vergelijking meteen bij het tonen, voor de knop Changed since last round in het review-dossier. */
  readonly auto = input(false);
  /** De tips van de testrondes van de merge-wachtrij, de oudste eerst; leeg als de wachtrij er geen kent. */
  readonly rounds = input<readonly string[]>([]);

  protected readonly result = signal<RoundDiffResult | null>(null);
  protected readonly loading = signal(false);
  protected readonly error = signal<string | null>(null);
  /** De gekozen tip uit rounds, of leeg voor de vorige ronde. */
  protected readonly against = signal('');
  protected readonly fromReview = RoundSource.RoundFromReview;

  constructor() {

    afterNextRender(() => {
      if (this.auto()) {
        void this.run();
      }
    });
  }

  /** Wat de vergelijking tegenover stond, in een zin. */
  protected note(found: RoundDiffResult): string {

    if (found.source === RoundSource.RoundFromQueue) {
      const round = this.rounds().indexOf(found.old) + 1;

      return round > 0 ? `Against round ${round} of the merge queue.` : 'Against an earlier round of the merge queue.';
    }

    return found.source === this.fromReview
      ? 'Against the branch as it was when you last sent comments.'
      : 'Against the branch before it last moved.';
  }

  /** Kiest een ronde van de wachtrij, of (leeg) de vorige ronde, en draait de vergelijking. */
  protected choose(tip: string): void {

    this.against.set(tip);
    void this.run();
  }

  /** Draait `git range-diff` en toont de uitvoer. */
  protected async run(): Promise<void> {

    const root = this.repositories.repository()?.root;

    if (root === undefined) {
      return;
    }

    this.loading.set(true);
    this.error.set(null);

    try {
      const tip = this.against();

      this.result.set(tip === '' ? await this.backend.roundDiff(root, this.path()) : await this.backend.roundDiffAgainst(root, this.path(), tip));
    } catch (error) {
      this.result.set(null);
      this.error.set(describeCaught(error));
    } finally {
      this.loading.set(false);
    }
  }
}
