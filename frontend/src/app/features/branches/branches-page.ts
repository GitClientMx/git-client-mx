import { Clipboard } from '@angular/cdk/clipboard';
import { Dialog } from '@angular/cdk/dialog';
import { CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { DatePipe, NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { Router } from '@angular/router';

import { BranchStore } from '../../core/state/branch-store';
import { OperationOutcome, OperationStore } from '../../core/state/operation-store';
import { ReleaseStore } from '../../core/state/release-store';
import { RepositoryStore } from '../../core/state/repository-store';
import { BranchInfo, TagInfo } from '../../core/wails/backend';
import { errorText } from '../../core/wails/error-messages';
import { confirm } from '../../shared/ui/confirm-dialog';
import { Icon } from '../../shared/ui/icon';
import { prompt } from '../../shared/ui/prompt-dialog';
import { askCleanup } from './cleanup-dialog';
import { confirmMerge } from './merge-dialog';
import { askRelease } from './release-dialog';
import { showTagDetails } from './tag-details-dialog';
import { askCreateTag } from '../history/create-tag-dialog';
import { AskClaude } from '../assistant/ask-claude';
import { openCompare } from '../compare/compare-link';
import { StashRetry } from '../stash/stash-retry';
import { SignatureMark } from '../history/signature-mark';
import { ErrorBanner } from '../../shared/ui/error-banner';
import { plural } from '../../shared/format';

/** De remote branches van één remote. */
interface RemoteGroup {
  remote: string;
  branches: BranchInfo[];
}

/**
 * De weergave Branches: lokale branches (wisselen, aanmaken, hernoemen, verwijderen), remote
 * branches (uitchecken) en tags. Elk ervan is in de huidige branch te mergen, of de huidige
 * branch erop te rebasen, of met Compare te vergelijken. Die acties staan per rij in een menu: de
 * knop rechts, of een rechtsklik.
 */
@Component({
  selector: 'app-branches-page',
  imports: [ErrorBanner, CdkContextMenuTrigger, CdkMenu, CdkMenuItem, CdkMenuTrigger, DatePipe, NgTemplateOutlet, AskClaude, Icon, SignatureMark, StashRetry],
  templateUrl: './branches-page.html',
  styleUrl: './branches-page.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class BranchesPage {

  protected readonly store = inject(BranchStore);
  protected readonly operations = inject(OperationStore);
  protected readonly releases = inject(ReleaseStore);
  private readonly repositories = inject(RepositoryStore);
  private readonly dialog = inject(Dialog);
  private readonly clipboard = inject(Clipboard);
  private readonly router = inject(Router);

  protected readonly filter = signal('');

  protected readonly local = computed(() => this.store.local().filter((b) => this.matches(b.name)));
  protected readonly remoteGroups = computed<RemoteGroup[]>(() =>
    this.store.remotes().map((remote) => ({
      remote,
      branches: this.store.remote().filter((b) => b.name.startsWith(`${remote}/`) && this.matches(b.name)),
    })),
  );
  protected readonly tags = computed(() => this.store.tags().filter((t) => this.matches(t.name)));

  protected readonly errorMessage = errorText(this.store.error);
  protected readonly actionErrorMessage = errorText(this.store.actionError);
  protected readonly operationErrorMessage = errorText(this.operations.error);
  protected readonly releaseErrorMessage = errorText(this.releases.actionError);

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

  protected onFilter(event: Event): void {

    this.filter.set((event.target as HTMLInputElement).value.trim().toLowerCase());
  }

  protected switchTo(branch: BranchInfo): void {

    void this.store.switchTo(branch.name);
  }

  protected checkout(branch: BranchInfo): void {

    void this.store.checkoutRemote(branch.name);
  }

  /** Een nieuwe branch vanaf HEAD, of vanaf een branch of tag als die is meegegeven. */
  protected async create(from?: BranchInfo | TagInfo): Promise<void> {

    const result = await prompt(this.dialog, {
      title: from === undefined ? 'New branch' : `New branch from ${from.name}`,
      label: 'Name',
      confirm: 'Create',
      hint: 'For example feature/login. No spaces.',
      checkbox: { label: 'Switch to the new branch', value: true },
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

    const answer = await askCreateTag(this.dialog, { commit: hash.slice(0, 7) });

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
        + 'The app does not push tags: if this one is already on a remote, that one stays as it was until you push yourself. Undo puts the old tag back.',
    });

    if (result !== null) {
      await this.store.signTag(tag.name, result.value);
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

    const outlook = await this.operations.predictMerge(ref.name);
    const choice = await confirmMerge(this.dialog, ref.name, this.current(), outlook);

    if (choice !== null) {
      await this.afterOperation(await this.operations.merge(ref.name, choice.noFF));
    }
  }

  /** Bouwt de huidige branch opnieuw op bovenop een branch of tag. */
  protected async rebase(onto: BranchInfo | TagInfo): Promise<void> {

    const current = this.current();
    const branch = this.store.local().find((b) => b.current);
    const pushed = branch !== undefined && branch.upstream !== '' && !branch.upstreamGone;
    const ok = await confirm(this.dialog, {
      title: `Rebase ${current} onto ${onto.name}?`,
      message:
        `The commits that are only on ${current} are reapplied on top of ${onto.name} and get new hashes.` +
        (pushed ? `\nIf they're already on ${branch.upstream}, you'll need a force push afterwards; the app can't do that yet.` : ''),
      confirm: 'Rebase',
    });

    if (ok) {
      await this.afterOperation(await this.operations.rebase(onto.name));
    }
  }

  /** De volledige naam, bij een remote branch met de remote ervoor (origin/main). */
  protected copyName(ref: BranchInfo | TagInfo): void {

    this.clipboard.copy(ref.name);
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

  /** Bij conflicten naar Wijzigingen: daar staan ze, met de balk om verder te gaan. */
  private async afterOperation(outcome: OperationOutcome): Promise<void> {

    if (outcome === 'conflict') {
      await this.router.navigateByUrl('/changes');
    }
  }

  /** Een korte beschrijving van hoe een lokale branch zich tot zijn upstream verhoudt. */
  protected tracking(branch: BranchInfo): string {

    if (branch.upstream === '') {
      return 'no upstream';
    }

    if (branch.upstreamGone) {
      return `${branch.upstream} is gone`;
    }

    const parts = [branch.ahead > 0 ? `↑${branch.ahead}` : '', branch.behind > 0 ? `↓${branch.behind}` : ''].filter((part) => part !== '');

    return parts.length === 0 ? branch.upstream : `${branch.upstream} ${parts.join(' ')}`;
  }

  protected shortName(branch: BranchInfo, remote: string): string {

    return branch.name.slice(remote.length + 1);
  }

  private matches(name: string): boolean {

    const filter = this.filter();

    return filter === '' || name.toLowerCase().includes(filter);
  }
}

/** Een branch op zijn naam; een tag op zijn commit, zodat een tag nooit als optie of revisie-uitdrukking gelezen wordt. */
function startPoint(from: BranchInfo | TagInfo): string {

  return 'remote' in from ? from.name : from.commit;
}
