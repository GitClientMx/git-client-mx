import { SecretFinding } from '../../core/wails/backend';

/** De plek van een vondst in woorden: het bestand, met de regel als die er is, en de commit als hij daar alleen nog staat. */
export function secretPlace(finding: SecretFinding): string {

  const place = finding.line > 0 ? `${finding.path}:${finding.line}` : finding.path;

  return finding.commit ? `${place} in commit ${finding.commit.slice(0, 8)}, removed later` : place;
}

/** Zet een tekst tussen enkele aanhalingstekens voor een shell; een aanhalingsteken erin wordt '\'' . */
export function shellQuote(text: string): string {

  return `'${text.replaceAll('\'', '\'\\\'\'')}'`;
}

/**
 * Het commando dat het bestand met het geheim uit de hele historie haalt. De app voert het niet uit: de gebruiker
 * kopieert het. Het bevat het pad, nooit de waarde van het geheim.
 */
export function removeFileCommand(path: string): string {

  return `git filter-repo --invert-paths --path ${shellQuote(path)}`;
}

/**
 * Het commando dat alleen de waarde vervangt, voor een geheim in een bestand dat blijft. De waarde zet de gebruiker
 * zelf in het bestand `replacements.txt` (één regel: `de-waarde==>REMOVED`); de app kent hem daarvoor niet uit de
 * backend en zet hem dus ook niet in deze tekst.
 */
export const REPLACE_TEXT_COMMAND = 'git filter-repo --replace-text replacements.txt';

/** Hoe de gebruiker git filter-repo krijgt: het staat niet standaard bij git. */
export const INSTALL_FILTER_REPO = 'python -m pip install git-filter-repo';
