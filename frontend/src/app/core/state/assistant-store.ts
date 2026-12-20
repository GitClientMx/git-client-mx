import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { describeCloudProblem } from '../wails/error-messages';
import {
  AssistantCommand,
  AssistantConfirmation,
  AssistantEventData,
  AssistantPlan,
  AssistantStatus,
  Backend, BackendEvent,
  MCPActions,
  RestorePoint,
  Trouble,
} from '../wails/backend';
import { RepositoryStore } from './repository-store';
import { ToastStore } from './toast-store';
import { shortProviderName } from '../../shared/ai-providers';
import { readStored, writeStored } from '../../shared/storage';

/** Waar een plan of bevestiging staat: wacht op de gebruiker, of is beantwoord of vervallen. */
export type DecisionState = 'waiting' | 'approved' | 'rejected' | 'expired';

/** Eén regel in het gesprek. */
export type ConversationItem =
  | { kind: 'question'; id: number; text: string }
  | { kind: 'answer'; id: number; text: string }
  | { kind: 'progress'; id: number; text: string }
  | { kind: 'command'; id: number; command: AssistantCommand }
  | { kind: 'plan'; id: number; plan: AssistantPlan; state: DecisionState }
  | { kind: 'confirm'; id: number; confirm: AssistantConfirmation; state: DecisionState }
  | { kind: 'restorePoint'; id: number; point: RestorePoint; state: 'available' | 'restoring' | 'restored' }
  | { kind: 'problem'; id: number; problem: string; detail: string }
  | { kind: 'stopped'; id: number };

/** Verdeelt een union op `kind` naar het type van één soort. */
type ItemOf<K extends ConversationItem['kind']> = Extract<ConversationItem, { kind: K }>;

/** Wat een gesprek tot nu toe aan tokens kostte. */
export interface Usage {
  input: number;
  cached: number;
  output: number;
}

const PROBLEMS: Record<string, string> = {
  badKey: 'Anthropic does not accept the key (anymore). Check it in Settings.',
  forbidden: 'This key is not allowed to use this model. Choose another model in Settings.',
  notFound: 'This model is not available for this key. Choose another model in Settings.',
  rateLimit: 'Your Anthropic account has reached its limit (for now). Try again in a moment.',
  overloaded: 'Anthropic is overloaded right now. Try again in a moment.',
  offline: 'No connection to api.anthropic.com.',
  refused: 'The model declined to answer this.',
  tooLong: 'The answer got too long and was cut off; nothing was run. Ask a smaller question.',
  rounds: 'The AI needed too many steps and stopped. Ask it to continue where it left off.',
  confirm: 'This repository is set to show what is sent first, and there was nobody to show it to. Nothing was sent.',
  declined: 'You chose not to send this, so nothing was sent.',
  api: 'The Anthropic API returned an error.',
};

const WIDTH_KEY = 'git-client-mx.assistant.width';
const DEFAULT_WIDTH = 400;
const NO_TROUBLE: Trouble = { title: '', code: '', detail: '' };

/** Wat de gebruiker te lezen krijgt bij een probleem met de API (zie internal/assistant/errors.go). */
export function describeProblem(problem: string, detail = ''): string {

  if (problem === 'cloud') {
    return describeCloudProblem(detail);
  }

  return PROBLEMS[problem] ?? PROBLEMS['api'];
}

const LOCAL_PROBLEMS: Record<string, string> = {
  unreachable: 'The local model could not be reached. Is the server running at the endpoint set in Settings?',
  timeout: 'The local model did not answer in time. Nothing was sent to Claude instead.',
  redirect: 'The local endpoint redirected the request. Redirects are never followed; set the address the server really uses.',
  status: 'The local model returned an error.',
  invalid: 'The local model gave an answer the app cannot read.',
};

/**
 * Wat de gebruiker te lezen krijgt bij een fout van het lokale model; `detail` is "soort: melding". Er is
 * nooit een terugval op Claude, en dat staat erbij.
 */
export function describeLocalProblem(detail: string): string {

  const [kind] = detail.split(':', 1);
  const rest = detail.slice(kind.length + 1).trim();
  const text = LOCAL_PROBLEMS[kind] ?? 'The local model could not give an answer.';

  return rest === '' || kind === 'unreachable' ? text : `${text} (${rest})`;
}

/** De argumenten van git als één regel; met aanhalingstekens waar een argument spaties heeft. */
export function commandLine(args: readonly string[]): string {

  return args.map((arg) => (arg === '' || /[\s"'`$]/.test(arg) ? JSON.stringify(arg) : arg)).join(' ');
}

/**
 * Het gesprek met Claude over de open repository, en het paneel waar het in staat. Claude draait
 * in de backend; hier komen zijn events binnen en gaan de vragen en beslissingen heen. Er is één
 * gesprek tegelijk; een andere repository openen begint opnieuw.
 */
@Injectable({ providedIn: 'root' })
export class AssistantStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly repositories = inject(RepositoryStore);

  private readonly statusState = signal<AssistantStatus | null>(null);
  private readonly openState = signal(false);
  private readonly itemsState = signal<ConversationItem[]>([]);
  private readonly busyState = signal(false);
  private readonly errorState = signal<AppError | null>(null);
  private readonly usageState = signal<Usage | null>(null);

  private conversation: string | null = null;
  private conversationRoot: string | null = null;
  private trouble: Trouble = NO_TROUBLE;
  private nextId = 1;

  /** Of er een sleutel is, en het model; `null` tot het geladen is. */
  readonly status = this.statusState.asReadonly();
  /** Of het paneel open is. */
  readonly open = this.openState.asReadonly();
  readonly items = this.itemsState.asReadonly();
  /** Of Claude bezig is met een antwoord (ook als hij op een beslissing wacht). */
  readonly busy = this.busyState.asReadonly();
  /** Waarom de laatste vraag niet aankwam (hij staat weer in het invoerveld), of de status niet laadde. Een plan of herstelpunt dat mislukt, komt als toast. */
  readonly error = this.errorState.asReadonly();
  /** De tokens van het gesprek tot nu toe. */
  readonly usage = this.usageState.asReadonly();
  /** Wat er in het invoerveld staat; een fout kan er een vraag in zetten. */
  readonly draft = signal('');
  /** De breedte van het paneel; onthouden per machine. */
  readonly width = signal(readWidth());
  readonly hasKey = computed(() => this.statusState()?.hasKey ?? false);
  /** Wie de kleine dingen doet (commitbericht): Claude, of een lokaal model. */
  readonly smallThings = computed(() => this.statusState()?.smallThings ?? null);
  /** Wie het zware werk doet (het gesprek, review, conflicten, de geschiedenis, …): Claude of een aanbieder in de cloud. */
  readonly heavy = computed(() => this.statusState()?.heavy ?? { provider: 'claude', model: '' });
  /** De aanbieder in de cloud die het zware werk doet, of null bij Claude. */
  readonly heavyCloud = computed(() => this.smallThings()?.clouds.find((cloud) => cloud.id === this.heavy().provider) ?? null);
  /** De naam van wie het zware werk doet, voor knoppen en koppen. */
  readonly heavyName = computed(() => this.heavyCloud()?.name ?? 'Claude');
  /** De korte naam van wie het zware werk doet, voor in een knop of een zin: "Suggest with Mistral", "Gemini found 2 warnings". */
  readonly heavyLabel = computed(() => shortProviderName(this.heavy().provider));
  /** Naar wie de tekst van het zware werk gaat, voor "The diff is sent to …": Anthropic, of de aanbieder in de cloud. */
  readonly heavySentTo = computed(() => this.heavyCloud()?.name ?? 'Anthropic');
  /** Het model van het zware werk, voor de kop van het paneel. */
  readonly heavyModelName = computed(() => (this.heavyCloud() === null ? this.modelName() : this.heavy().model));
  /**
   * Of zwaar werk gevraagd kan worden: met Claude is de sleutel van Claude nodig; met een aanbieder in de cloud niet (ontbreekt
   * diens sleutel of model, dan zegt de backend `assistant_cloud_setup`).
   */
  readonly heavyReady = computed(() => this.heavyCloud() !== null || this.hasKey());
  /** Wie het commitbericht schrijft: "claude", "local" of een aanbieder in de cloud. */
  readonly commitProvider = computed(() => this.providerOf('commit_message'));
  /** Of het commitbericht naar een lokaal model gaat. */
  readonly usesLocal = computed(() => this.commitProvider() === 'local');
  /** De aanbieder in de cloud die het commitbericht schrijft, of null. */
  readonly commitCloud = computed(() => this.smallThings()?.clouds.find((cloud) => cloud.id === this.commitProvider()) ?? null);
  /** Het stuk antwoord dat een lokaal model tot nu toe streamde, per functie; leeg als er niets stroomt. */
  readonly streamed = signal<{ name: string; text: string }>({ name: '', text: '' });
  /**
   * Of een commitbericht voorgesteld kan worden: met Claude is de sleutel van Claude nodig, met het lokale model of een
   * aanbieder in de cloud niet (die heeft een eigen sleutel; ontbreekt die, dan zegt de backend `assistant_cloud_setup`).
   */
  readonly canSuggestMessage = computed(() => this.commitProvider() !== 'claude' || this.hasKey());
  readonly modelName = computed(() => {
    const status = this.statusState();

    return status?.models.find((model) => model.id === status.model)?.name ?? status?.model ?? '';
  });
  /** Of Claude op de gebruiker wacht: een plan of een bevestiging. */
  readonly waiting = computed(() => this.itemsState().some((item) => (item.kind === 'plan' || item.kind === 'confirm') && item.state === 'waiting'));

  constructor() {

    const stop = this.backend.on(BackendEvent.AssistantEvent, (event) => this.receive(event));

    inject(DestroyRef).onDestroy(stop);

    // Een gesprek hoort bij één repository: sluiten of wisselen begint opnieuw.
    effect(() => {
      const root = this.repositories.repository()?.root ?? null;

      untracked(() => {
        if (this.conversationRoot !== null && this.conversationRoot !== root) {
          this.reset();
        }
      });
    });

    effect(() => {
      const width = this.width();

      writeStored(WIDTH_KEY, String(width));
    });

    void this.loadStatus();
  }

  /** Laadt of er een sleutel is. */
  async loadStatus(): Promise<void> {

    try {
      this.statusState.set(await this.backend.assistantStatus());
    } catch (error) {
      this.errorState.set(toAppError(error));
    }
  }

  /** Controleert en bewaart de sleutel; gooit een AppError als Anthropic hem niet accepteert. */
  async saveKey(key: string): Promise<void> {

    this.statusState.set(await this.backend.saveAssistantKey(key));
  }

  /** Haalt de sleutel weg. */
  async removeKey(): Promise<void> {

    this.statusState.set(await this.backend.removeAssistantKey());
  }

  /** Bewaart welke acties van de app Claude als stap van een plan mag voorstellen. */
  async saveActions(actions: MCPActions): Promise<void> {

    this.statusState.set(await this.backend.saveAssistantActions(actions));
  }

  /** Kiest het model voor de volgende vragen. */
  async saveModel(model: string): Promise<void> {

    this.statusState.set(await this.backend.saveAssistantModel(model));
  }

  /**
   * Kiest wie de kleine dingen doet. Staat het eindpunt niet op deze computer, dan moet `confirmRemote`
   * waar zijn; de backend weigert anders met `assistant_local_endpoint`.
   */
  async saveSmallThings(provider: string, endpoint: string, model: string, confirmRemote: boolean): Promise<void> {

    this.statusState.set(await this.backend.saveSmallThings(provider, endpoint, model, confirmRemote));
  }

  /** Wie een kleine functie doet: "claude", "local" of een aanbieder in de cloud ("mistral", "gemini", "openai"). */
  providerOf(name: string): string {

    const things = this.statusState()?.smallThings;

    return things?.functions.find((entry) => entry.name === name)?.provider ?? things?.provider ?? 'claude';
  }

  /** Kiest wie één kleine functie doet; leeg laat hem de standaard volgen. */
  async saveSmallFunction(name: string, provider: string): Promise<void> {

    this.statusState.set(await this.backend.saveSmallFunction(name, provider));
  }

  /** Bewaart de sleutel van het lokale eindpunt in de kluis; leeg haalt hem weg. */
  async saveLocalKey(key: string): Promise<void> {

    this.statusState.set(await this.backend.saveLocalKey(key));
  }

  /** Controleert en bewaart de sleutel van een aanbieder in de cloud; leeg haalt hem weg. Een verkeerde sleutel geeft `assistant_key_rejected`. */
  async saveCloudKey(provider: string, key: string): Promise<void> {

    this.statusState.set(await this.backend.saveCloudKey(provider, key));
  }

  /** De chatmodellen die een aanbieder in de cloud nu aanbiedt. */
  cloudModels(provider: string): Promise<string[]> {

    return this.backend.cloudModels(provider);
  }

  /** Bewaart wie het zware werk doet: "claude", of een aanbieder in de cloud met een model. */
  async saveHeavy(provider: string, model: string): Promise<void> {

    this.statusState.set(await this.backend.saveHeavy(provider, model));
  }

  /** Kiest het model van een aanbieder in de cloud. */
  async saveCloudModel(provider: string, model: string): Promise<void> {

    this.statusState.set(await this.backend.saveCloudModel(provider, model));
  }

  /** Wist het gestreamde antwoord, voor een nieuwe aanroep van een kleine functie. */
  clearStreamed(): void {

    this.streamed.set({ name: '', text: '' });
  }

  toggle(): void {

    this.openState.update((open) => !open);
  }

  show(): void {

    this.openState.set(true);
  }

  hide(): void {

    this.openState.set(false);
  }

  /**
   * Opent het paneel met een nieuw gesprek over een fout, en vraagt Claude meteen om hulp. Zonder
   * sleutel staat de vraag klaar in het invoerveld, voor na het koppelen.
   */
  async solve(trouble: Trouble, question: string): Promise<void> {

    this.openState.set(true);
    this.reset();
    this.trouble = trouble;

    if (this.heavyReady() && this.repositories.isOpen()) {
      await this.ask(question);
    } else {
      this.draft.set(question);
    }
  }

  /** Stelt een vraag; zonder gesprek begint er een. */
  async ask(question: string): Promise<void> {

    const text = question.trim();
    const root = this.repositories.repository()?.root;

    if (text === '' || root === undefined || this.busyState()) {
      return;
    }

    this.errorState.set(null);
    this.busyState.set(true);
    this.push({ kind: 'question', text });
    this.draft.set('');

    try {
      if (this.conversation === null) {
        // Vóór de await: wisselt de repository tijdens het starten, dan ziet het effect dat dit
        // gesprek bij een andere repository hoort en begint het opnieuw.
        this.conversationRoot = root;
        const started = await this.backend.startAssistant(root, this.trouble);

        // Intussen gewisseld (reset zette de root terug): dit gesprek is van de vorige repository.
        if (this.conversationRoot !== root) {
          void this.backend.closeAssistant(started).catch(() => undefined);

          return;
        }

        this.conversation = started;
      }

      await this.backend.askAssistant(this.conversation, text);
    } catch (error) {
      const appError = toAppError(error);

      this.busyState.set(false);
      this.errorState.set(appError);

      // De vraag kwam niet aan: terug in het invoerveld, en niet in het gesprek.
      this.itemsState.update((items) => items.slice(0, -1));
      this.draft.set(text);

      if (appError.code === 'assistant_no_conversation') {
        this.conversation = null;
      }
    }
  }

  /** Het antwoord op een plan of een bevestiging. */
  async decide(item: ItemOf<'plan'> | ItemOf<'confirm'>, approved: boolean, note = ''): Promise<void> {

    if (this.conversation === null || item.state !== 'waiting') {
      return;
    }

    const request = item.kind === 'plan' ? item.plan.id : item.confirm.id;

    this.update(item.id, { state: approved ? 'approved' : 'rejected' });

    try {
      await this.backend.decideAssistant(this.conversation, request, approved, note.trim());
    } catch (error) {
      this.update(item.id, { state: 'expired' });
      this.toasts.failure(error);
    }
  }

  /** Breekt het antwoord af; een plan dat wacht, gaat niet door. */
  async stop(): Promise<void> {

    if (this.conversation !== null) {
      await this.backend.stopAssistant(this.conversation).catch(() => undefined);
    }
  }

  /** Zet de repository terug naar het herstelpunt van een plan. */
  async restore(item: ItemOf<'restorePoint'>): Promise<boolean> {

    const root = this.repositories.repository()?.root;

    if (root === undefined || item.state !== 'available') {
      return false;
    }

    this.update(item.id, { state: 'restoring' });

    try {
      await this.backend.restore(root, item.point.id);
      this.update(item.id, { state: 'restored' });

      return true;
    } catch (error) {
      this.update(item.id, { state: 'available' });
      this.toasts.failure(error);

      return false;
    }
  }

  /** Begint een nieuw gesprek; het oude gaat dicht, ook als Claude nog bezig was. */
  reset(): void {

    if (this.conversation !== null) {
      void this.backend.closeAssistant(this.conversation).catch(() => undefined);
    }

    this.conversation = null;
    this.conversationRoot = null;
    this.trouble = NO_TROUBLE;
    this.itemsState.set([]);
    this.busyState.set(false);
    this.errorState.set(null);
    this.usageState.set(null);
  }

  dismissError(): void {

    this.errorState.set(null);
  }

  private receive(event: AssistantEventData): void {

    // Een stuk van een antwoord dat een lokaal model streamt: het hoort bij een repository, niet bij het gesprek.
    if (event.type === 'smallText') {
      if (event.conversation === this.repositories.repository()?.root) {
        this.streamed.update((current) => ({ name: event.detail, text: (current.name === event.detail ? current.text : '') + event.text }));
      }

      return;
    }

    if (event.conversation !== this.conversation) {
      return;
    }

    switch (event.type) {
      case 'text':
        this.appendText(event.text);
        break;
      case 'progress':
        this.push({ kind: 'progress', text: event.text });
        break;
      case 'command':
        if (event.command !== null) {
          this.push({ kind: 'command', command: event.command });
        }

        break;
      case 'plan':
        if (event.plan !== null) {
          this.push({ kind: 'plan', plan: event.plan, state: 'waiting' });
        }

        break;
      case 'confirm':
        if (event.confirm !== null) {
          this.push({ kind: 'confirm', confirm: event.confirm, state: 'waiting' });
        }

        break;
      case 'restorePoint':
        if (event.restorePoint !== null) {
          this.push({ kind: 'restorePoint', point: event.restorePoint, state: 'available' });
        }

        break;
      case 'done':
        this.finish();
        this.usageState.update((usage) => ({
          input: (usage?.input ?? 0) + event.inputTokens,
          cached: (usage?.cached ?? 0) + event.cachedTokens,
          output: (usage?.output ?? 0) + event.outputTokens,
        }));
        break;
      case 'stopped':
        this.finish();
        this.push({ kind: 'stopped' });
        break;
      case 'error':
        this.finish();
        this.push({ kind: 'problem', problem: event.problem, detail: event.detail });
        break;
    }
  }

  /** Het antwoord is klaar: wat nog op de gebruiker wachtte, vervalt. */
  private finish(): void {

    this.busyState.set(false);
    this.itemsState.update((items) =>
      items.map((item) => ((item.kind === 'plan' || item.kind === 'confirm') && item.state === 'waiting' ? { ...item, state: 'expired' } : item)),
    );
  }

  private appendText(text: string): void {

    this.itemsState.update((items) => {
      const last = items.at(-1);

      if (last?.kind === 'answer') {
        return [...items.slice(0, -1), { ...last, text: last.text + text }];
      }

      // Het witregel-scheidingsteken tussen twee rondes hoort niet aan het begin van een nieuw blok.
      const start = text.trimStart();

      return start === '' ? items : [...items, { kind: 'answer', id: this.nextId++, text: start }];
    });
  }

  private push(item: DistributiveOmit<ConversationItem, 'id'>): void {

    this.itemsState.update((items) => [...items, { ...item, id: this.nextId++ }]);
  }

  private update(id: number, changes: Partial<{ state: string }>): void {

    this.itemsState.update((items) => items.map((item) => (item.id === id ? ({ ...item, ...changes } as ConversationItem) : item)));
  }
}

/** Omit per lid van een union, zodat elke soort zijn eigen velden houdt. */
type DistributiveOmit<T, K extends PropertyKey> = T extends unknown ? Omit<T, K> : never;

function readWidth(): number {

  const stored = Number(readStored(WIDTH_KEY));

  return Number.isFinite(stored) && stored >= 300 ? stored : DEFAULT_WIDTH;
}
