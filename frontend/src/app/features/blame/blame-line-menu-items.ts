import { Clipboard } from '@angular/cdk/clipboard';
import { CdkMenuItem } from '@angular/cdk/menu';
import { ChangeDetectionStrategy, Component, inject, input, output } from '@angular/core';

import { FileNavigation } from '../../core/state/file-navigation';
import { LineRange } from '../../shared/diff/diff-rows';
import { functionLabel, rangeLabel } from '../../shared/diff/line-history';
import { CopyText } from '../../shared/ui/copy-text';
import { Icon } from '../../shared/ui/icon';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { firstLine } from './blame-lines';
import { BlameRow } from './blame-summary';

/**
 * Het menu bij een rechtsklik op regels in Blame: kopiëren, de commit van de regel (tonen, de vraag van de agent, de hash,
 * Blame ervoor), en de geschiedenis van de gekozen regels, hun functie of het bestand. De pagina zet de items in een `cdkMenu`.
 */
@Component({
  selector: 'app-blame-line-menu-items',
  imports: [CdkMenuItem, Icon, ShortHashPipe],
  templateUrl: './blame-line-menu-items.html',
  styles: ':host { display: contents; }',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BlameLineMenuItems {

  protected readonly navigation = inject(FileNavigation);
  protected readonly clipboard = inject(Clipboard);
  protected readonly copyText = inject(CopyText);

  /** De regel waarop de rechtsklik viel. */
  readonly row = input.required<BlameRow>();
  readonly path = input.required<string>();
  /** De gekozen regels, voor "History of these lines". */
  readonly selection = input.required<LineRange | null>();
  /** De kopregel van de functie bij de gekozen regels; `null` als die er niet is. */
  readonly functionLine = input.required<string | null>();
  /** De geselecteerde tekst, voor Copy. */
  readonly selectedText = input.required<string>();

  readonly lineHistory = output();
  /** De geschiedenis van een functie; leeg vraagt welke. */
  readonly functionHistory = output<string>();
  /** Blame before this change. */
  readonly before = output<BlameRow>();

  protected readonly firstLine = firstLine;
  protected readonly rangeLabel = rangeLabel;
  protected readonly functionLabel = functionLabel;
}
