import { ChangeDetectionStrategy, Component, computed, effect, inject, signal } from '@angular/core';
import { Router, RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

import { RepositoryStore } from './core/state/repository-store';
import { SystemStore } from './core/state/system-store';
import { Theme, ThemeService } from './core/theme/theme.service';
import { McpBridge } from './features/mcp/mcp-bridge';
import { McpPrompter } from './features/mcp/mcp-confirm';
import { OperationBar } from './features/operation/operation-bar';
import { AskpassPrompter } from './features/sync/askpass-dialog';
import { SyncBar } from './features/sync/sync-bar';
import { headLabel } from './shared/head-label';
import { Splitter } from './shared/ui/splitter';

const SIDEBAR_KEY = 'sidebar-width';
const SIDEBAR_DEFAULT = 240;

const THEME_LABELS: Record<Theme, string> = { system: 'Systeem', light: 'Licht', dark: 'Donker' };

/**
 * De app-shell: zijbalk met repository en weergaven, een versleepbare scheiding, de actieve
 * weergave en een statusbalk.
 */
@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, Splitter, SyncBar, OperationBar],
  templateUrl: './app.html',
  styleUrl: './app.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[style.--sidebar-width.px]': 'sidebarWidth()' },
})
export class App {

  protected readonly system = inject(SystemStore);
  protected readonly repository = inject(RepositoryStore);
  protected readonly theme = inject(ThemeService);
  private readonly router = inject(Router);

  protected readonly views = [
    { path: '/changes', label: 'Wijzigingen' },
    { path: '/history', label: 'Historie' },
    { path: '/branches', label: 'Branches' },
  ];

  protected readonly sidebarWidth = signal(readSidebarWidth());
  protected readonly themeLabel = computed(() => THEME_LABELS[this.theme.theme()]);
  protected readonly head = computed(() => {
    const repository = this.repository.repository();

    return repository === null ? '' : headLabel(repository.head);
  });

  constructor() {

    // Vanaf het begin luisteren: git kan bij elke fetch, pull of push om een wachtwoord vragen, en
    // een MCP-client kan elk moment iets vragen of willen tonen.
    inject(AskpassPrompter);
    inject(McpPrompter);
    inject(McpBridge);
    void this.system.load();
    effect(() => storeSidebarWidth(this.sidebarWidth()));
  }

  protected async open(): Promise<void> {

    if (await this.repository.chooseAndOpen()) {
      await this.router.navigate(['/changes']);
    } else if (this.repository.error() !== null) {
      // Het startscherm toont de fout.
      await this.router.navigate(['/']);
    }
  }

  protected async close(): Promise<void> {

    await this.repository.close();
    await this.router.navigate(['/']);
  }
}

function readSidebarWidth(): number {

  try {
    const stored = Number(localStorage.getItem(SIDEBAR_KEY));

    return Number.isFinite(stored) && stored > 0 ? stored : SIDEBAR_DEFAULT;
  } catch {
    return SIDEBAR_DEFAULT;
  }
}

function storeSidebarWidth(width: number): void {

  try {
    localStorage.setItem(SIDEBAR_KEY, String(width));
  } catch {
    // Zonder opslag geldt de breedte alleen deze sessie.
  }
}
