import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';

import { AgentModelStore } from '../../core/state/agent-model-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { TerminalStore } from '../../core/state/terminal-store';
import { ToastStore } from '../../core/state/toast-store';
import { toAppError } from '../../core/wails/app-error';
import { Backend, BackendEvent, PointedElement, PointedElements, WorktreeInfo } from '../../core/wails/backend';
import { AgentDelivery } from '../../shared/ui/agent-delivery';

/**
 * Wijs aan in de preview (ROADMAP 118): draait "Try this branch", dan wijst de gebruiker een element aan in het echte venster
 * van de app (een desktopvenster met {port}, of een browser die de app opent voor een web-app). Het element licht op onder de
 * muis; een klik kiest het. Hier staan de aangewezen elementen met hun uitsnede en waarschijnlijke bronbestanden; de gebruiker
 * schrijft wat er anders moet en stuurt het naar de agent. Vanzelf gaat er niets heen.
 */
@Component({
  selector: 'app-point-at',
  template: `
    @if (state(); as current) {
      @if (current.can || current.pointing || current.elements.length > 0) {
        <section class="point" aria-label="Point at the app">
          <header class="point__head">
            <h3 class="point__title">Point at the app</h3>
            @if (current.pointing) {
              <span class="point__muted" role="status">Hover in the app window and click an element.</span>
              <button type="button" class="button button--small" (click)="stop()">Stop</button>
            } @else if (current.can) {
              <button type="button" class="button button--small" [disabled]="busy()" (click)="point()">Point at an element</button>
              <span class="point__muted">A web app opens in a browser with an empty profile.</span>
            } @else {
              <span class="point__muted">{{ current.why }}</span>
            }
          </header>
          @if (current.problem) {
            <p class="point__muted" role="status">Pointing stopped: {{ current.problem }}</p>
          }
          <ul class="point__list">
            @for (element of current.elements; track element.id) {
              <li class="point__item">
                @if (element.image) {
                  <img class="point__image" [src]="element.image" [alt]="'Picture of ' + element.selector" />
                }
                <div class="point__body">
                  <p class="point__selector mono selectable" [title]="element.selector">{{ element.selector }}</p>
                  @if (element.text) {
                    <p class="point__text selectable">“{{ element.text }}”</p>
                  }
                  @if (element.page || element.components.length > 0) {
                    <p class="point__muted">
                      @if (element.page) {
                        <span class="mono">{{ element.page }}</span>
                      }
                      @if (element.components.length > 0) {
                        <span> · inside {{ element.components.join(' < ') }}</span>
                      }
                    </p>
                  }
                  @if (element.sources.length > 0) {
                    <ul class="point__sources">
                      @for (source of element.sources; track source.path) {
                        <li><span class="mono selectable">{{ source.path }}</span> <span class="point__muted">{{ source.why }}</span></li>
                      }
                    </ul>
                  } @else {
                    <p class="point__muted">No source file found for it.</p>
                  }
                  <textarea
                    class="point__request"
                    rows="2"
                    placeholder="What should change?"
                    [attr.aria-label]="'What should change about ' + element.selector"
                    [value]="requests()[element.id] ?? ''"
                    (input)="write(element.id, $event)"
                  ></textarea>
                  <p class="point__actions">
                    <button
                      type="button"
                      class="button button--small button--primary"
                      [disabled]="busy() || !(requests()[element.id] ?? '').trim()"
                      (click)="send(element)"
                    >Send to agent</button>
                    <button type="button" class="button button--small" [disabled]="busy()" (click)="forget(element)">Remove</button>
                  </p>
                </div>
              </li>
            }
          </ul>
          @if (current.elements.length > 0) {
            <p class="point__muted">Nothing is sent by itself; the agent gets the element, its picture and the likely files as its next prompt.</p>
          }
        </section>
      }
    }
  `,
  styles: `
    .point {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-3);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-md);
      background: var(--color-card);
    }

    .point__head,
    .point__actions {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-2);
      margin: 0;
    }

    .point__title {
      margin: 0;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
      font-weight: 600;
    }

    .point__muted {
      margin: 0;
      color: var(--color-text-muted);
      font-size: var(--font-size-sm);
    }

    .point__list {
      display: flex;
      flex-direction: column;
      gap: var(--space-2);
      margin: 0;
      padding: 0;
      list-style: none;
    }

    /* Onder elkaar: de kaart staat in de smalle rechterkolom van het dossier, naast elkaar blijft er geen ruimte voor tekst. */
    .point__item {
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      align-items: stretch;
    }

    .point__image {
      align-self: flex-start;
      max-width: 100%;
      max-height: 120px;
      border: 1px solid var(--color-border);
      object-fit: contain;
    }

    .point__body {
      display: flex;
      flex: 1;
      flex-direction: column;
      gap: 2px;
      min-width: 0;
    }

    .point__selector,
    .point__text {
      margin: 0;
      overflow-wrap: anywhere;
      font-size: var(--font-size-sm);
    }

    .point__sources {
      margin: 0;
      overflow-wrap: anywhere;
      padding-left: var(--space-3);
      font-size: var(--font-size-sm);
    }

    .point__sources .point__muted {
      margin-left: var(--space-1);
    }

    .point__request {
      width: 100%;
      resize: vertical;
      font: inherit;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class PointAt {

  readonly worktree = input.required<WorktreeInfo>();

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly terminals = inject(TerminalStore);
  private readonly toasts = inject(ToastStore);
  private readonly agentDelivery = inject(AgentDelivery);
  private readonly agents = inject(AgentModelStore);

  protected readonly state = signal<PointedElements | null>(null);
  protected readonly busy = signal(false);
  /** Wat de gebruiker per element schreef. */
  protected readonly requests = signal<Readonly<Record<string, string>>>({});

  private readonly root = computed(() => this.repositories.repository()?.root);

  /** Het pad als tekst: alleen een ander pad leest opnieuw, niet een nieuw object voor dezelfde worktree. */
  private readonly path = computed(() => this.worktree().path);

  constructor() {

    // Een ander pad, of een startcommando dat begon of stopte: opnieuw lezen. Niet bij elke poll van de worktrees
    // (dan is worktree() een nieuw object) en niet als Claude Code in een terminal van werken naar wachten gaat.
    effect(() => {
      const path = this.path();

      this.terminals.commands();
      untracked(() => void this.load(path));
    });

    const stop = this.backend.on(BackendEvent.PointedElementChanged, (path) => {
      if (path === this.worktree().path) {
        void this.load(path);
      }
    });

    inject(DestroyRef).onDestroy(() => stop());
  }

  protected write(id: string, event: Event): void {

    const value = (event.target as HTMLTextAreaElement).value;

    this.requests.update((current) => ({ ...current, [id]: value }));
  }

  protected point(): Promise<void> {

    return this.act((root, path) => this.backend.pointAt(root, path));
  }

  protected stop(): Promise<void> {

    return this.act((root, path) => this.backend.stopPointing(root, path));
  }

  protected forget(element: PointedElement): Promise<void> {

    return this.act((root, path) => this.backend.forgetPointed(root, path, element.id));
  }

  protected async send(element: PointedElement): Promise<void> {

    const request = (this.requests()[element.id] ?? '').trim();

    await this.act(async (root, path) => {
      const delivery = await this.backend.sendPointed(root, path, element.id, request);
      const agent = this.agents.nameAt(path);

      this.agentDelivery.deliver(delivery, {
        sent: `Sent the element to ${agent}.`,
        what: 'the element',
        copied: `Copied the request: paste it into the ${agent} session of this branch.`,
      });
      this.requests.update((current) => ({ ...current, [element.id]: '' }));
    });
  }

  /** Doet `action` voor deze worktree, toont een fout en leest daarna opnieuw. */
  private async act(action: (root: string, path: string) => Promise<unknown>): Promise<void> {

    const root = this.root();
    const { path } = this.worktree();

    if (root === undefined) {
      return;
    }

    this.busy.set(true);

    try {
      await action(root, path);
    } catch (error) {
      this.toasts.error(toAppError(error).message);
    } finally {
      this.busy.set(false);
    }

    await this.load(path);
  }

  private async load(path: string): Promise<void> {

    const root = this.root();

    if (root === undefined) {
      return;
    }

    try {
      const state = await this.backend.pointedElements(root, path);

      if (this.worktree().path === path) {
        this.state.set(state);
      }
    } catch {
      // De worktree kan net weg zijn; dan blijft de stand zoals hij was.
    }
  }
}
