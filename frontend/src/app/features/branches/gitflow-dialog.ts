import { DIALOG_DATA, Dialog, DialogRef } from '@angular/cdk/dialog';
import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';

import { GitFlowSettings } from '../../core/wails/backend';
import { inputValue } from '../../shared/format';
import { Icon } from '../../shared/ui/icon';
import { openDialog } from '../../shared/ui/open-dialog';
import { branchNameError, configKeys, prefixError, USUAL_PREFIXES } from './gitflow-setup';

/** Wat de dialoog nodig heeft: het voorstel van de backend, en de lokale branches om te zeggen wat er al is. */
interface GitFlowContext {
  settings: GitFlowSettings;
  /** De lokale branches; leeg als de lijst er (nog) niet is, dan zegt de dialoog niets over bestaan. */
  branches: readonly string[];
}

/** Een voorvoegsel in het formulier. */
type PrefixKey = 'feature' | 'bugfix' | 'release' | 'hotfix' | 'support';

const PREFIXES: { key: PrefixKey; label: string }[] = [
  { key: 'feature', label: 'Feature' },
  { key: 'bugfix', label: 'Bugfix' },
  { key: 'release', label: 'Release' },
  { key: 'hotfix', label: 'Hotfix' },
  { key: 'support', label: 'Support' },
];

/**
 * Git flow opzetten (canvas D27): in één beeld hoe werk beweegt (feature → develop → release → main, en een hotfix terug), de
 * twee branches en de voorvoegsels als velden met de gebruikelijke waarden, en de config-sleutels alleen op verzoek. Een
 * branchnaam die niet kan of een voorvoegsel zonder "/" wordt bij het veld gemeld; de knop wacht dan. Onderaan staat wat er
 * gebeurt: alleen de config, of ook develop maken.
 */
@Component({
  selector: 'app-gitflow-dialog',
  imports: [Icon],
  templateUrl: './gitflow-dialog.html',
  styleUrl: './gitflow-dialog.scss',
  changeDetection: ChangeDetectionStrategy.OnPush,
})
export class GitFlowDialog {

  private readonly context = inject<GitFlowContext>(DIALOG_DATA);
  protected readonly ref = inject<DialogRef<GitFlowSettings | null>>(DialogRef);
  protected readonly value = inputValue;
  protected readonly prefixes = PREFIXES;

  protected readonly master = signal(this.context.settings.master);
  protected readonly develop = signal(this.context.settings.develop);
  protected readonly values = signal<Record<PrefixKey, string>>({
    feature: this.context.settings.feature,
    bugfix: this.context.settings.bugfix,
    release: this.context.settings.release,
    hotfix: this.context.settings.hotfix,
    support: this.context.settings.support,
  });
  protected readonly versionTag = signal(this.context.settings.versionTag);
  protected readonly showKeys = signal(false);

  private readonly known = computed(() => this.context.branches.length > 0);

  /** Of de ontwikkelbranch er al is: voor de naam die de backend voorstelde weet hij het zelf, anders kijkt de lijst. */
  protected readonly developExists = computed(() => {
    const name = this.develop().trim();

    return name === this.context.settings.develop ? this.context.settings.developExists : this.context.branches.includes(name);
  });
  protected readonly masterExists = computed(() => this.context.branches.includes(this.master().trim()));

  protected readonly masterError = computed(() => {
    const error = branchNameError(this.master().trim());

    if (error !== null) {
      return error;
    }

    return this.known() && !this.masterExists() ? `There is no branch ${this.master().trim()}; develop would start from it.` : null;
  });
  protected readonly developError = computed(() => {
    const name = this.develop().trim();

    return branchNameError(name) ?? (name === this.master().trim() ? 'Use another branch than the production branch.' : null);
  });
  protected readonly versionError = computed(() => (/\s/.test(this.versionTag()) ? 'No spaces in the version tag.' : null));

  protected prefixErrorOf(key: PrefixKey): string | null {

    return prefixError(this.values()[key]);
  }

  protected readonly canSubmit = computed(
    () => this.masterError() === null && this.developError() === null && this.versionError() === null && PREFIXES.every(({ key }) => this.prefixErrorOf(key) === null),
  );

  /** Wat er geschreven wordt, met de waarden zoals ze nu in het formulier staan. */
  protected readonly result = computed<GitFlowSettings>(() => ({
    ...this.context.settings,
    master: this.master().trim(),
    develop: this.develop().trim(),
    ...this.values(),
    versionTag: this.versionTag().trim(),
    developExists: this.developExists(),
  }));
  protected readonly keys = computed(() => configKeys(this.result()));

  /** Het voorbeeld onder de versietag: "Release 1.2 is tagged v1.2". */
  protected readonly tagExample = computed(() => `Release 1.2 is tagged ${this.versionTag().trim()}1.2`);

  /** De regel onderaan: wat er gebeurt. */
  protected readonly summary = computed(() =>
    this.developExists() ? "Writes to this repository's config; no branch is created" : `Writes to this repository's config and creates ${this.develop().trim() || 'develop'}`,
  );

  /** Een voorvoegsel van het voorbeeld bovenaan, zoals het nu in het formulier staat. */
  protected example(key: PrefixKey, name: string): string {

    return this.values()[key] + name;
  }

  protected setPrefix(key: PrefixKey, event: Event): void {

    const text = this.value(event);

    this.values.update((values) => ({ ...values, [key]: text }));
  }

  /** Zet de voorvoegsels en de versietag terug op wat git flow gewoonlijk gebruikt. */
  protected resetPrefixes(): void {

    this.values.set({ ...USUAL_PREFIXES });
    this.versionTag.set('');
  }

  protected submit(event: Event): void {

    event.preventDefault();

    if (this.canSubmit()) {
      this.ref.close(this.result());
    }
  }
}

/**
 * Vraagt hoe git flow opgezet wordt, met het voorstel van de backend ingevuld.
 *
 * @returns de instellingen om te schrijven, of `null` bij annuleren.
 */
export async function askGitFlow(dialog: Dialog, settings: GitFlowSettings, branches: readonly string[]): Promise<GitFlowSettings | null> {

  return (await openDialog<GitFlowSettings | null, GitFlowContext>(dialog, GitFlowDialog, {
    data: { settings, branches },
    ariaLabelledBy: 'gitflow-title',
  })) ?? null;
}
