import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, effect, inject, signal, untracked } from '@angular/core';
import { Router } from '@angular/router';

import { ToastStore } from '../../core/state/toast-store';
import { BranchStore } from '../../core/state/branch-store';
import { GitFlowStore } from '../../core/state/gitflow-store';
import { FileNavigation } from '../../core/state/file-navigation';
import { Latest } from '../../core/state/latest';
import { SyncStore } from '../../core/state/sync-store';
import { OperationStore } from '../../core/state/operation-store';
import { ReleaseStore } from '../../core/state/release-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { Backend, BranchInfo, BrowseInfo, TagInfo } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { askCleanup } from './cleanup-dialog';
import { GitFlowActions } from './gitflow-actions';
import { FlowBranch, flowBranchOf } from './gitflow-text';
import { IntegrateActions } from './integrate-actions';
import { askRelease } from './release-dialog';
import { showTagDetails } from './tag-details-dialog';
import { askCreateTag } from '../history/create-tag-dialog';
import { AskClaude } from '../assistant/ask-claude';
import { sentGate } from '../assistant/sent-dialog';
import { openCompare } from '../compare/compare-link';
import { StashRetry } from '../stash/stash-retry';
import { SignatureMark } from '../history/signature-mark';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { listText, plural, shortHash, timeAgo } from '../../shared/format';
import { CopyText } from '../../shared/ui/copy-text';
import { BranchGroup, BranchRow, Chip, branchRows, chips, groupOf, summary } from './branch-rows';
import { InputText } from '../../shared/ui/field-events';
import { ShortHashPipe } from '../../shared/ui/short-hash-pipe';
import { PatchActions } from '../patches/patch-actions';

/** Een groep in de lijst, met wat erin staat. */
interface Group {
  id: BranchGroup;
  title: string;
  hint: string;
  empty: string;
  rows: GroupRow[];
}

/** Een regel in een groep, met wat hij toont al uitgerekend: een klik of filterletter tekent de lijst opnieuw. */
interface GroupRow {
  row: BranchRow;
  chips: Chip[];
  state: string;
}

/** Een plek in "Where it lives": hier of een remote, hoe hij erbij staat, en wat je er kunt doen. */
interface PlaceView {
  where: string;
  state: string;
  tone: 'muted' | 'plain' | 'push';
  action: string;
  run: () => void;
}

/**
 * De weergave Branches (canvas D17): één regel per branch, waar hij ook staat (hier en op elke remote), in groepen naar
 * wat hij is ten opzichte van de huidige branch: de huidige, nog bezig, of gemerged. Rechts de gekozen branch als
 * dossier: waar hij staat, wat erin zit, en wat je ermee kunt (pushen, mergen, overal verwijderen). Tags staan in een
 * eigen weergave, met de laatste release bovenaan. De acties van vroeger staan onder ⋯ en in het rechtsklikmenu.
 */
@Component({
  selector: 'app-branches-page',
  imports: [ErrorBanner, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger, DatePipe, AskClaude, Icon, SignatureMark, StashRetry, InputText, ShortHashPipe],
  templateUrl: './branches-page.html',
  styleUrl: './branches-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BranchesPage {

  protected readonly store = inject(BranchStore);
  protected readonly operations = inject(OperationStore);
  protected readonly releases = inject(ReleaseStore);
  protected readonly patches = inject(PatchActions);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly copier = inject(CopyText);
  private readonly router = inject(Router);
  private readonly backend = inject(Backend);
  private readonly toasts = inject(ToastStore);
  private readonly integrate = inject(IntegrateActions);
  protected readonly gitFlow = inject(GitFlowStore);
  private readonly gitFlowActions = inject(GitFlowActions);
  protected readonly sync = inject(SyncStore);
  protected readonly navigation = inject(FileNavigation);

  protected readonly filter = signal('');
  protected readonly view = signal<'branches' | 'tags'>('branches');
  protected readonly timeAgo = timeAgo;
  protected readonly plural = plural;
  protected readonly groupOf = groupOf;

  /** Elke branch één keer, waar hij ook staat. */
  protected readonly rows = computed(() => branchRows([...this.store.local(), ...this.store.remote()], this.store.remotes()));
  protected readonly groups = computed<Group[]>(() => {
    const rows = this.rows().filter((row) => this.matches(row.name));
    const current = this.current();
    const of = (id: BranchGroup): GroupRow[] =>
      rows.filter((row) => groupOf(row) === id).map((row) => ({ row, chips: chips(row), state: this.stateOf(row, current) }));

    return [
      { id: 'current', title: 'Current', hint: '', empty: 'No branch is checked out.', rows: of('current') },
      { id: 'progress', title: 'In progress', hint: `work that is not in ${current} yet`, empty: `No branch has work that is not in ${current}.`, rows: of('progress') },
      { id: 'merged', title: `Merged into ${current}`, hint: `everything in them is in ${current}; they can go`, empty: 'None.', rows: of('merged') },
    ] satisfies Group[];
  });
  protected readonly tags = computed(() => this.store.tags().filter((t) => this.matches(t.name)));
  /** De nieuwste tag: de laatste release. */
  protected readonly latestTag = computed(() => this.store.tags().at(0) ?? null);

  /** De gekozen branch, op naam; zonder keuze de huidige. */
  protected readonly selectedName = signal<string | null>(null);
  protected readonly selected = computed(() => {
    const rows = this.rows();

    return rows.find((row) => row.name === this.selectedName()) ?? rows.find((row) => row.current) ?? rows.at(0) ?? null;
  });
  protected readonly selectedTagName = signal<string | null>(null);
  protected readonly selectedTag = computed(() => this.store.tags().find((tag) => tag.name === this.selectedTagName()) ?? this.latestTag());

  /** De laatste commits van wat gekozen is, en waar het staat ten opzichte van HEAD. */
  protected readonly info = signal<BrowseInfo | null>(null);
  /** Hetzelfde voor de laatste release, voor de balk boven de tags. */
  protected readonly latestInfo = signal<BrowseInfo | null>(null);
  private readonly infoRequest = new Latest();
  private readonly latestRequest = new Latest();

  protected readonly headline = computed(() => summary(this.rows(), this.current()));
  protected readonly tagHeadline = computed(() => {
    const tags = this.store.tags();
    const latest = this.latestTag();

    return latest === null ? 'No tags yet' : `${plural(tags.length, 'tag')} · the latest is ${latest.name}, ${timeAgo(latest.commitTime)}`;
  });

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly gitFlowLoadMessage = errorText(this.gitFlow.loadError, true);
  protected readonly actionErrorMessage = errorText(this.store.actionError);
  protected readonly operationErrorMessage = errorText(this.operations.error);

  /** De naam van wat er nu uitgecheckt is: de branch, of HEAD als die los staat. */
  protected readonly current = computed(() => this.repositories.repository()?.head.branch || 'HEAD');
  /** Mergen en rebasen kan niet zonder commits, en niet terwijl er al iets loopt. */
  protected readonly canIntegrate = computed(
    () => this.repositories.repository()?.head.unborn === false && this.operations.operation() === null && !this.operations.busy() && !this.store.busy(),
  );

  /** Een tag kan alleen op een commit: niet in een lege repository. */
  protected readonly canTag = computed(() => this.repositories.repository()?.head.unborn === false);

  constructor() {

    this.store.activate();

    // De configuratie van git flow kan met elke lijst veranderd zijn (een ander voorvoegsel, een nieuwe branch).
    effect(() => {
      this.store.local();
      untracked(() => void this.gitFlow.load());
    });

    effect(() => {
      const root = this.repositories.repository()?.root;
      const commit = this.view() === 'branches' ? this.selected()?.newest.commit : this.selectedTag()?.commit;

      untracked(() => void this.loadInfo(root, commit ?? '', this.infoRequest, this.info));
    });

    effect(() => {
      const root = this.repositories.repository()?.root;
      const commit = this.view() === 'tags' ? (this.latestTag()?.commit ?? '') : '';

      untracked(() => void this.loadInfo(root, commit, this.latestRequest, this.latestInfo));
    });
  }

  /** Rechts in de rij: bij een gemergede branch "merged", bij een branch met eigen werk hoeveel commits. */
  private stateOf(row: BranchRow, current: string): string {

    switch (groupOf(row)) {
      case 'progress':
        return row.sameChange ? `already in ${current} (same change)` : `${plural(row.ahead, 'commit')} ahead`;
      case 'merged':
        return 'merged';
      default:
        return '';
    }
  }

  /** De regel onder de naam in het dossier. */
  protected subOf(row: BranchRow): string {

    const current = this.current();
    const local = row.local;

    switch (groupOf(row)) {
      case 'current':
        if (local === null || local.upstream === '') {
          return 'Checked out · not on a remote yet';
        }

        return local.ahead > 0 ? `Checked out · ${plural(local.ahead, 'commit')} not on ${local.upstream} yet` : `Checked out · even with ${local.upstream}`;
      case 'progress':
        return row.sameChange
          ? `${plural(row.ahead, 'commit')} under other hashes: the same change is already in ${current}`
          : `${plural(row.ahead, 'commit')} not in ${current}`;
      default:
        return `Merged into ${current}: everything in it is already in ${current}`;
    }
  }

  /** Wat de kaart over de huidige branch zegt. */
  protected inText(row: BranchRow): string {

    const current = this.current();
    const newest = shortHash(row.newest.commit);

    switch (groupOf(row)) {
      case 'current': {
        const behind = row.remotes.filter((place) => place.branch.baseBehind > 0);

        return behind.length === 0
          ? 'Every remote it is on has the same commits.'
          : `${listText(behind.map((place) => `${place.where} misses ${plural(place.branch.baseBehind, 'commit')}`))}.`;
      }
      case 'progress': {
        if (row.sameChange) {
          return `Every commit it has that ${current} misses was applied to ${current} under another hash (a cherry-pick or a rebase), `
            + `so the work is already in ${current}. A squash merge would not show up here.`;
        }

        const behind = Math.max(...[row.local, ...row.remotes.map((place) => place.branch)].map((branch) => branch?.baseBehind ?? 0));

        return `${plural(row.ahead, 'commit')} are not in ${current} yet${behind > 0 ? `; ${current} has ${plural(behind, 'commit')} it does not have` : ''}.`;
      }
      default:
        return `Its newest commit, ${newest}, is in ${current}. Deleting the branch loses no work: every commit stays in ${current}.`;
    }
  }

  /** Waar de branch staat: hier en op elke remote, met wat je er kunt doen. */
  protected placesOf(row: BranchRow): PlaceView[] {

    const local = row.local;
    const places: PlaceView[] = [];
    const none = (): void => undefined;

    if (local === null) {
      places.push({ where: 'here', state: 'not here', tone: 'muted', action: row.remotes.length > 0 ? 'Check out' : '', run: () => this.checkout(row.remotes[0].branch) });
    } else {
      places.push(
        local.current
          ? { where: 'here', state: `checked out, ${shortHash(local.commit)}`, tone: 'plain', action: '', run: none }
          : { where: 'here', state: shortHash(local.commit), tone: 'plain', action: 'Switch', run: () => this.switchTo(local) },
      );
    }

    for (const remote of this.store.remotes()) {
      const place = row.remotes.find((item) => item.where === remote);
      const upstream = local !== null && local.upstream === `${remote}/${row.name}`;

      if (place === undefined) {
        places.push({ where: remote, state: 'not there', tone: 'muted', action: row.current ? 'Push here too' : '', run: () => this.pushTo(remote) });
      } else if (row.current && place.branch.baseBehind > 0) {
        places.push({
          where: remote,
          state: `${plural(place.branch.baseBehind, 'commit')} behind${upstream ? ' (tracked)' : ''}`,
          tone: 'push',
          action: upstream ? 'Push' : 'Push here too',
          run: () => (upstream ? this.push() : this.pushTo(remote)),
        });
      } else if (local !== null && place.branch.commit === local.commit) {
        places.push({ where: remote, state: `the same commit${upstream ? ' (tracked)' : ''}`, tone: 'plain', action: '', run: none });
      } else {
        places.push({ where: remote, state: shortHash(place.branch.commit), tone: 'plain', action: '', run: none });
      }
    }

    return places;
  }

  /** "on origin and codeberg", "here and on origin": waar Delete de branch weghaalt. */
  protected deleteWhere(row: BranchRow): string {

    const places = [...(row.local !== null ? ['here'] : []), ...row.remotes.map((place) => place.where)];

    return row.local === null ? `on ${listText(places)}` : places.length === 1 ? 'here' : `here and on ${listText(places.slice(1))}`;
  }

  /** Haalt een gemergede branch overal weg, na een vraag die zegt waar. */
  protected async deleteEverywhere(row: BranchRow): Promise<void> {

    const where = this.deleteWhere(row);
    const ok = await confirm(this.dialog, {
      title: `Delete ${row.name} ${where}?`,
      message: `Everything in it is in ${this.current()}, so no work is lost.` + (row.remotes.length > 0 ? ' Others who use the remote no longer see the branch there.' : ''),
      confirm: 'Delete',
      danger: true,
    });

    if (ok) {
      await this.store.deleteEverywhere(row.name, row.local !== null, row.remotes.map((place) => place.where));
      this.selectedName.set(null);
    }
  }

  protected push(): void {

    void this.sync.push();
  }

  protected pushTo(remote: string): void {

    void this.sync.pushTo(remote).then(() => this.store.load());
  }

  protected review(): void {

    void this.router.navigateByUrl('/outgoing');
  }

  /** "origin" uit "origin/main". */
  protected remoteOf(upstream: string): string {

    return this.store.remotes().find((remote) => upstream.startsWith(`${remote}/`)) ?? upstream;
  }

  protected compareTag(tag: TagInfo): void {

    void openCompare(this.router, tag.name, this.current());
  }

  private async loadInfo(root: string | undefined, commit: string, request: Latest, target: { set(value: BrowseInfo | null): void }): Promise<void> {

    const isCurrent = request.next();

    target.set(null);

    if (root === undefined || commit === '') {
      return;
    }

    try {
      const info = await this.backend.browseInfo(root, commit, '');

      if (isCurrent()) {
        target.set(info);
      }
    } catch {
      // Zonder de laatste commits staat de rest van het dossier er nog.
    }
  }

  /**
   * Release…: toont het plan (volgende versie, notes, CI), en maakt dan de tag en pusht hem. Daarna
   * volgt de balk bovenaan hoe CI op die commit erbij staat.
   */
  protected async release(): Promise<void> {

    const plan = await this.releases.plan();

    if (plan === null) {
      return;
    }

    const choice = await askRelease(this.dialog, plan);

    if (choice !== null) {
      await this.releases.create(choice);
    }
  }

  /** Wat de balk van een release zegt over CI, en over de release op de forge zodra die er is. */
  protected releaseText(): string {

    const watch = this.releases.watch();
    const page = watch?.page;
    const onForge = page ? ` The release is on the forge${page.draft ? ' as a draft' : ''} with ${plural(page.assets, 'file')}.` : '';

    return [this.ciText() + onForge, ...(watch?.warnings ?? [])].join(' ');
  }

  private ciText(): string {

    const watch = this.releases.watch();

    switch (watch?.ci) {
      case 'passed':
        return `Release ${watch.tag} is pushed, and CI passed.`;
      case 'failed':
        return `Release ${watch.tag} is pushed, but CI failed on it. Look at the forge.`;
      case 'running':
        return `Release ${watch.tag} is pushed. CI is running…`;
      case 'unknown':
        return `Release ${watch.tag} is pushed. The app stopped waiting for CI; History shows its status.`;
      default:
        return watch ? `Release ${watch.tag} is pushed. Waiting for CI to start…` : '';
    }
  }

  protected onFilter(value: string): void {

    this.filter.set(value);
  }

  protected switchTo(branch: BranchInfo): void {

    void this.store.switchTo(branch.name);
  }

  protected checkout(branch: BranchInfo): void {

    void this.store.checkoutRemote(branch.name);
  }

  /** Of een branch een git-flow-branch is (op het voorvoegsel uit de configuratie), en welke soort. */
  protected flowOf(branch: BranchInfo): FlowBranch | null {

    return flowBranchOf(branch.name, this.gitFlow.settings());
  }

  /** Start een feature, release of hotfix; zonder configuratie vraagt het eerst om git flow op te zetten. */
  protected startFlow(kind: 'feature' | 'release' | 'hotfix'): Promise<void> {

    return this.gitFlowActions.start(kind);
  }

  /** Rondt een git-flow-branch af. */
  protected finishFlow(branch: BranchInfo): Promise<void> {

    return this.gitFlowActions.finish(branch.name);
  }

  /** Zet git flow op in deze repository, na een bevestiging met de sleutels. */
  protected setUpFlow(): Promise<void> {

    return this.gitFlowActions.initialize();
  }

  /** Een nieuwe branch vanaf HEAD, of vanaf een branch of tag als die is meegegeven. */
  protected async create(from?: BranchInfo | TagInfo): Promise<void> {

    const result = await prompt(this.dialog, {
      title: from === undefined ? 'New branch' : `New branch from ${from.name}`,
      label: 'Name',
      confirm: 'Create',
      hint: 'For example feature/login. No spaces.',
      checkbox: { label: 'Switch to the new branch', value: true },
      suggest: { label: 'Suggest a name from my changes', run: () => this.store.suggestName(sentGate(this.dialog)) },
    });

    if (result !== null) {
      await this.store.create(result.value, from === undefined ? '' : startPoint(from), result.checked);
    }
  }

  /**
   * Een tag op de punt van een lokale branch, of op HEAD zonder branch. Dezelfde dialoog en dezelfde
   * store-methode als in Historie.
   */
  protected async createTag(from?: BranchInfo): Promise<void> {

    const hash = from?.commit ?? this.repositories.repository()?.head.commit ?? '';

    if (hash === '') {
      return;
    }

    const answer = await askCreateTag(this.dialog, { commit: shortHash(hash) });

    if (answer !== null) {
      await this.store.createTag({ name: answer.name, hash, message: answer.message, sign: answer.sign });
    }
  }

  /** De details van een tag: bericht, tagger en handtekening. */
  protected async details(tag: TagInfo): Promise<void> {

    await showTagDetails(this.dialog, tag.name);
  }

  /**
   * Ondertekent een tag die dat nog niet is. Een tag is niet te veranderen: de naam gaat naar een nieuw
   * tag-object op dezelfde commit, met een bericht. Een geannoteerde tag houdt zijn bericht als
   * voorstel; een lichte tag krijgt zijn naam als bericht.
   */
  protected async signTag(tag: TagInfo): Promise<void> {

    const result = await prompt(this.dialog, {
      title: `Sign tag ${tag.name}`,
      label: 'Message',
      value: tag.annotated ? tag.subject : tag.name,
      confirm: 'Sign',
      hint: 'The tag is replaced by a signed one on the same commit, with your signing key from Settings. '
        + 'A copy that is already on a remote stays as it was: delete it there and push this one. Undo puts the old tag back.',
    });

    if (result !== null) {
      await this.store.signTag(tag.name, result.value);
    }
  }

  protected pushTag(tag: TagInfo, remote: string): void {

    void this.store.pushTag(remote, tag.name);
  }

  protected async deleteTag(tag: TagInfo): Promise<void> {

    const ok = await confirm(this.dialog, {
      title: `Delete tag ${tag.name} here?`,
      message: 'A copy on a remote stays, and the next fetch can bring it back: delete it there first if it should be gone. Undo puts the tag back.',
      confirm: 'Delete',
      danger: true,
    });

    if (ok) {
      await this.store.deleteTag(tag.name);
    }
  }

  /** Kijkt eerst waar de tag op de remote staat, en vraagt dan om bevestiging met wat daar echt staat. */
  protected async deleteRemoteTag(tag: TagInfo, remote: string): Promise<void> {

    const there = await this.store.remoteTag(remote, tag.name);

    if (there === null) {
      return;
    }

    if (there.object === '') {
      this.toasts.error(`${remote} has no tag ${tag.name}.`);

      return;
    }

    const ok = await confirm(this.dialog, {
      title: `Delete tag ${tag.name} on ${remote}?`,
      message:
        (there.same ? '' : `The tag on ${remote} differs from yours: it points to ${shortHash(there.commit)}. You can't get it back from here.\n`)
        + 'Others who already fetched it keep their copy.',
      confirm: 'Delete on remote',
      danger: true,
    });

    if (ok) {
      await this.store.deleteRemoteTag(remote, tag.name, there.object);
    }
  }

  protected async rename(branch: BranchInfo): Promise<void> {

    const result = await prompt(this.dialog, { title: `Rename ${branch.name}`, label: 'New name', value: branch.name, confirm: 'Rename' });

    if (result !== null && result.value !== branch.name) {
      await this.store.rename(branch.name, result.value);
    }
  }

  protected async delete(branch: BranchInfo): Promise<void> {

    const remote = branch.upstream !== '' && !branch.upstreamGone ? `${branch.upstream} stays on the remote.` : "It isn't on a remote.";
    const ok = await confirm(this.dialog, {
      title: `Delete ${branch.name}?`,
      message: `The branch is deleted locally. ${remote}`,
      confirm: 'Delete',
      danger: true,
    });

    if (!ok || (await this.store.delete(branch.name, false)) !== 'not_merged') {
      return;
    }

    const force = await confirm(this.dialog, {
      title: `${branch.name} has commits that aren't anywhere else`,
      message: "They aren't in the current branch or on the remote. Once deleted, they can only be recovered through the reflog.",
      confirm: 'Delete anyway',
      danger: true,
    });

    if (force) {
      await this.store.delete(branch.name, true);
    }
  }

  /** Haalt gemergede branches en branches waarvan de remote weg is in één keer weg, na een dialoog met de keuze. */
  protected async cleanUp(): Promise<void> {

    const plan = await this.store.cleanupPlan();

    if (plan === null) {
      return;
    }

    const names = await askCleanup(this.dialog, plan);

    if (names !== null) {
      await this.store.deleteMany(names);
    }
  }

  /** Merget een branch of tag in de huidige branch, na een dialoog met de keuze voor --no-ff. */
  protected async merge(ref: BranchInfo | TagInfo): Promise<void> {

    await this.integrate.merge(ref.name, this.current());
  }

  /** Bouwt de huidige branch opnieuw op bovenop een branch of tag. */
  protected async rebase(onto: BranchInfo | TagInfo): Promise<void> {

    await this.integrate.rebase(this.current(), onto.name);
  }

  /** De volledige naam, bij een remote branch met de remote ervoor (origin/main). */
  protected copyName(ref: BranchInfo | TagInfo): void {

    this.copier.copy(ref.name, ref.name);
  }

  /**
   * Compare met deze branch of tag als B. A is wat het meest voor de hand ligt, en is daar te
   * veranderen: bij een tag de tag ervoor (op datum, voor "wat zit er in deze release?"), bij de
   * huidige branch zijn upstream, en anders de huidige branch.
   */
  protected compare(ref: BranchInfo | TagInfo): void {

    void openCompare(this.router, this.compareBase(ref), ref.name);
  }

  private compareBase(ref: BranchInfo | TagInfo): string {

    if (!('remote' in ref)) {
      const time = ref.commitTime.getTime();
      const earlier = this.store
        .tags()
        .filter((tag) => tag.commitTime.getTime() < time)
        .reduce<TagInfo | null>((best, tag) => (best === null || tag.commitTime.getTime() > best.commitTime.getTime() ? tag : best), null);

      return earlier?.name ?? this.current();
    }

    return ref.current ? ref.upstream : this.current();
  }

  private matches(name: string): boolean {

    const filter = this.filter().trim().toLowerCase();

    return filter === '' || name.toLowerCase().includes(filter);
  }
}

/** Een branch op zijn naam; een tag op zijn commit, zodat een tag nooit als optie of revisie-uitdrukking gelezen wordt. */
function startPoint(from: BranchInfo | TagInfo): string {

  return 'remote' in from ? from.name : from.commit;
}
