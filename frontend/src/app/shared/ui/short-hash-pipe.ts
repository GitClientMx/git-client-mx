import { Pipe, PipeTransform } from '@angular/core';

import { shortHash } from '../format';

/** `{{ commit.hash | shortHash }}`: de eerste zeven tekens van een hash. */
@Pipe({ name: 'shortHash' })
export class ShortHashPipe implements PipeTransform {

  transform(hash: string): string {

    return shortHash(hash);
  }
}
