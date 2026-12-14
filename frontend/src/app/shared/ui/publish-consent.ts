import { Dialog } from '@angular/cdk/dialog';

import { confirm } from './confirm-dialog';

/**
 * De vraag voordat de publiceerroutine vanzelf mag starten: hij pusht main en de tags naar GitHub en Codeberg, ook
 * terwijl het venster in de tray verborgen is, zonder dat de gebruiker erbij is. `true` als de gebruiker het toestaat.
 */
export function confirmPublishByItself(dialog: Dialog): Promise<boolean> {

  return confirm(dialog, {
    title: 'Publish by itself',
    message: 'The publish routine pushes your main branch and tags to GitHub and Codeberg. With this on, the scheduler starts it on its own schedule, '
      + 'also while the window is hidden in the tray, and you are not asked again. It never forces a push and only touches main and tags.',
    confirm: 'Let it publish',
    danger: true,
  });
}
