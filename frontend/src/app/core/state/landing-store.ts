import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, CompareMode, RequestInfo } from '../wails/backend';
import { BranchStore } from './branch-store';
import { ChangesStore } from './changes-store';
import { Latest } from './latest';
import { RepositoryStore } from './repository-store';

/** Waar eigen werk landt: de hoofdbranch van de repository, en hoeveel commits van de huidige branch daar nog niet in zitten. */
export interface Landing {
  /** `main` of `master`, als die lokaal bestaat; leeg als de repository geen van beide heeft. */
  base: string;
  /** Commits die alleen op de huidige branch staan (`git rev-list base..branch`); 0 op de basis zelf. */
  ahead: number;
  /** De pull of merge request met deze branch als bron, als de forge er een kent; anders `null`. */
  request: RequestInfo | null;
}

/** Geen basis bekend: dan telt eigen werk alleen tegenover de upstream. */
export const NO_LANDING: Landing = { base: '', ahead: 0, request: null };

/** De namen die als hoofdbranch tellen, in deze volgorde. */
const BASE_NAMES = ['main', 'master'];

/**
 * Of eigen werk al in de hoofdbranch zit (docs/ONTWIKKELEN.md, Your work). De cockpit rekent
 * tegenover de branch die in de tab uitgecheckt is (daar landen de agents); voor eigen werk op een
 * eigen branch is dat niet genoeg, want die branch is dan zelf de basis. Dit store kiest `main` of
 * `master` en telt met de vergelijking van Compare wat de huidige branch daar nog niet in heeft, en
 * zoekt bij een gepushte branch de pull of merge request bij de forge. Dat gebeurt opnieuw zodra de
 * branch, de commit, de upstream of de basis verandert.
 */
@Injectable({ providedIn: 'root' })
export class LandingStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);
  private readonly changes = inject(ChangesStore);
  private readonly branches = inject(BranchStore);

  private readonly counted = signal<{ key: string; ahead: number; request: RequestInfo | null } | null>(null);
  private readonly counting = new Latest();

  /** De hoofdbranch: `main` of `master` uit de lokale branches. */
  readonly base = computed(() => {
    const names = new Set(this.branches.local().map((branch) => branch.name));

    return BASE_NAMES.find((name) => names.has(name)) ?? '';
  });

  /** Waarvoor de telling geldt: repository, branch, commit en basis. Leeg als er niets te tellen is. */
  private readonly key = computed(() => {
    const root = this.repositories.repository()?.root;
    const status = this.changes.status();
    const head = status?.head;
    const base = this.base();

    if (root === undefined || status === null || head === undefined || head.detached || head.unborn || base === '') {
      return '';
    }

    return JSON.stringify([root, head.branch, head.commit, base, status.upstream]);
  });

  /** De basis en hoeveel commits er nog niet in zitten; zolang de telling loopt 0. */
  readonly landing = computed<Landing>(() => {
    const counted = this.counted();

    return counted !== null && counted.key === this.key()
      ? { base: this.base(), ahead: counted.ahead, request: counted.request }
      : { base: this.base(), ahead: 0, request: null };
  });

  constructor() {

    effect(() => {
      if (this.repositories.isOpen()) {
        untracked(() => this.branches.activate());
      }
    });
    effect(() => {
      const key = this.key();

      untracked(() => void this.count(key));
    });
  }

  private async count(key: string): Promise<void> {

    // Ook zonder iets te tellen: een telling die nog onderweg is, hoort bij een stand die voorbij is.
    const isCurrent = this.counting.next();

    if (key === '') {
      return;
    }

    const [root, branch, , base, upstream] = JSON.parse(key) as string[];

    if (branch === base) {
      this.counted.set({ key, ahead: 0, request: null });

      return;
    }

    const [ahead, request] = await Promise.all([this.ahead(root, base, branch), upstream === '' ? null : this.request(root, branch)]);

    // De forge kan traag zijn: het antwoord voor de vorige branch mag dat van de nieuwe niet overschrijven.
    if (isCurrent()) {
      this.counted.set({ key, ahead, request });
    }
  }

  /** Commits die alleen op `branch` staan; lukt de vergelijking niet, dan 0 (de upstream telt nog wel). */
  private async ahead(root: string, base: string, branch: string): Promise<number> {

    try {
      return (await this.backend.compare(root, base, branch, CompareMode.CompareMergeBase)).onlyB;
    } catch {
      return 0;
    }
  }

  /** De request met `branch` als bron; `null` zonder forge, zonder request, of als de forge niet antwoordt. */
  private async request(root: string, branch: string): Promise<RequestInfo | null> {

    try {
      const info = await this.backend.pullRequestStatus(root, branch);

      return info.supported && info.found ? info : null;
    } catch {
      return null;
    }
  }
}
