import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { Backend, BlockResolution, ConflictFile, ConflictIntents, ConflictResolution, MergeToolResult } from '../wails/backend';
import { describeProblem } from './assistant-store';
import { SentGate, sendGated } from './prompt-gate';
import { ChangesStore } from './changes-store';
import { RepositoryStore } from './repository-store';
import { Latest } from './latest';
import { ActionState } from './action-state';
import { ToastStore } from './toast-store';

/** Hoe markeren als opgelost afliep; bij `markers` staan er nog conflictmarkeringen in. */
export type MarkOutcome = 'done' | 'markers' | 'failed';

/** Wat er in de editor stond, met de samenvoeging waar het van uitging. */
interface Draft {
  merged: string;
  text: string;
}

/**
 * Het bestand met een conflict dat bij Wijzigingen gekozen is: de versies voor de merge-editor,
 * en het oplossen ervan.
 *
 * Wat er in de editor getypt is, blijft per bestand bewaard zolang git dezelfde samenvoeging
 * geeft; zo gaat er niets verloren als je even een ander bestand bekijkt.
 */
@Injectable({ providedIn: 'root' })
export class ConflictStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly toasts = inject(ToastStore);

  private readonly fileState = signal<ConflictFile | null>(null);
  private readonly loadingState = signal(false);
  private readonly intentsState = signal<ConflictIntents | null>(null);
  private readonly errorState = signal<AppError | null>(null);
  private readonly action = new ActionState();
  private readonly suggestingState = signal(false);
  private readonly drafts = new Map<string, Draft>();
  private readonly rememberState = signal(false);
  private readonly request = new Latest();
  private readonly rememberRequest = new Latest();

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  /** Het pad van het gekozen bestand met een conflict, of `null`. */
  private readonly path = computed(() => {
    const selection = this.changes.selection();

    return selection?.area === 'conflicted' ? selection.path : null;
  });

  readonly file = this.fileState.asReadonly();
  /** Of git onthoudt hoe je conflicten oplost (rerere), voor deze repository. */
  readonly remembering = this.rememberState.asReadonly();
  readonly loading = this.loadingState.asReadonly();
  /** Wat elke kant van de conflicten in dit bestand wilde; `null` zolang het laadt of als het niet te vinden was. */
  readonly intents = this.intentsState.asReadonly();
  /** Waarom het bestand niet geladen kon worden. */
  readonly error = this.errorState.asReadonly();
  /** Waarom het oplossen mislukte. */
  readonly actionError = this.action.error;
  readonly busy = this.action.busy;
  /** Of Claude een voorstel aan het maken is. */
  readonly suggesting = this.suggestingState.asReadonly();

  /** De tekst om de editor mee te beginnen: het bewaarde concept, of de samenvoeging van git. */
  readonly initialText = computed(() => {
    const file = this.fileState();

    if (file === null) {
      return '';
    }

    const draft = this.drafts.get(file.path);

    return draft !== undefined && draft.merged === file.merged ? draft.text : file.merged;
  });

  constructor() {

    effect(() => {
      this.root();
      untracked(() => this.drafts.clear());
    });

    effect(() => {
      const root = this.root();
      const path = this.path();

      untracked(() => void this.load(root, path));
    });

    effect(() => {
      const root = this.root();

      untracked(() => void this.loadRemember(root));
    });
  }

  private async loadRemember(root: string | null): Promise<void> {

    const isCurrent = this.rememberRequest.next();

    if (root === null) {
      this.rememberState.set(false);

      return;
    }

    let remember = false;

    try {
      remember = await this.backend.rememberResolutions(root);
    } catch {
      // Niet te lezen telt als uit.
    }

    if (isCurrent()) {
      this.rememberState.set(remember);
    }
  }

  /** Zet rerere aan of uit voor deze repository. Het geldt voor conflicten die daarna ontstaan. */
  async setRemember(enabled: boolean): Promise<void> {

    const root = this.root();

    if (root === null) {
      return;
    }

    const result = await this.action.run(() => this.backend.setRememberResolutions(root, enabled));

    if (result.ok && root === this.root()) {
      this.rememberState.set(enabled);
    }
  }

  /**
   * Gebruikt de oplossing die git onthield: de tekst in de werkmap wordt het resultaat en het bestand is opgelost.
   * Zonder onthouden oplossing doet het niets.
   */
  useRemembered(): Promise<boolean> {

    const file = this.fileState();

    return file?.remembered === true ? this.save(file.rememberedText) : Promise.resolve(false);
  }

  /** Laat git de onthouden oplossing van dit conflict vergeten; het bestand krijgt weer zijn markeringen. */
  async forgetRemembered(): Promise<void> {

    const file = this.fileState();

    if (file === null || !(await this.act((root, path) => this.backend.forgetResolution(root, path)))) {
      return;
    }

    await this.reload();
  }

  /** Onthoudt wat er in de editor staat. */
  keepDraft(text: string): void {

    const file = this.fileState();

    if (file !== null) {
      this.drafts.set(file.path, { merged: file.merged, text });
    }
  }

  /** Vergeet het concept en haalt het bestand opnieuw op: de editor begint weer met de samenvoeging van git. */
  reload(): Promise<void> {

    const file = this.fileState();

    if (file === null) {
      return Promise.resolve();
    }

    this.drafts.delete(file.path);
    this.fileState.set(null);
    this.intentsState.set(null);

    return this.load(this.root(), file.path);
  }

  /** Laat Claude elk conflict in text oplossen; `null` als dat niet lukte (de reden komt in een toast) of je annuleerde. */
  async suggest(text: string, gate?: SentGate): Promise<BlockResolution[] | null> {

    const root = this.root();
    const file = this.fileState();

    if (root === null || file === null || this.suggestingState()) {
      return null;
    }

    this.suggestingState.set(true);

    try {
      // Vraagt de repository om bevestiging vooraf (nice 72), dan toont `gate` eerst wat er naar Claude gaat.
      return await sendGated(this.backend, root, gate, {
        preview: () => this.backend.previewResolution(root, file.path, text, file.oursLabel, file.theirsLabel),
        send: (id, excluded) => this.backend.sendResolution(root, id, excluded),
        direct: () => this.backend.suggestResolution(root, file.path, text, file.oursLabel, file.theirsLabel),
      });
    } catch (error) {
      const appError = toAppError(error);

      // Een probleem van Claude zelf (geen sleutel, te veel tekst) zegt de assistent in eigen woorden.
      if (appError.code === 'assistant_problem') {
        this.toasts.error(describeProblem(appError.detail.split(':')[0]));
      } else {
        this.toasts.failure(appError);
      }

      return null;
    } finally {
      this.suggestingState.set(false);
    }
  }

  /** Lost het conflict op met een hele kant, of door het bestand te verwijderen. */
  resolve(resolution: ConflictResolution): Promise<boolean> {

    return this.act((root, path) => this.backend.resolveConflict(root, path, resolution));
  }

  /** Lost het conflict op met de tekst uit de editor. */
  save(text: string): Promise<boolean> {

    return this.act((root, path) => this.backend.saveConflict(root, path, text));
  }

  /**
   * Laat de merge-tool het conflict oplossen en wacht tot hij sluit. Het bestand verandert niet: de aanroeper vraagt of het
   * resultaat blijft en bewaart het dan met `save`. `null` als het niet lukte (de fout staat in `actionError`).
   */
  async runMergeTool(command: string): Promise<MergeToolResult | null> {

    const root = this.root();
    const file = this.fileState();

    if (root === null || file === null || this.action.busy()) {
      return null;
    }

    const result = await this.action.run(() => this.backend.openMergeTool(root, command, file.path));

    return result.ok ? result.value : null;
  }

  /** Markeert het bestand als opgelost zoals het in de werkmap staat. */
  async markResolved(force: boolean): Promise<MarkOutcome> {

    let markers = false;
    const ok = await this.act(async (root, path) => {
      try {
        await this.backend.markResolved(root, path, force);
      } catch (error) {
        markers = toAppError(error).code === 'markers_remaining';
        throw error;
      }
    }, (error) => error.code !== 'markers_remaining');

    if (ok) {
      return 'done';
    }

    return markers ? 'markers' : 'failed';
  }

  /** Verbergt de fout van de laatste actie. */
  dismissActionError(): void {

    this.action.clear();
  }

  private async load(root: string | null, path: string | null): Promise<void> {

    const isCurrent = this.request.next();

    this.action.clear();

    if (root === null || path === null) {
      this.fileState.set(null);
      this.intentsState.set(null);
      this.errorState.set(null);
      this.loadingState.set(false);

      return;
    }

    // Hetzelfde bestand opnieuw gekozen: wat er in de editor staat, blijft staan.
    if (this.fileState()?.path === path) {
      return;
    }

    this.loadingState.set(true);
    this.fileState.set(null);
    this.intentsState.set(null);

    try {
      const file = await this.backend.conflictFile(root, path);

      if (isCurrent()) {
        this.fileState.set(file);
        this.errorState.set(null);
        void this.loadIntents(root, path, isCurrent);
      }
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.loadingState.set(false);
      }
    }
  }

  /** De intenties horen erbij, maar een conflict oplossen hoort er niet door te mislukken: een fout is geen intentie. */
  private async loadIntents(root: string, path: string, isCurrent: () => boolean): Promise<void> {

    try {
      const intents = await this.backend.conflictIntents(root, path);

      if (isCurrent()) {
        this.intentsState.set(intents);
      }
    } catch {
      // Zonder intenties werkt de editor zoals voorheen.
    }
  }

  /**
   * Voert een oplossing uit voor het gekozen bestand. `report` zegt of een fout getoond moet
   * worden; een fout die de aanroeper zelf afhandelt, hoeft dat niet.
   */
  private async act(action: (root: string, path: string) => Promise<void>, report: (error: AppError) => boolean = () => true): Promise<boolean> {

    const root = this.root();
    const file = this.fileState();

    if (root === null || file === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(
      async () => {
        await action(root, file.path);
        this.drafts.delete(file.path);
      },
      { report, after: () => this.changes.refresh() },
    );

    return result.ok;
  }
}
