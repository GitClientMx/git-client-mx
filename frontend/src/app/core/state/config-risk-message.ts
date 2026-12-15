import { RiskyConfig } from '../wails/backend';

/** Zo veel tekens van een waarde komen in de dialoog; een lange waarde kan de rest van de tekst wegduwen. */
const MAX_VALUE = 200;

/** De tekst van de bevestiging voordat de gebruiker de eigen instellingen van een repository vertrouwt. */
export function configRiskMessage(risks: readonly RiskyConfig[]): string {

  const list = risks
    .map((risk) => `${risk.key} = ${risk.value.length > MAX_VALUE ? `${risk.value.slice(0, MAX_VALUE)}…` : risk.value}`)
    .join('\n');

  return `This repository brings its own settings that make git start a program:\n\n${list}\n\n`
    + 'Trust them only if you know where this repository comes from. Until you do, the app does not fetch on its own, '
    + 'and it ignores the filters, aliases and signature programs in these settings.';
}
