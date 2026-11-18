import { Pipe, PipeTransform } from '@angular/core';

import { plural } from '../format';

/** `{{ n | plural: 'file' }}` geeft "1 file" of "3 files"; `plural: 'stash' : 'stashes'` voor een eigen meervoud. */
@Pipe({ name: 'plural' })
export class PluralPipe implements PipeTransform {

  transform(count: number, word: string, many?: string): string {

    return plural(count, word, many);
  }
}
