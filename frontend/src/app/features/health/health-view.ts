import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { ChangesStore } from '../../core/state/changes-store';
import { UndoStore } from '../../core/state/undo-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import { Backend, HealthReport } from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { plural } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import type { HealthContext } from './health-dialog';
import { MaintenancePanel } from './maintenance-panel';
import { HealthSection, autoCrlfText, healthSections, isHealthy, sectionMeta, shortTitle, verdictText } from './health-report';

/** Het teken voor een controle: in orde, iets om te weten, of iets om op te lossen. */
const MARKS: Record<HealthSection['tone'], string> = {
  ok: '✓',
  info: 'i',
  warning: '!',
};

/**
 * De gezondheidscontrole van een repository (de Windows-dokter): per controle een uitkomst met
 * uitleg in gewone taal, de paden waar het om gaat, en waar de app het kan oplossen een knop.
 * core.longpaths gaat in één klik aan (in de config van de repository); een .gitattributes voor de
 * regeleinden ziet de gebruiker eerst, en de app schrijft hem zonder te committen.
 */
@Component({
  selector: 'app-health-dialog',
  imports: [Icon, MaintenancePanel, NgTemplateOutlet],
  templateUrl: './health-view.html',
  styleUrl: './health-view.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class HealthDialog {

  private readonly backend = inject(Backend);
  private readonly changes = inject(ChangesStore);
  private readonly undo = inject(UndoStore);
  private readonly dialog = inject(Dialog);
  protected readonly ref = inject<DialogRef<void>>(DialogRef);
  protected readonly context = inject<HealthContext>(DIALOG_DATA);

  protected readonly report = signal<HealthReport | null>(null);
  protected readonly busy = signal(false);
  protected readonly error = signal<AppError | null>(null);
  /** Wat de laatste oplossing deed, zoals "Wrote .gitattributes". */
  protected readonly notice = signal<string | null>(null);
  /** Of de gebruiker het voorstel voor .gitattributes bekijkt. */
  protected readonly reviewing = signal(false);

  protected readonly sections = computed(() => {
    const report = this.report();

    return report === null ? [] : healthSections(report);
  });
  protected readonly healthy = computed(() => isHealthy(this.sections()));
  /** Wat opgelost moet worden, eerst en open. */
  protected readonly toFix = computed(() => this.sections().filter((section) => section.tone === 'warning'));
  /** Wat in orde is of iets om te weten: als alles goed is één rustige lijst, anders chips (in orde) en regels (om te weten). */
  protected readonly notes = computed(() => this.sections().filter((section) => section.tone === 'info'));
  protected readonly fine = computed(() => this.sections().filter((section) => section.tone === 'ok'));
  protected readonly verdict = computed(() => verdictText(this.sections(), this.context.name));
  protected readonly shortTitle = shortTitle;
  protected readonly autoCrlf = computed(() => {
    const report = this.report();

    return report === null ? '' : autoCrlfText(report);
  });
  /** core.longpaths aanzetten helpt alleen op Windows, en alleen als er te lange paden zijn. */
  protected readonly canEnableLongPaths = computed(() => {
    const report = this.report();

    return report !== null && report.windows && !report.longPaths.enabled && report.longPaths.count > 0;
  });
  /** Opnieuw normaliseren kan als elk tekstbestand een regel heeft en er bestanden met CRLF in de index staan. */
  protected readonly canRenormalize = computed(() => {
    const report = this.report();

    return report !== null && report.lineEndings.unruled === 0 && report.lineEndings.crlfCount > 0;
  });
  protected readonly problem = computed(() => {
    const error = this.error();

    return error === null ? null : describeError(error);
  });

  constructor() {

    void this.check();
  }

  protected mark(section: HealthSection): string {

    return MARKS[section.tone];
  }

  protected meta(section: HealthSection): string {

    const report = this.report();

    return report === null ? '' : sectionMeta(section.id, report);
  }

  /** Controleert de repository (opnieuw). */
  protected async check(): Promise<void> {

    this.notice.set(null);
    this.error.set(null);
    await this.refresh();
  }

  protected async enableLongPaths(): Promise<void> {

    await this.fix(() => this.backend.enableLongPaths(this.context.root), 'Turned on core.longpaths for this repository.');
  }

  protected async writeGitattributes(): Promise<void> {

    const lines = this.report()?.lineEndings;

    if (lines === undefined || lines.proposal === '') {
      return;
    }

    await this.fix(async () => {
      await this.backend.writeGitattributes(this.context.root, lines.proposal, lines.gitattributes);
      // De backend volgt alleen de .git-map: een nieuw bestand in de werkmap ziet Changes pas bij
      // de volgende verversing.
      void this.changes.refresh();
    }, 'Wrote .gitattributes. Commit it in Changes.');
  }

  /** Vraagt eerst om bevestiging: het kan de regeleinden van veel gevolgde bestanden in de index herschrijven. */
  protected async renormalize(): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: 'Renormalize files',
      message:
        'This runs "git add --renormalize ." and can rewrite the line endings of tracked files in the index, ' +
        'following the rules in .gitattributes.\n\n' +
        'Nothing is committed: you review the result in Changes. Changes you made to tracked files in your working folder are staged too. ' +
        'Untracked files are left alone.',
      confirm: 'Renormalize',
    });

    if (!ok) {
      return;
    }

    const root = this.context.root;
    let changed = 0;

    await this.fix(async () => {
      changed = await this.backend.renormalize(root);
      void this.changes.refresh();
    }, () => (changed === 0 ? 'Nothing needed renormalizing.' : `Renormalized ${plural(changed, 'file')} in the index. Review and commit them in Changes.`));
  }

  /** Voert een oplossing uit en controleert daarna opnieuw, ook als hij mislukte. */
  private async fix(action: () => Promise<void>, done: string | (() => string)): Promise<void> {

    this.busy.set(true);
    this.notice.set(null);
    this.error.set(null);

    try {
      await action();
      this.notice.set(typeof done === 'string' ? done : done());
      // Een instelling in .git/config geeft niet altijd een melding van de watcher; de lijst van Ongedaan maken moet de nieuwe actie wel tonen.
      void this.undo.load();
    } catch (error) {
      // Bij health_stale veranderde .gitattributes intussen: de controle hieronder maakt een nieuw
      // voorstel, dat de gebruiker opnieuw bekijkt.
      this.error.set(toAppError(error));
    }

    this.reviewing.set(false);
    await this.refresh();
  }

  private async refresh(): Promise<void> {

    this.busy.set(true);

    try {
      this.report.set(await this.backend.checkHealth(this.context.root));
    } catch (error) {
      this.error.set(toAppError(error));
    } finally {
      this.busy.set(false);
    }
  }
}
