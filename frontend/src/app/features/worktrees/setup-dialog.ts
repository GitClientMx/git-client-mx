import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';

import { WorktreeSetup } from '../../core/wails/backend';
import { openDialog } from '../../shared/ui/open-dialog';
import { ChangedChecked, InputText } from '../../shared/ui/field-events';

/** De velden zoals de gebruiker ze invult: de bestanden als tekst, één per regel. */
interface SetupForm {
  files: string;
  command: string;
  run: string;
  url: string;
  window: boolean;
  wait: string;
}

/**
 * Hoe een agent-worktree klaargezet en geprobeerd wordt (ROADMAP 96 en 97), per repository en in
 * de instellingen van de app. Go controleert de waarden.
 */
@Component({
  selector: 'app-setup-dialog',
  imports: [InputText, ChangedChecked],
  template: `
    <form class="dialog dialog--wide" (submit)="save($event)">
      <h2 id="setup-title" class="dialog__title">Setup and run commands</h2>
      <p id="setup-message" class="dialog__message">
        For the worktrees of this repository. Stored in the app, not in the repository. The commands run code from the worktree on your computer.
      </p>

      <label class="field">
        Files to copy into a new worktree, one per line
        <textarea class="field__input mono" rows="3" spellcheck="false" placeholder=".env" [value]="form().files" (appInput)="set('files', $event)"></textarea>
      </label>
      <p class="dialog__hint">An agent can read what you copy, including the passwords and keys in a .env file.</p>

      <label class="field">
        Setup command
        <input class="field__input mono" autocomplete="off" spellcheck="false" placeholder="npm ci" [value]="form().command" (appInput)="set('command', $event)" />
      </label>
      <p class="dialog__hint">Runs by itself in every new agent worktree; the agent starts when it is done.</p>
      <label class="field">
        Run command
        <input class="field__input mono" autocomplete="off" spellcheck="false" placeholder="npm start -- --port {{ port }}" [value]="form().run" (appInput)="set('run', $event)" />
      </label>
      <label class="field">
        Address to open
        <input class="field__input mono" autocomplete="off" spellcheck="false" placeholder="http://localhost:{{ port }}" [value]="form().url" (appInput)="set('url', $event)" />
      </label>
      <p class="dialog__hint">{{ port }} becomes a free port, a different one for each worktree.</p>
      <p class="dialog__hint">
        {{ project }} becomes a name of its own for each worktree. Docker compose gets it as <span class="mono">COMPOSE_PROJECT_NAME</span> in a worktree, unless you set a project name yourself.
      </p>

      <label class="dialog__option">
        <input type="checkbox" [checked]="form().window" (appChecked)="setWindow($event)" />
        Screenshots are of a desktop window (Electron or Wails)
      </label>
      @if (form().window) {
        <p class="dialog__hint">
          The app must open its debug port on {{ port }} in the run command. Electron: <span class="mono">npx electron . --remote-debugging-port={{ port }}</span>.
          Wails needs a few lines of code first; see the guide. No address is needed.
        </p>
      }
      <label class="field">
        Seconds to wait before a screenshot
        <input class="field__input" type="number" min="0" max="120" step="1" [placeholder]="form().window ? '5' : '2'" [value]="form().wait" (appInput)="set('wait', $event)" />
      </label>
      <p class="dialog__hint">Raise it if a picture shows your app still loading. Empty is the default.</p>

      <div class="dialog__actions">
        <button type="button" class="button" (click)="ref.close(null)">Cancel</button>
        <button type="submit" class="button button--primary">Save</button>
      </div>
    </form>
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class SetupDialog {

  private readonly current = inject<WorktreeSetup>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<WorktreeSetup | null>>(DialogRef);

  protected readonly port = '{port}';
  protected readonly project = '{project}';
  protected readonly form = signal<SetupForm>({
    files: this.current.files.join('\n'),
    command: this.current.command,
    run: this.current.run,
    url: this.current.url,
    window: this.current.window ?? false,
    wait: this.current.wait ? String(this.current.wait) : '',
  });

  protected setWindow(window: boolean): void {

    this.form.update((form) => ({ ...form, window }));
  }

  protected set(field: Exclude<keyof SetupForm, 'window'>, value: string): void {

    this.form.update((form) => ({ ...form, [field]: value }));
  }

  protected save(event: Event): void {

    event.preventDefault();

    const { files, command, run, url, window, wait } = this.form();
    const seconds = Math.round(Number(wait)) || 0;
    const list = files.split('\n').map((file) => file.trim()).filter((file) => file !== '');

    const { routes } = this.current;

    // De routes horen bij een eigen dialoog; hier blijven ze staan.
    this.ref.close({ files: list, command, run, url, ...(window ? { window } : {}), ...(seconds === 0 ? {} : { wait: seconds }), ...(routes ? { routes } : {}) });
  }
}

/**
 * Vraagt de setup- en startcommando's.
 *
 * @returns de nieuwe instelling, of `null` bij annuleren.
 */
export async function askSetup(dialog: Dialog, current: WorktreeSetup): Promise<WorktreeSetup | null> {

  return (await openDialog<WorktreeSetup | null, WorktreeSetup>(dialog, SetupDialog, {
    data: current,
    role: 'dialog',
    ariaLabelledBy: 'setup-title',
    ariaDescribedBy: 'setup-message',
  })) ?? null;
}
