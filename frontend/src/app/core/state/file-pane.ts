import { signal, untracked } from '@angular/core';

import { Backend, CommitFile } from '../wails/backend';
import { DiffLoader, DiffTask, withImages } from './diff-loader';

/**
 * Een gekozen bestand met zijn diff, zoals naast een lijst bestanden van een commit, stash of vergelijking. `task` zegt
 * hoe de diff van een bestand opgehaald wordt; `null` als dat nu niet kan (geen repository, geen commit): dan gaat het
 * paneel leeg. Witruimte negeren aan of uit haalt de diff vanzelf opnieuw op (zie DiffLoader). Maak hem in een
 * injectiecontext.
 */
export class FilePane<F> {

  private readonly fileState = signal<F | null>(null);
  private readonly loader = new DiffLoader();

  /** Het gekozen bestand, of `null`. */
  readonly file = this.fileState.asReadonly();
  readonly diff = this.loader.diff;
  /** Bij een gewijzigde afbeelding: voor en na. */
  readonly images = this.loader.images;
  readonly loading = this.loader.loading;
  readonly error = this.loader.error;

  constructor(private readonly task: (file: F) => DiffTask | null) {}

  /** Kiest een bestand en haalt zijn diff op; `null` maakt het paneel leeg. */
  select(file: F | null): void {

    this.fileState.set(file);
    this.reload();
  }

  /** Haalt de diff van het gekozen bestand opnieuw op, bijvoorbeeld als de commit eronder veranderde. */
  reload(): void {

    const file = this.fileState();
    const task = file === null ? null : untracked(() => this.task(file));

    if (task === null) {
      this.loader.clear();

      return;
    }

    void this.loader.load(task);
  }

  /** Een fout van iets dat aan de diff voorafgaat, zoals de bestanden van een commit ophalen. */
  fail(error: unknown): void {

    this.loader.fail(error);
  }
}

/** De diff van een bestand in een commit, met de plaatjes erbij als het een afbeelding is. */
export function commitFileDiff(backend: Backend, root: string, hash: string, file: CommitFile): DiffTask {

  return async (ignoreWhitespace) => {
    const diff = await backend.commitDiff(root, hash, file.path, file.origPath, ignoreWhitespace);

    return withImages(diff, file.path, () => backend.commitImages(root, hash, file.path, file.origPath));
  };
}

/** De diff van een bestand tussen twee standen, met de plaatjes erbij als het een afbeelding is. */
export function compareFileDiff(backend: Backend, root: string, from: string, to: string, file: CommitFile): DiffTask {

  return async (ignoreWhitespace) => {
    const diff = await backend.compareDiff(root, from, to, file.path, file.origPath, ignoreWhitespace);

    return withImages(diff, file.path, () => backend.compareImages(root, from, to, file.path, file.origPath));
  };
}
