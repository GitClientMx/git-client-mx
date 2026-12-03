import type { Head } from '../core/wails/backend';
import { shortHash } from './format';

/**
 * Een korte omschrijving van HEAD, voor de branch-knop in de top bar.
 */
export function headLabel(head: Head): string {

  if (head.detached) {
    return `detached at ${shortHash(head.commit)}`;
  }

  if (head.unborn) {
    return `${head.branch} (no commits yet)`;
  }

  return head.branch;
}
