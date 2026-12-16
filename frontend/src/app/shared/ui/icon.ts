import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/** De iconen van de app. */
export type IconName =
  | 'repository'
  | 'branch'
  | 'chevron'
  | 'settings'
  | 'theme-system'
  | 'theme-light'
  | 'theme-dark'
  | 'refresh'
  | 'pull'
  | 'push'
  | 'publish'
  | 'changes'
  | 'history'
  | 'lifebuoy'
  | 'unified'
  | 'split'
  | 'list'
  | 'tree'
  | 'sparkles'
  | 'mic'
  | 'send'
  | 'stop'
  | 'pause'
  | 'play'
  | 'close'
  | 'plus'
  | 'undo'
  | 'stash'
  | 'command'
  | 'menu'
  | 'copy'
  | 'check'
  | 'tag'
  | 'switch'
  | 'compare'
  | 'merge'
  | 'rebase'
  | 'cherry-pick'
  | 'reset'
  | 'rename'
  | 'trash'
  | 'cut'
  | 'paste'
  | 'select-all'
  | 'redo'
  | 'minus'
  | 'blame'
  | 'commit'
  | 'apply'
  | 'whitespace'
  | 'worktree'
  | 'terminal'
  | 'key'
  | 'shield'
  | 'search'
  | 'folder'
  | 'file'
  | 'book'
  | 'power'
  | 'inbox'
  | 'eye'
  | 'message'
  | 'arrow-left'
  | 'more'
  | 'filter'
  | 'external'
  | 'activity'
  | 'cloud'
  | 'hat';

/**
 * Een klein lijnicoon (16 px) in de kleur van de tekst eromheen. Alleen decoratie: de knop
 * eromheen heeft de tekst of het aria-label.
 */
@Component({
  selector: 'app-icon',
  template: `
    <svg
      viewBox="0 0 24 24"
      [attr.width]="size()"
      [attr.height]="size()"
      fill="none"
      stroke="currentColor"
      stroke-width="2"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      @switch (name()) {
        @case ('repository') {
          <svg:path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
        }
        @case ('branch') {
          <svg:circle cx="6" cy="5" r="2" />
          <svg:circle cx="6" cy="19" r="2" />
          <svg:circle cx="18" cy="7" r="2" />
          <svg:path d="M6 7v10" />
          <svg:path d="M18 9c0 4-4 5-8 6.5" />
        }
        @case ('chevron') {
          <svg:path d="M6 9l6 6 6-6" />
        }
        @case ('settings') {
          <svg:path d="M4 6h9M17 6h3M4 12h3M11 12h9M4 18h11M19 18h1" />
          <svg:circle cx="15" cy="6" r="2" />
          <svg:circle cx="9" cy="12" r="2" />
          <svg:circle cx="17" cy="18" r="2" />
        }
        @case ('theme-system') {
          <svg:circle cx="12" cy="12" r="8" />
          <svg:path d="M12 4a8 8 0 0 1 0 16z" fill="currentColor" />
        }
        @case ('theme-light') {
          <svg:circle cx="12" cy="12" r="4" />
          <svg:path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" />
        }
        @case ('theme-dark') {
          <svg:path d="M20 14.5A8 8 0 1 1 9.5 4a6.5 6.5 0 0 0 10.5 10.5z" />
        }
        @case ('refresh') {
          <svg:path d="M20 11a8 8 0 0 0-14.6-4.5L4 8" />
          <svg:path d="M4 4v4h4" />
          <svg:path d="M4 13a8 8 0 0 0 14.6 4.5L20 16" />
          <svg:path d="M20 20v-4h-4" />
        }
        @case ('pull') {
          <svg:path d="M12 4v11" />
          <svg:path d="M7 10l5 5 5-5" />
          <svg:path d="M5 20h14" />
        }
        @case ('push') {
          <svg:path d="M12 20V9" />
          <svg:path d="M7 14l5-5 5 5" />
          <svg:path d="M5 4h14" />
        }
        @case ('changes') {
          <svg:path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
          <svg:path d="M14 3v5h5" />
          <svg:path d="M12 10v4M10 12h4M10 17h4" />
        }
        @case ('history') {
          <svg:path d="M3 12a9 9 0 1 0 3-6.7L3 8" />
          <svg:path d="M3 3v5h5" />
          <svg:path d="M12 7v5l3 2" />
        }
        @case ('lifebuoy') {
          <svg:circle cx="12" cy="12" r="9" />
          <svg:circle cx="12" cy="12" r="4" />
          <svg:path d="M5.6 5.6l3.6 3.6M14.8 14.8l3.6 3.6M14.8 9.2l3.6-3.6M5.6 18.4l3.6-3.6" />
        }
        @case ('unified') {
          <svg:rect x="4" y="4" width="16" height="16" rx="2" />
          <svg:path d="M4 12h16" />
        }
        @case ('split') {
          <svg:rect x="4" y="4" width="16" height="16" rx="2" />
          <svg:path d="M12 4v16" />
        }
        @case ('list') {
          <svg:path d="M9 6h11M9 12h11M9 18h11" />
          <svg:path d="M4.5 6h.01M4.5 12h.01M4.5 18h.01" />
        }
        @case ('tree') {
          <svg:path d="M5 4v13h5M5 9h5" />
          <svg:rect x="12" y="6.5" width="8" height="5" rx="1" />
          <svg:rect x="12" y="14.5" width="8" height="5" rx="1" />
        }
        @case ('sparkles') {
          <svg:path d="M10 3l1.8 5.2L17 10l-5.2 1.8L10 17l-1.8-5.2L3 10l5.2-1.8z" />
          <svg:path d="M18 3v4M16 5h4M18 16v4M16 18h4" />
        }
        @case ('mic') {
          <svg:rect x="9" y="3" width="6" height="11" rx="3" />
          <svg:path d="M5 11a7 7 0 0 0 14 0M12 18v3" />
        }
        @case ('send') {
          <svg:path d="M4 12l16-8-6 16-2.5-6.5z" />
          <svg:path d="M11.5 13.5L20 4" />
        }
        @case ('stop') {
          <svg:rect x="6" y="6" width="12" height="12" rx="2" />
        }
        @case ('pause') {
          <svg:rect x="6" y="5" width="4" height="14" rx="1" />
          <svg:rect x="14" y="5" width="4" height="14" rx="1" />
        }
        @case ('play') {
          <svg:path d="M7 4l12 8-12 8z" />
        }
        @case ('close') {
          <svg:path d="M6 6l12 12M18 6L6 18" />
        }
        @case ('plus') {
          <svg:path d="M12 5v14M5 12h14" />
        }
        @case ('undo') {
          <svg:path d="M9 14L4 9l5-5" />
          <svg:path d="M4 9h10.5a5.5 5.5 0 0 1 0 11H11" />
        }
        @case ('stash') {
          <svg:rect x="3" y="4" width="18" height="5" rx="1" />
          <svg:path d="M5 9v9a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V9" />
          <svg:path d="M10 13h4" />
        }
        @case ('command') {
          <svg:path d="M9 6a3 3 0 1 0-3 3h12a3 3 0 1 0-3-3v12a3 3 0 1 0 3-3H6a3 3 0 1 0 3 3z" />
        }
        @case ('copy') {
          <svg:rect x="9" y="9" width="11" height="11" rx="2" />
          <svg:path d="M5 15V5a2 2 0 0 1 2-2h10" />
        }
        @case ('check') {
          <svg:path d="M5 12.5l4.5 4.5L19 7.5" />
        }
        @case ('filter') {
          <svg:path d="M3 4h18l-7 8.5V19l-4 2v-8.5z" />
        }
        @case ('more') {
          <svg:circle cx="5" cy="12" r="1.25" />
          <svg:circle cx="12" cy="12" r="1.25" />
          <svg:circle cx="19" cy="12" r="1.25" />
        }
        @case ('menu') {
          <svg:path d="M4 6h16M4 12h16M4 18h16" />
        }
        @case ('publish') {
          <svg:path d="M7 18a4.5 4.5 0 0 1-.6-8.96A6 6 0 0 1 18 8.5a3.75 3.75 0 0 1 .5 7.47" />
          <svg:path d="M12 12v8" />
          <svg:path d="M9 15l3-3 3 3" />
        }
        @case ('tag') {
          <svg:path d="M4 4h7l9 9-7 7-9-9z" />
          <svg:circle cx="8" cy="8" r="1.5" />
        }
        @case ('switch') {
          <svg:path d="M4 8h15M16 5l3 3-3 3" />
          <svg:path d="M20 16H5M8 13l-3 3 3 3" />
        }
        @case ('compare') {
          <svg:circle cx="6" cy="18" r="2" />
          <svg:circle cx="18" cy="6" r="2" />
          <svg:path d="M6 16V9a3 3 0 0 1 3-3h5M12 4l2 2-2 2" />
          <svg:path d="M18 8v7a3 3 0 0 1-3 3h-5M12 16l-2 2 2 2" />
        }
        @case ('merge') {
          <svg:path d="M8 7l4-4 4 4" />
          <svg:path d="M12 3v8c0 2-1 3-2.5 4.5L5 20" />
          <svg:path d="M19 20l-4.5-4.5" />
        }
        @case ('rebase') {
          <svg:circle cx="6" cy="6" r="2" />
          <svg:circle cx="6" cy="18" r="2" />
          <svg:path d="M6 8v8" />
          <svg:circle cx="18" cy="18" r="2" />
          <svg:path d="M18 16V5M15 8l3-3 3 3" />
        }
        @case ('cherry-pick') {
          <svg:circle cx="7" cy="17" r="3.5" />
          <svg:circle cx="17" cy="16" r="3.5" />
          <svg:path d="M7 13.5c1-4.5 3-8.5 6-10.5c1.5 3.5 3 7 4 9.5" />
          <svg:path d="M13 3c2-1 5-1 7 1c-2 1.5-5 1.5-7-1z" />
        }
        @case ('reset') {
          <svg:path d="M11 6l-7 6 7 6z" />
          <svg:path d="M20 6l-7 6 7 6z" />
        }
        @case ('rename') {
          <svg:path d="M4 20h4L19 9a2.8 2.8 0 0 0-4-4L4 16z" />
          <svg:path d="M13.5 6.5l4 4" />
        }
        @case ('trash') {
          <svg:path d="M4 7h16M9 7V4h6v3" />
          <svg:path d="M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12" />
          <svg:path d="M10 11v6M14 11v6" />
        }
        @case ('cut') {
          <svg:circle cx="6" cy="7" r="3" />
          <svg:circle cx="6" cy="17" r="3" />
          <svg:path d="M8.5 8.5L20 18M8.5 15.5L20 6" />
        }
        @case ('paste') {
          <svg:rect x="9" y="3" width="6" height="4" rx="1" />
          <svg:path d="M9 5H7a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-2" />
        }
        @case ('select-all') {
          <svg:rect x="4" y="4" width="16" height="16" rx="2" stroke-dasharray="3 3" />
          <svg:rect x="8.5" y="8.5" width="7" height="7" rx="1" />
        }
        @case ('redo') {
          <svg:path d="M15 14l5-5-5-5" />
          <svg:path d="M20 9H9.5a5.5 5.5 0 0 0 0 11H13" />
        }
        @case ('minus') {
          <svg:path d="M5 12h14" />
        }
        @case ('blame') {
          <svg:circle cx="12" cy="8" r="4" />
          <svg:path d="M4 21a8 8 0 0 1 16 0" />
        }
        @case ('commit') {
          <svg:circle cx="12" cy="12" r="3" />
          <svg:path d="M3 12h6M15 12h6" />
        }
        @case ('apply') {
          <svg:path d="M12 15V4M8 8l4-4 4 4" />
          <svg:path d="M4 14v4a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-4" />
        }
        @case ('whitespace') {
          <!-- Het teken voor een spatie (␣). -->
          <svg:path d="M4 10v5h16v-5" />
        }
        @case ('worktree') {
          <!-- Lagen: meer werkmappen van dezelfde repository. -->
          <svg:path d="M12 3l9 4.5-9 4.5-9-4.5z" />
          <svg:path d="M3 12l9 4.5 9-4.5" />
          <svg:path d="M3 16.5l9 4.5 9-4.5" />
        }
        @case ('power') {
          <svg:path d="M12 3v9M7 6.5a8 8 0 1 0 10 0" />
        }
        @case ('terminal') {
          <svg:rect x="3" y="4" width="18" height="16" rx="2" />
          <svg:path d="M7 9l3 3-3 3M13 15h4" />
        }
        @case ('key') {
          <svg:circle cx="8" cy="15" r="4" />
          <svg:path d="M11 12l9-9M16 7l3 3M14 9l2 2" />
        }
        @case ('shield') {
          <svg:path d="M12 3l7 3v6c0 4.5-3 7.5-7 9-4-1.5-7-4.5-7-9V6z" />
        }
        @case ('folder') {
          <svg:path d="M3 6a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z" />
        }
        @case ('file') {
          <svg:path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
          <svg:path d="M14 3v5h5" />
        }
        @case ('search') {
          <svg:circle cx="11" cy="11" r="7" />
          <svg:path d="M21 21l-4.3-4.3" />
        }
        @case ('book') {
          <svg:path d="M2 3h6a4 4 0 0 1 4 4v14a3 3 0 0 0-3-3H2z" />
          <svg:path d="M22 3h-6a4 4 0 0 0-4 4v14a3 3 0 0 1 3-3h7z" />
        }
        @case ('inbox') {
          <svg:path d="M22 12h-6l-2 3h-4l-2-3H2" />
          <svg:path d="M5.5 5.1L2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1z" />
        }
        @case ('eye') {
          <svg:path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z" />
          <svg:circle cx="12" cy="12" r="3" />
        }
        @case ('message') {
          <svg:path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />
        }
        @case ('arrow-left') {
          <svg:path d="M19 12H5M12 19l-7-7 7-7" />
        }
        @case ('external') {
          <svg:path d="M14 4h6v6" />
          <svg:path d="M20 4l-9 9" />
          <svg:path d="M18 14v4a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h4" />
        }
        @case ('activity') {
          <svg:path d="M3 12h4l3-8 4 16 3-8h4" />
        }
        @case ('cloud') {
          <svg:path d="M7 19a5 5 0 0 1-.7-9.95A6.5 6.5 0 0 1 18.5 9a4.5 4.5 0 0 1-.5 10z" />
        }
        @case ('hat') {
          <!-- Een geheim agent: een gleufhoed met een rechte rand en een bril eronder. -->
          <svg:path d="M3 11h18" />
          <svg:path d="M6.5 11l1.2-5.2c.2-.8 1-1.2 1.8-.9L12 6l2.5-1.1c.8-.3 1.6.1 1.8.9L17.5 11" />
          <svg:circle cx="7.5" cy="16.5" r="2.5" />
          <svg:circle cx="16.5" cy="16.5" r="2.5" />
          <svg:path d="M10 16.5c1.2-1 2.8-1 4 0" />
        }
      }
    </svg>
  `,
  styles: `
    :host {
      display: inline-flex;
      flex: none;
    }
  `,
  changeDetection: ChangeDetectionStrategy.OnPush,
  // Voor de kleur per icoon in een knop (src/styles/_icons.scss).
  host: { '[attr.data-icon]': 'name()' },
})
export class Icon {

  readonly name = input.required<IconName>();
  readonly size = input(16);
}
