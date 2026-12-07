import { Dialog, DialogConfig, DialogRef } from '@angular/cdk/dialog';
import { ComponentType } from '@angular/cdk/portal';
import { firstValueFrom } from 'rxjs';

/** Waar een dialoog staat en hoe donker het erachter wordt; leeg: in het midden. */
export type DialogPosition = Pick<DialogConfig, 'positionStrategy' | 'backdropClass'>;

/**
 * Opent een dialoog en wacht tot hij sluit. De focus gaat daarna terug naar wat hem opende, tenzij
 * `config` anders zegt.
 *
 * @returns wat de dialoog meegaf aan `ref.close()`, of `undefined` als hij zonder antwoord sloot
 *          (Escape, of klikken naast de dialoog).
 */
export async function openDialog<R, D = unknown>(
  dialog: Dialog,
  component: ComponentType<unknown>,
  config: DialogConfig<D, DialogRef<R>> = {},
): Promise<R | undefined> {

  const ref = dialog.open<R, D>(component, { restoreFocus: true, ...config });

  return firstValueFrom(ref.closed);
}
