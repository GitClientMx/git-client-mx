import { IconName } from '../ui/icon';

/** De soorten dossier (docs/ONTWERP-DOSSIERS.md, De soorten dossier). */
export type DossierKind = 'review' | 'work' | 'conflict' | 'question' | 'restore';

/** De kleur van een dossier of een melding: de kleuren van de app. */
export type DossierTone = 'accent' | 'success' | 'warning' | 'danger' | 'muted';

/** Hoe een soort eruitziet: het icoon in het gekleurde vlak, en de kleur van dat vlak. */
export interface KindLook {
  icon: IconName;
  tone: DossierTone;
  /** De naam van de soort, voor schermlezers en tooltips. */
  label: string;
}

/** Per soort het icoon en de toon; de toon kleurt alleen het icoonvlak. */
export const KIND_LOOK: Record<DossierKind, KindLook> = {
  review: { icon: 'eye', tone: 'success', label: 'Review' },
  work: { icon: 'commit', tone: 'accent', label: 'Your work' },
  conflict: { icon: 'merge', tone: 'danger', label: 'Conflict' },
  question: { icon: 'message', tone: 'warning', label: 'Question' },
  restore: { icon: 'undo', tone: 'muted', label: 'Get it back' },
};
