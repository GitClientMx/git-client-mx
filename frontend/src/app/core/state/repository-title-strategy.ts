import { Injectable, inject } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { RouterStateSnapshot, TitleStrategy } from '@angular/router';

import { RepositoryStore } from './repository-store';

/**
 * Zet de paginatitel bij elke navigatie.
 *
 * De standaardstrategie laat de titel staan als een route er geen heeft. Dan blijft "Dossiers" in beeld
 * nadat je naar Changes gaat. Hier valt zo'n route terug op de titel van de actieve repository.
 */
@Injectable({ providedIn: 'root' })
export class RepositoryTitleStrategy extends TitleStrategy {

  private readonly title = inject(Title);
  private readonly store = inject(RepositoryStore);

  override updateTitle(snapshot: RouterStateSnapshot): void {

    this.title.setTitle(this.buildTitle(snapshot) ?? this.store.title());
  }
}
