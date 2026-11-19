import { DestroyRef, Injectable, computed, effect, inject, signal, untracked } from '@angular/core';

import { Backend, Signature } from '../wails/backend';
import { RepositoryStore } from './repository-store';

/** Zo lang nadat de commits in beeld veranderden, vraagt de store pas: niet bij elke scrollstap. */
export const SIGNATURE_ASK_DELAY = 300;

/**
 * De handtekening van commits in de geopende repository. Alleen voor wat in beeld is (de lijst
 * meldt met `show` welke commits dat zijn) en voor de commit in de details (`ensure`): per
 * ondertekende commit start git ssh-keygen of gpg. De backend houdt een cache bij, en de store
 * onthoudt wat hij weet tot de repository wisselt of de instellingen veranderen (`refresh`).
 *
 * `null` betekent: niet ondertekend. Een commit die er niet in staat, is (nog) niet gevraagd.
 * Een fout geeft geen melding: dan staat er gewoon niets.
 */
@Injectable({ providedIn: 'root' })
export class SignatureStore {

  private readonly backend = inject(Backend);
  private readonly repositories = inject(RepositoryStore);

  private readonly known = signal<Partial<Record<string, Signature | null>>>({});
  private readonly root = computed(() => this.repositories.repository()?.root ?? null);

  /** Per commit-hash de handtekening, of `null` voor een commit zonder. */
  readonly signatures = this.known.asReadonly();

  /** De commits die nu in beeld zijn. */
  private visible: string[] = [];
  /** Commits die de details nodig hebben, ook als ze niet in beeld zijn. */
  private extra = new Set<string>();
  private timer: ReturnType<typeof setTimeout> | undefined;
  private asking = false;
  private again = false;
  /** Verhoogd bij een andere repository of andere instellingen; een ouder antwoord telt dan niet. */
  private generation = 0;

  constructor() {

    let lastRoot = untracked(this.root);

    effect(() => {
      const root = this.root();

      if (root !== lastRoot) {
        lastRoot = root;
        untracked(() => this.reset(true));
      }
    });

    inject(DestroyRef).onDestroy(() => clearTimeout(this.timer));
  }

  /** Deze commits zijn nu in beeld; de store vraagt hun handtekening even later. */
  show(hashes: string[]): void {

    this.visible = hashes;
    this.schedule(SIGNATURE_ASK_DELAY);
  }

  /** De details tonen deze commit: vraag hem meteen als de store hem nog niet kent. */
  ensure(hash: string): void {

    if (hash in this.known() || this.extra.has(hash)) {
      return;
    }

    this.extra.add(hash);
    this.schedule(0);
  }

  /** De instellingen veranderden: alles opnieuw vragen, te beginnen met wat in beeld is. */
  refresh(): void {

    this.reset(false);
    this.schedule(0);
  }

  private schedule(delay: number): void {

    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.ask(), delay);
  }

  private async ask(): Promise<void> {

    if (this.asking) {
      this.again = true;

      return;
    }

    const root = this.root();
    const known = this.known();
    const hashes = [...new Set([...this.visible, ...this.extra])].filter((hash) => !(hash in known));
    const generation = this.generation;

    this.extra.clear();

    if (root === null || hashes.length === 0) {
      return;
    }

    this.asking = true;

    try {
      const answer = await this.backend.signatures(root, hashes);

      if (generation === this.generation) {
        const next = { ...this.known() };

        for (const hash of hashes) {
          next[hash] = answer[hash] ?? null;
        }

        this.known.set(next);
      }
    } catch {
      // Stil: zonder uitslag toont Historie niets.
    } finally {
      if (generation === this.generation) {
        this.asking = false;
      }
    }

    if (generation === this.generation && this.again) {
      this.again = false;
      this.schedule(0);
    }
  }

  private reset(forgetVisible: boolean): void {

    this.generation++;
    clearTimeout(this.timer);

    if (forgetVisible) {
      this.visible = [];
    }

    this.extra.clear();
    this.asking = false;
    this.again = false;
    this.known.set({});
  }
}
