import { DestroyRef, Injectable, inject } from '@angular/core';

import { RoutineStore } from '../../core/state/routine-store';
import { ToastStore } from '../../core/state/toast-store';
import { Backend, BackendEvent, ScheduleRecord } from '../../core/wails/backend';

/**
 * De luisteraar van de scheduler (docs/ONTWIKKELEN.md, 111): de backend start de routines zelf, ook terwijl het venster in de
 * tray verborgen is; deze klasse toont alleen wat hij deed. Een geslaagde start krijgt een toast en ververst de lijst
 * routines, een mislukte start een foutmelding. Er wordt hier niets gestart.
 */
@Injectable({ providedIn: 'root' })
export class RoutinePlanner {

  private readonly backend = inject(Backend);
  private readonly store = inject(RoutineStore);
  private readonly toasts = inject(ToastStore);

  constructor() {

    const stop = this.backend.on(BackendEvent.ScheduleStarted, (record) => void this.show(record));

    inject(DestroyRef).onDestroy(stop);
  }

  private async show(record: ScheduleRecord): Promise<void> {

    if (record.result === 'started') {
      this.toasts.success(`Started "${record.title}" on its schedule. Its branch comes to the merge queue if it finds something.`);
    } else if (record.result === 'passed') {
      this.toasts.success('The scheduled test round on main passed.');
    } else if (record.result === 'not-run') {
      this.toasts.error(`The scheduled test round on main did not run: ${record.detail}`);
    } else if (record.result === 'red') {
      this.toasts.error(`The tests on main are red: ${record.detail}`);
    } else if (record.result === 'suspended') {
      this.toasts.error(`"${record.title}" was paused after failing to start: ${record.detail}`);
    } else {
      this.toasts.error(`"${record.title}" could not start on its schedule: ${record.detail}`);
    }

    await this.store.load();
  }
}
