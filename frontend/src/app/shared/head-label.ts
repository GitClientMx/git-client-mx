import type { Head } from '../core/wails/backend';

/**
 * Een korte omschrijving van HEAD, voor de branch-knop in de top bar.
 */
export function headLabel(head: Head): string {

  if (head.detached) {
    return `losgekoppeld op ${head.commit.slice(0, 7)}`;
  }

  if (head.unborn) {
    return `${head.branch} (nog geen commits)`;
  }

  return head.branch;
}
