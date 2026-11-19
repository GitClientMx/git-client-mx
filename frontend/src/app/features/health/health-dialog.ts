import { Dialog } from '@angular/cdk/dialog';

import { openDialog } from '../../shared/ui/open-dialog';

/** Welke repository de dialoog controleert. */
export interface HealthContext {
  root: string;
  name: string;
}

/**
 * Opent de gezondheidscontrole van de repository `root`. De dialoog zelf (health-view.ts) laadt pas
 * hier: hij is groot en zelden nodig, en het menu en de palette die dit aanroepen, zitten in de
 * eerste bundel.
 */
export async function checkHealth(dialog: Dialog, context: HealthContext): Promise<void> {

  const { HealthDialog } = await import('./health-view');

  await openDialog<void, HealthContext>(dialog, HealthDialog, { data: context, ariaLabelledBy: 'health-title' });
}
