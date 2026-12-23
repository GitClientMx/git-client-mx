import { ChangeDetectionStrategy, Component, computed, inject, input, output } from '@angular/core';

import { AssistantStore } from '../../core/state/assistant-store';
import { CommitStore } from '../../core/state/commit-store';
import { Finding, Review, Severity } from '../../core/wails/backend';
import { DossierTone } from '../../shared/dossier/dossier-kind';
import { EvidenceCard } from '../../shared/dossier/evidence-card';
import { Icon, IconName } from '../../shared/ui/icon';

/** Een controle van de gestagede wijzigingen, en wanneer die gedaan is. */
export interface StagedReview {
  review: Review;
  at: Date;
}

/** Een bevinding van de AI als bewijskaart. */
interface FindingCard {
  finding: Finding;
  tone: DossierTone;
  icon: IconName;
  heading: string;
}

const FINDING_LOOK: Record<string, { tone: DossierTone; icon: IconName; label: string }> = {
  [Severity.SeverityError]: { tone: 'danger', icon: 'stop', label: 'Error' },
  [Severity.SeverityWarning]: { tone: 'warning', icon: 'eye', label: 'Warning' },
  [Severity.SeverityInfo]: { tone: 'muted', icon: 'message', label: 'Tip' },
};
const TONE_ORDER: Record<DossierTone, number> = { danger: 0, warning: 1, accent: 2, success: 3, muted: 4 };

/**
 * Onder "Before you commit": de bevindingen van de laatste controle als kaarten (wat tegenhoudt eerst), of zonder controle
 * een regel met de knop Check. Het commitpaneel houdt de controle bij en geeft hem mee zolang hij over de gestagede
 * bestanden gaat.
 */
@Component({
  selector: 'app-commit-review',
  imports: [EvidenceCard, Icon],
  templateUrl: './commit-review.html',
  styleUrl: './commit-review.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class CommitReview {

  protected readonly assistant = inject(AssistantStore);
  protected readonly commits = inject(CommitStore);

  readonly checked = input<StagedReview | null>(null);
  readonly canCheck = input(false);
  readonly check = output();
  /** Een bevinding met een bestand: de pagina kiest dat bestand, zodat de diff verschijnt. */
  readonly view = output<Finding>();

  protected readonly findings = computed<FindingCard[]>(() =>
    (this.checked()?.review.findings ?? [])
      .map((finding) => {
        const look = FINDING_LOOK[finding.severity] ?? FINDING_LOOK[Severity.SeverityInfo];
        const place = finding.file === '' ? '' : `${finding.file}${finding.line > 0 ? `:${finding.line}` : ''}`;

        return { finding, tone: look.tone, icon: look.icon, heading: place === '' ? look.label : `${look.label} in ${place}` };
      })
      .sort((a, b) => TONE_ORDER[a.tone] - TONE_ORDER[b.tone]),
  );
}
