import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

import { ChangesStore } from './core/state/changes-store';
import { RepositoryStore } from './core/state/repository-store';
import { SystemStore } from './core/state/system-store';
import { Theme, ThemeService } from './core/theme/theme.service';
import { McpBridge } from './features/mcp/mcp-bridge';
import { McpPrompter } from './features/mcp/mcp-confirm';
import { OperationBar } from './features/operation/operation-bar';
import { BranchMenu } from './features/shell/branch-menu';
import { RepositoryMenu } from './features/shell/repository-menu';
import { AskpassPrompter } from './features/sync/askpass-dialog';
import { SyncBar } from './features/sync/sync-bar';
import { SyncError } from './features/sync/sync-error';
import { Icon, IconName } from './shared/ui/icon';

const THEME_LABELS: Record<Theme, string> = { system: 'Systeem', light: 'Licht', dark: 'Donker' };
const THEME_ICONS: Record<Theme, IconName> = { system: 'theme-system', light: 'theme-light', dark: 'theme-dark' };

/**
 * De app-shell: bovenaan de top bar (repository, branch, synchroniseren, thema en instellingen)
 * met de tabs van de weergaven, daaronder de actieve weergave, en onderaan een statusbalk.
 */
@Component({
  selector: 'app-root',
  imports: [RouterOutlet, RouterLink, RouterLinkActive, RepositoryMenu, BranchMenu, SyncBar, SyncError, OperationBar, Icon],
  templateUrl: './app.html',
  styleUrl: './app.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class App {

  protected readonly system = inject(SystemStore);
  protected readonly repository = inject(RepositoryStore);
  protected readonly theme = inject(ThemeService);
  private readonly changes = inject(ChangesStore);

  /** De weergaven, met bij Wijzigingen het aantal gewijzigde bestanden. */
  protected readonly views = computed<{ path: string; label: string; icon: IconName; count: number }[]>(() => [
    { path: '/changes', label: 'Wijzigingen', icon: 'changes', count: this.changes.status()?.files.length ?? 0 },
    { path: '/history', label: 'Historie', icon: 'history', count: 0 },
    { path: '/branches', label: 'Branches', icon: 'branch', count: 0 },
  ]);
  protected readonly themeLabel = computed(() => `Thema: ${THEME_LABELS[this.theme.theme()]}. Klik om te wisselen.`);
  protected readonly themeIcon = computed(() => THEME_ICONS[this.theme.theme()]);

  constructor() {

    // Vanaf het begin luisteren: git kan bij elke fetch, pull of push om een wachtwoord vragen, en
    // een MCP-client kan elk moment iets vragen of willen tonen.
    inject(AskpassPrompter);
    inject(McpPrompter);
    inject(McpBridge);
    void this.system.load();
  }
}
