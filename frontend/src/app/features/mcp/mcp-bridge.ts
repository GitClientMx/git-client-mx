import { DestroyRef, Injectable, computed, effect, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router } from '@angular/router';
import { filter, map } from 'rxjs';

import { Area, ChangesStore } from '../../core/state/changes-store';
import { HistoryStore } from '../../core/state/history-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, GuiState, ShowRequest } from '../../core/wails/backend';

/** Zo lang wacht de melding na een verandering; klikken door een lijst geeft dan één melding. */
const REPORT_DELAY = 150;

/**
 * De verbinding tussen de GUI en het MCP-endpoint: meldt wat de gebruiker ziet (de tool
 * get_state leest dat), en toont wat een client vraagt (show_file, show_commit). Moet één keer
 * aangemaakt worden bij het starten van de app; de app-shell doet dat.
 */
@Injectable({ providedIn: 'root' })
export class McpBridge {

  private readonly backend = inject(Backend);
  private readonly router = inject(Router);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly history = inject(HistoryStore);

  private readonly url = toSignal(
    this.router.events.pipe(
      filter((event) => event instanceof NavigationEnd),
      map(() => this.router.url),
    ),
    { initialValue: this.router.url },
  );

  /** Wat de gebruiker nu ziet. */
  readonly state = computed<GuiState>(() => {
    const view = this.url().split(/[/?#]/).find((part) => part !== '') ?? 'start';
    const selection = this.changes.selection();
    const file = view === 'changes' && selection !== null ? { path: selection.path, area: selection.area } : null;
    const inHistory = view === 'history';

    return {
      root: this.repositories.repository()?.root ?? '',
      view,
      file,
      lines: view === 'changes' ? this.changes.lines().size : 0,
      commit: inHistory ? (this.history.selected() ?? '') : '',
      commitFile: inHistory ? (this.history.selectedFile()?.path ?? '') : '',
    };
  });

  private timer: ReturnType<typeof setTimeout> | undefined;
  private reported = '';

  constructor() {

    effect(() => this.schedule(this.state()));

    const stopShow = this.backend.onMcpShow((request) => void this.show(request));

    inject(DestroyRef).onDestroy(() => {
      stopShow();
      clearTimeout(this.timer);
    });
  }

  private schedule(state: GuiState): void {

    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.report(state), REPORT_DELAY);
  }

  private async report(state: GuiState): Promise<void> {

    const text = JSON.stringify(state);

    if (text === this.reported) {
      return;
    }

    this.reported = text;

    try {
      await this.backend.reportGuiState(state);
    } catch {
      // Zonder melding leest een client de vorige stand; bij de volgende verandering lukt het weer.
      this.reported = '';
    }
  }

  /** Toont een bestand of commit; alleen in de repository die nu open is. */
  private async show(request: ShowRequest): Promise<void> {

    if (request.root !== this.repositories.repository()?.root) {
      return;
    }

    if (request.kind === 'file') {
      await this.router.navigateByUrl('/changes');
      this.changes.select({ path: request.path, area: request.area as Area });

      return;
    }

    if (request.kind === 'commit') {
      await this.router.navigateByUrl('/history');
      this.history.activate();
      await this.history.select(request.hash);

      const file = this.history.details()?.files.find((f) => f.path === request.path);

      if (file !== undefined) {
        this.history.selectFile(file);
      }
    }
  }
}
