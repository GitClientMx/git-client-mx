import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, DestroyRef, computed, effect, inject, signal, untracked } from '@angular/core';

import { RepositoryStore } from '../../core/state/repository-store';
import { AppError, toAppError } from '../../core/wails/app-error';
import {
  Backend,
  BackendEvent,
  Operation,
  ProjectCatalog,
  ProjectGoal,
  ProjectPlan,
  ProjectRequest,
  ProjectResult,
  ScaffoldProgress,
  ScaffoldState,
  StarterTemplates,
  ToolStatus,
} from '../../core/wails/backend';
import { describeError } from '../../core/wails/error-messages';
import { publishRepository } from '../publish/publish-dialog';
import { ChangedText, InputText } from '../../shared/ui/field-events';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import {
  GOAL_CARDS,
  GoalChoice,
  STEP_LABELS,
  extraPaths,
  extrasFor,
  moduleName,
  projectNameError,
  recipesFor,
  rememberTemplate,
  rememberedTemplates,
  suggestFromText,
  templateSourceError,
} from './new-project';
import { defaultLocation, joinPath, rememberLocation } from './new-repository';

/** Wat de wizard nodig heeft: de map die vooraf ingevuld staat. */
export interface NewProjectContext {
  location: string;
}

/** Hoe de wizard sloot: het nieuwe project, en of het daarna naar een forge moet. */
export interface NewProjectOutcome {
  path: string;
  name: string;
  branch: string;
  publish: boolean;
}

/** Hoe een stap van het maken ervoor staat. */
type RunState = 'waiting' | 'running' | 'done' | 'failed' | 'skipped';

interface StepRun {
  state: RunState;
  detail: string;
}

/** Zoveel tekens van de uitvoer van de generator blijven in beeld; de rest is al voorbij. */
const MAX_LOG = 60_000;

const RUN_STATES: Partial<Record<ScaffoldState, RunState>> = {
  [ScaffoldState.ScaffoldRunning]: 'running',
  [ScaffoldState.ScaffoldDone]: 'done',
  [ScaffoldState.ScaffoldFailed]: 'failed',
  [ScaffoldState.ScaffoldSkipped]: 'skipped',
};

/**
 * De wizard New project: van "wat wil je maken" naar een repository met een skelet dat bouwt, getest is en gecommit. Hij vraagt
 * het doel, de stack (een recept met de officiële generator van zijn ecosysteem), wat er vanaf dag één bij moet en waar het komt;
 * daarna toont hij elk commando voordat er iets draait. De kennis per ecosysteem staat in de backend (package scaffold).
 */
@Component({
  selector: 'app-new-project-wizard',
  imports: [InputText, ChangedText, Icon],
  templateUrl: './new-project-wizard.html',
  styleUrl: './new-project-wizard.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class NewProjectWizard {

  private readonly backend = inject(Backend);
  protected readonly ref = inject<DialogRef<NewProjectOutcome | null>>(DialogRef);

  protected readonly steps = STEP_LABELS;
  protected readonly goals = GOAL_CARDS;

  protected readonly catalog = signal<ProjectCatalog | null>(null);
  protected readonly loadError = signal<AppError | null>(null);
  protected readonly step = signal(0);

  // --- Goal en Stack ---
  protected readonly goal = signal<GoalChoice>(ProjectGoal.GoalDesktop);
  protected readonly description = signal('');
  protected readonly suggestion = signal<string | null>(null);
  protected readonly recipeId = signal('');
  protected readonly recipes = computed(() => {

    const catalog = this.catalog();

    return catalog === null ? [] : recipesFor(catalog, this.goal());
  });
  protected readonly recipe = computed(() => this.recipes().find((item) => item.id === this.recipeId()) ?? null);
  protected readonly choice = signal('');
  /** Het adres van de sjabloon-repository, bij het recept dat er een nodig heeft. */
  protected readonly source = signal('');
  protected readonly templates = signal(rememberedTemplates());
  protected readonly sourceError = computed(() => templateSourceError(this.source().trim()));
  protected readonly needsSource = computed(() => this.recipe()?.needsSource === true);
  protected readonly tools = signal<ToolStatus[]>([]);
  protected readonly checkingTools = signal(false);
  protected readonly missingTools = computed(() => this.tools().filter((tool) => !tool.found));

  // --- Conditions ---
  protected readonly extras = signal<string[]>([]);
  protected readonly forge = signal('forgejo');
  protected readonly gitignore = signal(true);
  protected readonly starter = signal<StarterTemplates>({ gitignores: [], licenses: [], holder: '' });
  protected readonly license = signal('');
  protected readonly customHolder = signal<string | null>(null);
  protected readonly holder = computed(() => this.customHolder() ?? this.starter().holder);
  protected readonly year = signal(String(new Date().getFullYear()));
  protected readonly needsHolder = computed(() => this.license() === 'MIT');
  protected readonly availableExtras = computed(() => {

    const catalog = this.catalog();

    return catalog === null ? [] : extrasFor(catalog, this.recipe());
  });

  // --- Location ---
  protected readonly parent = signal(inject<NewProjectContext>(DIALOG_DATA).location);
  protected readonly name = signal('');
  private readonly defaultBranch = signal('main');
  protected readonly customBranch = signal<string | null>(null);
  protected readonly branch = computed(() => this.customBranch() ?? this.defaultBranch());
  protected readonly publish = signal(false);
  protected readonly nameError = computed(() => projectNameError(this.recipe(), this.name().trim()));
  protected readonly holderError = computed(() => {

    if (!this.needsHolder()) {
      return null;
    }

    if (this.holder().trim() === '') {
      return 'Fill in the name of the copyright holder.';
    }

    return /^\d{4}$/.test(this.year().trim()) ? null : 'Use a year of four digits.';
  });

  protected readonly request = computed<ProjectRequest | null>(() => {

    const recipe = this.recipe();
    const name = this.name().trim();
    const parent = this.parent().trim();

    if (recipe === null || name === '' || parent === '' || this.nameError() !== null || this.holderError() !== null) {
      return null;
    }

    const source = recipe.needsSource ? this.source().trim() : '';

    if (recipe.needsSource && (source === '' || this.sourceError() !== null)) {
      return null;
    }

    const extras = new Set(this.availableExtras().map((extra) => extra.id));

    return {
      recipe: recipe.id,
      choice: this.choice(),
      source,
      parent,
      name,
      branch: this.branch().trim(),
      extras: this.extras().filter((id) => extras.has(id)),
      forge: this.forge(),
      gitignore: this.gitignore(),
      license: this.license(),
      holder: this.needsHolder() ? this.holder().trim() : '',
      year: this.needsHolder() ? Number(this.year().trim()) : 0,
    };
  });

  // --- Review ---
  protected readonly plan = signal<ProjectPlan | null>(null);
  protected readonly planError = signal<AppError | null>(null);
  private planSequence = 0;

  /** De boom rechts: die van het plan zodra het er is, en daarvoor wat de wizard zelf al weet. */
  protected readonly tree = computed(() => {

    const plan = this.plan();

    if (plan !== null && this.request() !== null) {
      return plan.tree;
    }

    const recipe = this.recipe();

    if (recipe === null) {
      return [];
    }

    const name = this.name().trim() || 'MyProject';
    const ciPath = this.catalog()?.forges.find((forge) => forge.id === this.forge())?.path ?? '';
    const generated = recipe.preview.map((path) => ({ path: path.replace('<Name>', name).replace('<module>', moduleName(name)), app: false }));
    const own = [
      ...(this.gitignore() ? ['.gitignore'] : []),
      ...(this.license() !== '' ? ['LICENSE'] : []),
      ...this.extras().filter((id) => this.availableExtras().some((extra) => extra.id === id)).flatMap((id) => extraPaths(id, ciPath)),
    ];

    return [...generated, ...own.map((path) => ({ path, app: true }))];
  });

  // --- Create ---
  protected readonly creating = signal(false);
  protected readonly runs = signal<StepRun[]>([]);
  protected readonly log = signal('');
  protected readonly result = signal<ProjectResult | null>(null);
  protected readonly createError = signal<AppError | null>(null);
  protected readonly cancelled = signal(false);
  private current: Operation<ProjectResult> | null = null;

  protected readonly canNext = computed(() => {

    switch (this.step()) {
      case 0:
        return this.catalog() !== null;
      case 1:
        return this.recipe() !== null && (!this.needsSource() || (this.source().trim() !== '' && this.sourceError() === null));
      case 2:
        return this.holderError() === null;
      case 3:
        return this.plan() !== null && this.request() !== null;
      default:
        return false;
    }
  });
  protected readonly canCreate = computed(() => this.plan() !== null && this.request() !== null && this.missingTools().length === 0 && !this.checkingTools());

  constructor() {

    void this.load();

    // Een ander doel: blijft het recept erbij horen, dan blijft het; anders het eerste dat past.
    effect(() => {

      const recipes = this.recipes();

      if (recipes.length > 0 && !recipes.some((recipe) => recipe.id === untracked(this.recipeId))) {
        this.recipeId.set(recipes[0].id);
      }
    });

    // Een ander recept: de standaardvariant, en kijken of zijn programma's er zijn.
    effect(() => {

      const recipe = this.recipe();

      untracked(() => {

        this.choice.set(recipe?.choices[0]?.id ?? '');
        void this.checkTools(false);
      });
    });

    // Vanaf Location vraagt de wizard de backend om het plan, zodat een naam die niet mag meteen te zien is.
    effect(() => {

      const request = this.request();
      const step = this.step();

      if (step >= 3 && step < 5) {
        untracked(() => void this.loadPlan(request));
      }
    });

    const stop = this.backend.on(BackendEvent.ScaffoldProgress, (progress) => this.onProgress(progress));

    inject(DestroyRef).onDestroy(() => {

      stop();
      this.current?.cancel();
    });
  }

  protected isExtraOn(id: string): boolean {

    return this.extras().includes(id);
  }

  protected toggleExtra(id: string): void {

    this.extras.update((list) => (list.includes(id) ? list.filter((item) => item !== id) : [...list, id]));
  }

  protected pickGoal(goal: GoalChoice): void {

    this.goal.set(goal);
    this.suggestion.set(null);
  }

  protected suggest(): void {

    const catalog = this.catalog();

    if (catalog === null) {
      return;
    }

    const { goal, recipe } = suggestFromText(catalog, this.description());

    if (goal === null && recipe === null) {
      this.suggestion.set('No goal or stack found in the description. Pick one below.');

      return;
    }

    this.goal.set(goal ?? 'all');

    if (recipe !== null) {
      this.recipeId.set(recipe);
    }

    const chosen = catalog.recipes.find((item) => item.id === recipe);
    const goalLabel = GOAL_CARDS.find((card) => card.id === (goal ?? 'all'))?.label ?? 'Something else';

    this.suggestion.set(chosen === undefined ? `Suggested: ${goalLabel}.` : `Suggested: ${goalLabel} with ${chosen.name}. Change it if it does not fit.`);
  }

  protected go(step: number): void {

    if (step < this.step() && !this.creating() && this.result() === null) {
      this.step.set(step);
    }
  }

  protected next(): void {

    if (this.canNext()) {
      this.step.update((step) => step + 1);
    }
  }

  protected back(): void {

    if (this.step() > 0 && this.step() < 5) {
      this.step.update((step) => step - 1);
    }
  }

  protected async choose(): Promise<void> {

    try {
      const path = await this.backend.chooseDirectory('Choose the folder the project goes in');

      if (path !== null) {
        this.parent.set(path);
      }
    } catch (error) {
      this.planError.set(toAppError(error));
    }
  }

  protected async checkTools(fresh: boolean): Promise<void> {

    const recipe = this.recipe();

    if (recipe === null) {
      this.tools.set([]);

      return;
    }

    this.checkingTools.set(true);

    try {
      const tools = await this.backend.checkTools(recipe.tools, fresh);

      if (this.recipe()?.id === recipe.id) {
        this.tools.set(tools);
      }
    } catch {
      // Zonder uitkomst blijft de lijst leeg; de generator zegt het zelf als iets ontbreekt.
      this.tools.set([]);
    } finally {
      this.checkingTools.set(false);
    }
  }

  protected toolName(id: string): string {

    return this.catalog()?.tools.find((tool) => tool.id === id)?.name ?? id;
  }

  protected toolInstall(id: string): string {

    return this.catalog()?.tools.find((tool) => tool.id === id)?.install ?? '';
  }

  protected problem(error: AppError | null): string | null {

    return error === null ? null : describeError(error);
  }

  protected target(): string | null {

    const parent = this.parent().trim();
    const name = this.name().trim();

    return parent === '' || name === '' ? null : joinPath(parent, name);
  }

  protected async create(): Promise<void> {

    const request = this.request();
    const plan = this.plan();

    if (request === null || plan === null || !this.canCreate()) {
      return;
    }

    this.step.set(5);
    this.creating.set(true);
    this.cancelled.set(false);
    this.createError.set(null);
    this.result.set(null);
    this.log.set('');
    this.runs.set(plan.steps.map(() => ({ state: 'waiting', detail: '' })));
    this.current = this.backend.createProject(request);

    try {
      this.result.set(await this.current.result);
      rememberLocation(request.parent);

      if (request.source !== '') {
        rememberTemplate(request.source);
      }
    } catch (error) {
      const appError = toAppError(error);

      if (appError.code === 'cancelled') {
        this.cancelled.set(true);
      } else {
        this.createError.set(appError);
      }
    } finally {
      this.current = null;
      this.creating.set(false);
    }
  }

  protected cancel(): void {

    if (this.creating()) {
      this.current?.cancel();

      return;
    }

    this.ref.close(null);
  }

  /** Terug naar Review na een mislukte of afgebroken poging; de map is weer weg. */
  protected retry(): void {

    this.createError.set(null);
    this.cancelled.set(false);
    this.step.set(4);
  }

  protected finish(): void {

    const result = this.result();

    if (result !== null) {
      this.ref.close({ path: result.dest, name: this.name().trim(), branch: this.branch().trim(), publish: this.publish() });
    }
  }

  protected runLabel(run: StepRun | undefined): string {

    switch (run?.state) {
      case 'running':
        return 'Running…';
      case 'done':
        return 'Done';
      case 'failed':
        return 'Failed';
      case 'skipped':
        return 'Skipped';
      default:
        return 'Waiting';
    }
  }

  private onProgress(progress: ScaffoldProgress): void {

    if (!this.creating() || progress.dest !== this.plan()?.dest) {
      return;
    }

    if (progress.state === ScaffoldState.ScaffoldOutput) {
      this.log.update((log) => (log + progress.output).slice(-MAX_LOG));

      return;
    }

    const state = RUN_STATES[progress.state];

    if (state !== undefined) {
      this.runs.update((runs) => runs.map((run, index) => (index === progress.step ? { state, detail: progress.detail } : run)));
    }
  }

  private async loadPlan(request: ProjectRequest | null): Promise<void> {

    const sequence = ++this.planSequence;

    if (request === null) {
      this.plan.set(null);
      this.planError.set(null);

      return;
    }

    try {
      const plan = await this.backend.planProject(request);

      if (sequence === this.planSequence) {
        this.plan.set(plan);
        this.planError.set(null);
      }
    } catch (error) {
      if (sequence === this.planSequence) {
        this.plan.set(null);
        this.planError.set(toAppError(error));
      }
    }
  }

  private async load(): Promise<void> {

    try {
      const catalog = await this.backend.projectCatalog();

      this.extras.set(catalog.extras.filter((extra) => extra.default).map((extra) => extra.id));
      this.forge.set(catalog.forges[0]?.id ?? '');
      this.catalog.set(catalog);
    } catch (error) {
      this.loadError.set(toAppError(error));
    }

    try {
      this.starter.set(await this.backend.starterTemplates());
    } catch {
      // Zonder sjablonen is er geen licentie te kiezen; de rest werkt.
    }

    try {
      this.defaultBranch.set(await this.backend.defaultBranch());
    } catch {
      // Dan blijft main staan.
    }
  }
}

/**
 * Laat de gebruiker met de wizard een nieuw project maken en opent het daarna als tab. Koos hij ervoor, dan opent daarna de dialoog
 * Publish, met het nieuwe project.
 *
 * @returns of er een repository geopend is.
 */
export async function createProjectAndOpen(dialog: Dialog, repositories: RepositoryStore): Promise<boolean> {

  const outcome = await openDialog<NewProjectOutcome | null, NewProjectContext>(dialog, NewProjectWizard, {
    data: { location: defaultLocation(repositories.recent()) },
    ariaLabelledBy: 'new-project-title',
    disableClose: true,
  });

  if (outcome === null || outcome === undefined || !(await repositories.open(outcome.path))) {
    return false;
  }

  if (outcome.publish) {
    await publishRepository(dialog, { root: outcome.path, name: outcome.name, branch: outcome.branch });
  }

  return true;
}
