import { Backend, PromptPreview } from '../wails/backend';

/**
 * Laat de gebruiker de preview van wat naar Claude gaat zien en doorstrepen. Geeft de id's van de doorgestreepte stukken
 * bij Send, `null` bij Cancel. De component die het venster kent (`showSent`) levert dit aan de store.
 */
export type SentGate = (preview: PromptPreview, setConfirm: (confirm: boolean) => Promise<void>) => Promise<string[] | null>;

/** Wat een AI-functie doet met en zonder preview. */
export interface GatedCall<T> {
  /** Bouwt de preview (de backend bewaart het object onder een id). */
  preview: () => Promise<PromptPreview>;
  /** Verstuurt de geziene preview, zonder de doorgestreepte stukken. */
  send: (id: string, excluded: string[]) => Promise<T>;
  /** De rechtstreekse route voor een repository zonder bevestiging vooraf. */
  direct: () => Promise<T>;
}

/**
 * Voert een AI-functie uit zoals de instelling van de repository vraagt (nice 72): vraagt de repository om bevestiging
 * (of is dat onbekend: de veilige kant), dan gaat het via de preview en `gate`; anders rechtstreeks. Geeft `null` als de
 * gebruiker annuleert, of als er geen `gate` is om te vragen terwijl dat moet (dan weigert de backend ook).
 */
export async function sendGated<T>(backend: Backend, root: string, gate: SentGate | undefined, call: GatedCall<T>): Promise<T | null> {

  if (!(await mustConfirm(backend, root))) {
    return call.direct();
  }

  if (gate === undefined) {
    // De backend weigert de rechtstreekse route met assistant_confirm_required en de gebruiker ziet waarom.
    return call.direct();
  }

  const preview = await call.preview();
  const excluded = await gate(preview, (confirm) => backend.setConfirmBeforeSending(root, confirm));

  if (excluded === null) {
    try {
      await backend.discardPreview(preview.prompt.id);
    } catch {
      // Een preview die blijft hangen verdwijnt vanzelf: de backend bewaart er maar een paar.
    }

    return null;
  }

  return call.send(preview.prompt.id, excluded);
}

async function mustConfirm(backend: Backend, root: string): Promise<boolean> {

  try {
    return await backend.confirmBeforeSending(root);
  } catch {
    return true;
  }
}
