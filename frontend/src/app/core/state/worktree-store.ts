import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { AppError, toAppError } from '../wails/app-error';
import { AgentChoice, Backend, BackendEvent, CommitFile, Terminal, WorktreeGroup, WorktreeInfo, WorktreeList, WorktreeSetup } from '../wails/backend';
import { listText } from '../../shared/format';
import { DiffPreferences } from '../../shared/diff/diff-preferences';
import { RepositoryStore } from './repository-store';
import { Latest } from './latest';
import { ActionState } from './action-state';
import { TerminalStore } from './terminal-store';
import { ToastStore } from './toast-store';
import { UndoStore } from './undo-store';
import { Watch } from './poller';
import { sameValue } from './same-value';
import { whenRepositoryChanged } from './when-repository-changed';
import { onRepositorySwitch } from './on-repository-switch';
import { DiffLoader } from './diff-loader';

/**
 * Hoe vaak de cockpit opnieuw kijkt zolang hij open is, in milliseconden. Commits van agents
 * meldt de watcher meteen (ze raken refs/heads), maar wijzigingen die nog niet gecommit zijn niet.
 */
export const WORKTREE_POLL_MS = 5000;

/** De twee lijsten met bestanden van een worktree: nog niet gecommit, of in de commits van zijn branch. */
export type FileScope = 'uncommitted' | 'committed';

/** Verandert als er in de werkmap iets verandert; de backend kijkt voor `lastActivity` naar de tijden van de bestanden. */
function workKeyOf(worktree: WorktreeInfo): string {

  return `${worktree.changed}\n${new Date(worktree.lastActivity).getTime()}`;
}

/**
 * De worktrees van de geopende repository voor de agent-cockpit: de lijst, vergeleken met de
 * branch van de tab, en van de gekozen worktree de bestanden en de diff tegenover die basis.
 *
 * De lijst laadt bij elke repository; opnieuw kijken op een vaste tijd (`watch`) doet hij alleen
 * zolang de weergave open is.
 */
@Injectable({ providedIn: 'root' })
export class WorktreeStore {

  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly terminals = inject(TerminalStore);
  private readonly undo = inject(UndoStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly preferences = inject(DiffPreferences);

  private readonly listState = signal<WorktreeList | null>(null, { equal: sameValue });
  private readonly loadedAtState = signal(new Date());
  private readonly errorState = signal<AppError | null>(null);
  private readonly selectedPath = signal<string | null>(null);
  private readonly selectedGroupName = signal<string | null>(null);
  private readonly filesState = signal<CommitFile[] | null>(null);
  private readonly filesErrorState = signal<AppError | null>(null);
  private readonly uncommittedState = signal<CommitFile[] | null>(null, { equal: sameValue });
  private readonly selectedFileState = signal<CommitFile | null>(null);
  private readonly selectedScopeState = signal<FileScope>('committed');
  private readonly pane = new DiffLoader();
  private readonly action = ActionState.toasting(this.toasts);

  private readonly root = computed(() => this.repositories.repository()?.root ?? null);
  private readonly request = new Latest();
  private readonly detailRequest = new Latest();
  private loading = false;
  /**
   * Waarvoor de bestanden van de gekozen worktree geladen zijn: zijn commit en die van de basis.
   * Schuift een van beide, dan kloppen ze niet meer; na een merge van de agent blijft zijn eigen
   * commit staan, maar schuift de basis eroverheen.
   */
  private filesKey: string | null = null;
  /** Waarvoor het ongecommitte werk geladen is: hoeveel bestanden, en wanneer er het laatst een veranderde. */
  private workKey: string | null = null;
  /** De bestanden uit de commits moeten nog (opnieuw) opgehaald worden. */
  private filesStale = false;
  /** Alleen bestanden uit commits openen; zie `select`. */
  private committedOnly = false;
  private readonly watching = new Watch(WORKTREE_POLL_MS, () => this.load());

  /** De worktrees; de hoofdwerkmap eerst. */
  readonly worktrees = computed(() => this.listState()?.worktrees ?? []);
  /** De branch van de tab, waar alles tegen vergeleken wordt; leeg als HEAD detached is. */
  readonly base = computed(() => this.listState()?.base ?? '');
  /** De commit van die basis; een agent die er nog op staat, is niet aan het werk geweest. */
  readonly baseCommit = computed(() => this.listState()?.baseCommit ?? '');
  readonly loaded = computed(() => this.listState() !== null);
  /** Wanneer de lijst het laatst geladen is: het "nu" voor "4 min ago". */
  readonly loadedAt = this.loadedAtState.asReadonly();
  readonly error = this.errorState.asReadonly();
  /** De andere worktrees dan die in deze tab: het getal op het tabblad. */
  readonly others = computed(() => this.worktrees().filter((worktree) => !worktree.current));
  /** Of er worktrees zijn waarvan de map weg is. */
  readonly prunable = computed(() => this.worktrees().some((worktree) => worktree.prunable));
  readonly selected = computed(() => this.worktrees().find((worktree) => worktree.path === this.selectedPath()) ?? null);
  /** De opdrachten met meer pogingen (Best-of-N), de oudste eerst. */
  readonly groups = computed(() => this.listState()?.groups ?? []);
  /** De gekozen groep pogingen: rechts staat dan de vergelijking, in plaats van één worktree. */
  readonly selectedGroup = computed(() => this.groups().find((group) => group.name === this.selectedGroupName()) ?? null);
  /** Wat de commits van de gekozen worktree veranderden; `null` tot het geladen is. */
  readonly files = this.filesState.asReadonly();
  /** Wat er in de gekozen worktree nog niet gecommit is; `null` tot het geladen is. */
  readonly uncommitted = this.uncommittedState.asReadonly();
  readonly filesError = this.filesErrorState.asReadonly();
  readonly selectedFile = this.selectedFileState.asReadonly();
  /** Uit welke lijst het gekozen bestand komt: hetzelfde pad kan in allebei staan. */
  readonly selectedScope = this.selectedScopeState.asReadonly();
  readonly diff = this.pane.diff;
  readonly diffLoading = this.pane.loading;
  readonly diffError = this.pane.error;
  /** Of er een actie loopt, zoals een worktree maken of weghalen. */
  readonly busy = this.action.busy;

  constructor() {

    // Witruimte negeren aan of uit: de diff opnieuw.
    effect(() => {
      this.preferences.ignoreWhitespace();
      untracked(() => {
        const file = this.selectedFileState();

        if (file !== null) {
          this.selectFile(file, this.selectedScopeState());
        }
      });
    });

    onRepositorySwitch(this.root, () => {
      this.reset();
      void this.load();
    }, { whenOpen: () => void this.load() });

    const destroyRef = inject(DestroyRef);
    whenRepositoryChanged(this.root, () => this.load());
    // Een agent meldt zijn status: altijd opnieuw laden, de melding kan bij elke tab horen.
    const stopStatus = this.backend.on(BackendEvent.WorktreeStatus, () => void this.load());

    destroyRef.onDestroy(stopStatus);
  }

  /**
   * Kijkt elke WORKTREE_POLL_MS opnieuw, tot de teruggegeven functie wordt aangeroepen. Voor de
   * weergave zolang die open is; ook meteen een keer.
   */
  watch(): () => void {

    return this.watching.start();
  }

  /**
   * Haalt de lijst (opnieuw) op; de gekozen worktree blijft gekozen als hij er nog is. Loopt er
   * al een, dan komt die net zo goed met de nieuwste stand; behalve met `force`, na een actie:
   * dan telt alleen deze.
   */
  async load(force = false): Promise<void> {

    const root = this.root();

    if (root === null || (this.loading && !force)) {
      return;
    }

    const isCurrent = this.request.next();

    this.loading = true;

    try {
      const list = await this.backend.worktrees(root);

      if (!isCurrent()) {
        return;
      }

      this.listState.set(list);
      this.loadedAtState.set(new Date());
      this.errorState.set(null);
      this.keepSelection(list.worktrees);
    } catch (error) {
      if (isCurrent()) {
        this.errorState.set(toAppError(error));
      }
    } finally {
      if (isCurrent()) {
        this.loading = false;
      }
    }
  }

  /**
   * Kiest een worktree en laadt wat er veranderde: ongecommit en in de commits van zijn branch. Het bestand `keepFile` staat dan
   * open, of anders het eerste. Met `committedOnly` gaat er nooit een ongecommit bestand open: een review gaat over de commits.
   */
  select(path: string | null, keepFile: string | null = null, committedOnly = false): void {

    if (path !== null) {
      this.selectedGroupName.set(null);
    }

    const worktree = this.worktrees().find((item) => item.path === path) ?? null;

    this.selectedPath.set(path);
    this.filesState.set(null);
    this.uncommittedState.set(null);
    this.filesErrorState.set(null);
    this.committedOnly = committedOnly;
    this.closeFile();

    if (worktree === null) {
      this.detailRequest.invalidate();
      this.filesKey = null;
      this.workKey = null;

      return;
    }

    void this.loadFiles(worktree, true, keepFile);
  }

  /** Kiest een groep pogingen: rechts komt de vergelijking, en geen worktree is meer gekozen. */
  selectGroup(name: string): void {

    this.select(null);
    this.selectedGroupName.set(name);
  }

  /** De pogingen van `group` die er nog zijn, op volgorde. */
  attemptsOf(group: WorktreeGroup): WorktreeInfo[] {

    return group.paths
      .map((path) => this.worktrees().find((worktree) => worktree.path === path))
      .filter((worktree) => worktree !== undefined);
  }

  /** De groep waar `worktree` een poging van is, of `null`. */
  groupOf(worktree: WorktreeInfo): WorktreeGroup | null {

    return worktree.group === '' ? null : (this.groups().find((group) => group.name === worktree.group) ?? null);
  }

  /** Kiest een bestand van de gekozen worktree en laadt de diff; `scope` zegt uit welke van de twee lijsten het komt. */
  selectFile(file: CommitFile, scope: FileScope = 'committed'): void {

    const root = this.root();
    const path = this.selectedPath();

    this.selectedFileState.set(file);
    this.selectedScopeState.set(scope);

    if (root === null || path === null) {
      this.pane.clear();

      return;
    }

    const ignoreWhitespace = this.preferences.ignoreWhitespace();

    void this.pane.load(async () => ({
      diff: await (scope === 'uncommitted'
        ? this.backend.worktreeUncommittedDiff(root, path, file.path, file.origPath, ignoreWhitespace)
        : this.backend.worktreeDiff(root, path, file.path, file.origPath, ignoreWhitespace)),
      images: null,
    }));
  }

  /** Geen bestand meer gekozen: de diff gaat dicht. */
  closeFile(): void {

    this.selectedFileState.set(null);
    this.pane.clear();
  }

  /**
   * Maakt een agent-worktree `.claude/worktrees/<name>` op een nieuwe branch `agent/<name>`, vanaf
   * de branch van de tab, en kiest hem.
   *
   * @returns het pad, of `null` als het mislukte (de reden staat in een toast).
   */
  async create(name: string): Promise<string | null> {

    let path: string | null = null;

    await this.act(async (root) => {
      path = await this.backend.createWorktree(root, name, '');
    });

    if (path !== null) {
      this.select(path);
      this.toasts.success(`Created ${name} on agent/${name}.`);
    }

    return path;
  }

  /**
   * Maakt de agent-worktrees voor een opdracht vanaf de branch van de tab: één, of met meer
   * `attempts` de worktrees `<name>-1` tot en met `-N` als groep. Kiest daarna de worktree, of de
   * groep met de vergelijking. Met `announce` uit blijft de toast weg: startAgents met `created` meldt
   * het maken dan samen met het starten. `agent` is de agent (`cli`, leeg is Claude Code) en zijn model (leeg: zijn standaard).
   *
   * @returns de paden op volgorde, of `null` als het mislukte (de reden staat in een toast).
   */
  async createAgents(
    name: string,
    task: string,
    attempts: number,
    base = '',
    agent: { cli: string; model: string; attempts?: AgentChoice[] } = { cli: '', model: '' },
    announce = true,
    safetyNet = false,
  ): Promise<string[] | null> {

    let paths: string[] | null = null;

    await this.act(async (root) => {
      // Een testvangnet (119) mag alleen tests veranderen; dat onthoudt de backend bij de branch.
      const net = safetyNet ? { safetyNet } : {};

      // Best-of-N over aanbieders (121): per poging een eigen agent en model.
      const each = agent.attempts !== undefined && agent.attempts.length > 0 ? { agents: agent.attempts } : {};

      paths = await this.backend.createAgents(root, { name, base, attempts, task, cli: agent.cli, model: agent.model, ...net, ...each });
    });

    if (paths === null) {
      return null;
    }

    const created: string[] = paths;

    if (attempts === 1) {
      this.select(created[0] ?? null);
    } else {
      this.selectGroup(name);
    }

    if (!announce) {
      return created;
    }

    // Hier start geen agent die op het setupcommando wacht; laat dan alleen zien dat het loopt.
    void this.terminals.showSetups();

    if (attempts === 1) {
      this.toasts.success(`Created ${name} on agent/${name}.`);
    } else {
      this.toasts.success(`Created ${name}-1 to ${name}-${attempts}, on agent/${name}-1 to agent/${name}-${attempts}.`);
    }

    return created;
  }

  /**
   * Start Claude Code in elk van `worktrees`, met `task` als eerste prompt (leeg: zonder): in een
   * eigen terminal, of met `inApp` in het terminalpaneel. Stopt bij de eerste fout. Met `created`
   * zijn de worktrees net stil gemaakt (createAgents zonder announce): de toast meldt dan ook dat,
   * want één melding is genoeg; start Claude Code niet, dan staat naast de fout dat ze er wel zijn.
   * Loopt in een worktree het setupcommando nog, dan wacht de start daarop.
   *
   * @returns de terminals in de app die startten, ook als een latere niet startte.
   */
  async startAgents(worktrees: WorktreeInfo[], task: string, inApp: boolean, created = false): Promise<Terminal[]> {

    const started: Terminal[] = [];
    const names: string[] = [];
    const root = this.root();

    if (root === null || this.action.busy()) {
      return started;
    }

    // Een setupcommando kan minuten duren, en intussen hoort de rest van de weergave gewoon te werken: dus nog niet busy. Daarna
    // start de agent hoe dan ook, in de repository van toen, ook als de gebruiker intussen van tab wisselde of iets anders deed.
    await this.terminals.finishSetups(root, worktrees.map((worktree) => worktree.path));

    const { ok } = await this.action.run(async () => {
      for (const worktree of worktrees) {
        if (inApp) {
          started.push(await (task === '' ? this.backend.startAgentInApp(root, worktree.path) : this.backend.startTaskInApp(root, worktree.path, task)));
        } else {
          await (task === '' ? this.backend.startAgent(root, worktree.path) : this.backend.startTask(root, worktree.path, task));
        }

        names.push(worktree.name);
      }
    });

    const where = inApp ? ', in the terminal panel' : '';

    if (created && ok && names.length > 0) {
      this.toasts.success(`Created ${listText(names)} and started Claude Code in ${names.length === 1 ? 'it' : 'them'}${where}.`);
    } else if (created && worktrees.length > 0) {
      this.toasts.success(`Created ${listText(worktrees.map((worktree) => worktree.name))}.`);
    } else if (ok && names.length > 0) {
      this.toasts.success(`Started Claude Code in ${listText(names)}${where}.`);
    }

    return started;
  }

  /** Klikt de melding "Looks stuck" van de agent in deze worktree weg; een volgende keer vastzitten is een nieuwe melding. */
  async dismissStuck(worktree: WorktreeInfo): Promise<boolean> {

    return this.act((root) => this.backend.dismissStuck(root, worktree.path));
  }

  /**
   * Kiest een poging: de andere pogingen van zijn groep gaan weg, met hun branch (terug te halen
   * met Undo) en ongecommit werk naar de prullenbak. De gekozen poging blijft gekozen.
   */
  async pickAttempt(worktree: WorktreeInfo): Promise<boolean> {

    let removed: string[] = [];
    const mark = await this.undo.mark();
    const ok = await this.act(async (root) => {
      removed = await this.backend.pickAttempt(root, worktree.path);
    });

    if (ok) {
      this.select(worktree.path);

      const others = removed.length === 0 ? '' : ` Removed ${listText(removed)}; Undo brings their branches back.`;

      // Gingen er branches weg, dan staat dit in het aanbod met Undo, niet in een tweede melding ernaast.
      await this.undo.announce(removed.length === 0 ? null : mark, `Picked ${worktree.name}.${others}`);
    }

    return ok;
  }

  /**
   * Haalt een worktree weg, en met `deleteBranch` ook zijn branch (terug te halen met Undo).
   * `force` gaat door ondanks wijzigingen die nog niet gecommit zijn (die gaan naar de
   * prullenbak); `forceBranch` verwijdert ook een branch die nog niet gemerged is.
   *
   * @returns `not_merged` als de worktree weg is maar de branch nog commits had die nergens
   *   anders staan; de weergave kan dan vragen of die toch weg mag.
   */
  async remove(worktree: WorktreeInfo, deleteBranch: boolean, force: boolean, forceBranch = false): Promise<'ok' | 'not_merged' | 'failed'> {

    let notMerged = false;
    const ok = await this.act(async (root) => {
      try {
        await this.backend.removeWorktree(root, worktree.path, { deleteBranch, force, forceBranch });
      } catch (error) {
        const appError = toAppError(error);

        if (appError.code !== 'not_merged') {
          throw appError;
        }

        notMerged = true;
      }
    });

    if (notMerged) {
      return 'not_merged';
    }

    // Ging de branch mee, dan meldt het undo-aanbod dat al, met Undo erbij; een eigen melding zou
    // dubbel zijn. Alleen de worktree weghalen kan niet ongedaan, dus daar meldt de store het zelf.
    if (ok && !(deleteBranch && worktree.branch !== '')) {
      this.toasts.success(`Removed ${worktree.name}.`);
    }

    return ok ? 'ok' : 'failed';
  }

  /** Verwijdert alleen een branch, na een worktree die al weg is (zie `remove`); het undo-aanbod meldt het. */
  deleteBranch(branch: string): Promise<boolean> {

    return this.act((root) => this.backend.deleteBranch(root, branch, true));
  }

  /** Ruimt de worktrees op waarvan de map weg is. */
  prune(): Promise<boolean> {

    return this.act((root) => this.backend.pruneWorktrees(root));
  }

  move(worktree: WorktreeInfo, to: string): Promise<boolean> {

    return this.act((root) => this.backend.moveWorktree(root, worktree.path, to));
  }

  repair(moved: string): Promise<boolean> {

    return this.act((root) => this.backend.repairWorktrees(root, moved));
  }

  /** Opent een terminal met Claude Code in de worktree. */
  async startAgent(worktree: WorktreeInfo): Promise<boolean> {

    const ok = await this.act((root) => this.backend.startAgent(root, worktree.path), false);

    if (ok) {
      this.toasts.success(`Started Claude Code in ${worktree.name}.`);
    }

    return ok;
  }

  /** Start Claude Code in de worktree, in een terminal in de app; geeft die terminal, of null bij een fout. */
  async startAgentInApp(worktree: WorktreeInfo): Promise<Terminal | null> {

    let terminal: Terminal | null = null;
    const ok = await this.act(async (root) => {
      terminal = await this.backend.startAgentInApp(root, worktree.path);
    }, false);

    return ok ? terminal : null;
  }

  /** Draait het setup- of startcommando in de worktree; geeft de terminal, of null bij een fout. */
  async runCommand(worktree: WorktreeInfo, what: 'prepare' | 'try'): Promise<Terminal | null> {

    let terminal: Terminal | null = null;
    const ok = await this.act(async (root) => {
      terminal = await (what === 'try' ? this.backend.tryWorktree(root, worktree.path) : this.backend.prepareWorktree(root, worktree.path));
    }, false);

    return ok ? terminal : null;
  }

  /** Of er voor `what` een commando is ingesteld; `null` als de instelling niet te lezen was. */
  async hasCommand(what: 'prepare' | 'try'): Promise<boolean | null> {

    let found: boolean | null = null;

    await this.act(async (root) => {
      const setup = await this.backend.worktreeSetup(root);

      found = (what === 'try' ? setup.run : setup.command) !== '';
    }, false);

    return found;
  }

  /** Vraagt met `ask` een nieuwe instelling voor de setup- en startcommando's en bewaart die. */
  async editSetup(ask: (current: WorktreeSetup) => Promise<WorktreeSetup | null>): Promise<void> {

    let current: WorktreeSetup | null = null;

    await this.act(async (root) => {
      current = await this.backend.worktreeSetup(root);
    }, false);

    const next = current === null ? null : await ask(current);

    if (next !== null && (await this.act((root) => this.backend.setWorktreeSetup(root, next), false))) {
      this.toasts.success('Saved the setup and run commands.');
    }
  }

  /** Opent een Claude Code-sessie in Claude Desktop; die vraagt eerst of de map te vertrouwen is. */
  async openInClaudeDesktop(worktree: WorktreeInfo): Promise<boolean> {

    const ok = await this.act((root) => this.backend.openInClaudeDesktop(root, worktree.path), false);

    if (ok) {
      this.toasts.success(`Opened ${worktree.name} in Claude Desktop. Confirm the folder there to start the session.`);
    }

    return ok;
  }

  /** Voert een actie uit; met `reload` daarna de lijst opnieuw. */
  private async act(action: (root: string) => Promise<void>, reload = true): Promise<boolean> {

    const root = this.root();

    if (root === null || this.action.busy()) {
      return false;
    }

    const result = await this.action.run(() => action(root), { after: () => (reload ? this.load(true) : undefined) });

    return result.ok;
  }

  /** De sleutel van `filesKey` voor `worktree`, tegenover de basis van de lijst die nu geladen is. */
  private filesKeyOf(worktree: WorktreeInfo): string {

    return `${worktree.head}\n${this.baseCommit()}`;
  }

  /**
   * Na het laden: de gekozen worktree blijft gekozen, en zijn bestanden komen opnieuw als zijn
   * branch of de basis verschoof. Is er nog niets gekozen, dan de eerste agent, of anders de
   * eerste andere.
   */
  private keepSelection(worktrees: WorktreeInfo[]): void {

    const group = this.selectedGroupName();

    if (group !== null) {
      if (this.groups().some((item) => item.name === group)) {
        return;
      }

      this.selectedGroupName.set(null);
    }

    const current = worktrees.find((worktree) => worktree.path === this.selectedPath());

    if (current === undefined) {
      const first = worktrees.find((worktree) => worktree.agent) ?? worktrees.find((worktree) => !worktree.current);

      this.select(first?.path ?? null);

      return;
    }

    const committed = this.filesKeyOf(current) !== this.filesKey;

    if (committed || workKeyOf(current) !== this.workKey) {
      void this.loadFiles(current, committed);
    }
  }

  /**
   * Haalt de bestanden van de gekozen worktree op: het ongecommitte werk, en met `committed` ook wat zijn commits veranderden.
   * Wat er al staat, blijft staan tot het nieuwe er is: terwijl een agent werkt, loopt dit elke paar seconden.
   */
  private async loadFiles(worktree: WorktreeInfo, committed: boolean, keepFile: string | null = null): Promise<void> {

    const root = this.root();
    const isCurrent = this.detailRequest.next();
    const first = this.uncommittedState() === null;

    // Blijft staan tot het gelukt is: deze keer kan een vorige vervangen die de commits nog aan het ophalen was.
    this.filesStale ||= committed;

    this.filesKey = this.filesKeyOf(worktree);
    this.workKey = workKeyOf(worktree);

    // De worktree van deze tab is de basis zelf; zonder commits valt er niets te vergelijken.
    if (root === null || worktree.current || worktree.head === '') {
      this.filesState.set([]);
      this.uncommittedState.set([]);

      return;
    }

    try {
      const [files, uncommitted] = await Promise.all([
        this.filesStale ? this.backend.worktreeFiles(root, worktree.path) : null,
        worktree.changed > 0 ? this.backend.worktreeUncommitted(root, worktree.path) : [],
      ]);

      if (!isCurrent()) {
        return;
      }

      if (files !== null) {
        this.filesState.set(files);
        this.filesStale = false;
      }

      this.uncommittedState.set(uncommitted);
      this.filesErrorState.set(null);
      this.keepFile(files !== null, first ? { path: keepFile } : null);
    } catch (error) {
      if (isCurrent()) {
        this.filesErrorState.set(toAppError(error));
        // Bij de volgende keer kijken opnieuw proberen.
        this.filesKey = null;
      }
    }
  }

  /**
   * Het open bestand blijft open met zijn nieuwe diff, ook als het intussen gecommit is. `first` is er alleen de eerste keer na het
   * kiezen van een worktree: dan gaat dat bestand open, of anders het eerste. `reloaded` zegt of de lijst uit de commits nieuw is.
   */
  private keepFile(reloaded: boolean, first: { path: string | null } | null): void {

    const uncommitted = this.committedOnly ? [] : (this.uncommittedState() ?? []);
    const committed = this.filesState() ?? [];
    const open = this.selectedFileState();
    const scope = this.selectedScopeState();
    const path = open?.path ?? first?.path ?? null;

    if (open !== null && scope === 'committed' && !reloaded) {
      return;
    }

    const lists: { scope: FileScope; files: CommitFile[] }[] = [{ scope: 'uncommitted', files: uncommitted }, { scope: 'committed', files: committed }];

    // Bij een open bestand gaat de lijst waar het uit kwam voor.
    if (open !== null && scope === 'committed') {
      lists.reverse();
    }

    for (const list of lists) {
      const file = list.files.find((item) => item.path === path);

      if (file !== undefined) {
        this.selectFile(file, list.scope);

        return;
      }
    }

    const start = first === null ? undefined : lists.find((list) => list.files.length > 0);

    if (start === undefined) {
      this.closeFile();
    } else {
      this.selectFile(start.files[0], start.scope);
    }
  }

  private reset(): void {

    this.request.invalidate();
    this.loading = false;
    this.listState.set(null);
    this.errorState.set(null);
    this.action.reset();
    this.select(null);
    this.selectedGroupName.set(null);
  }
}
