---
name: check-eslint-git-client
description: |
  Draait ESLint in JavaScript- en TypeScript-projecten, analyseert de lintfouten en -waarschuwingen en helpt ze op te lossen.

  Gebruik deze skill als het project een ESLint-configuratie heeft (eslint.config.js/.mjs/.ts, .eslintrc* of eslintConfig in package.json) en de gebruiker vraagt om te linten, ESLint te draaien of lintfouten op te lossen; bij foutmeldingen met ESLint-regelnamen zoals no-unused-vars, @typescript-eslint/no-explicit-any of react-hooks/exhaustive-deps; bij een falende lintstap in CI; of bij een pre-commit-check die op ESLint faalt. Niet voor andere talen (zoals Python of PHP), puur Prettier-opmaak of een CI-fout die niet uit de lintstap komt.
when_to_use: fix eslint
allowed-tools: [Bash, Read, Edit]
effort: high
model: claude-sonnet-5
---

# Check Eslint

Deze skill bewaakt de codekwaliteit van het project door ESLint te draaien en de resultaten te analyseren.

## Werkwijze

1. **Controleer de ESLint-configuratie**
   - Zoek naar `.eslintrc*` of ESLint-configuratie in `package.json`/`eslint.config.js`.
   - Controleer of ESLint als dependency aanwezig is (`node_modules/.bin/eslint`) of via een script (`npm run lint`).

2. **Voer ESLint uit**
   - Gebruik bij voorkeur het bestaande lint-script, bijvoorbeeld:
```bash
npm run lint
```
   - Is er geen script, roep ESLint dan direct aan:
```bash
npx eslint . --ext .js,.jsx,.ts,.tsx
```
   - Voeg `--fix` toe wanneer de gebruiker automatisch herstelbare problemen wil laten oplossen:
```bash
npx eslint . --fix
```

3. **Analyseer de output**
   - Lees de foutmeldingen en waarschuwingen zorgvuldig.
   - Groepeer problemen per bestand en per type (errors vs. warnings).
   - Geef prioriteit aan errors boven warnings.

4. **Los problemen op**
   - Open de betreffende bestanden met Read.
   - Pas de code aan met Edit om de gerapporteerde problemen te verhelpen, zonder de functionaliteit te breken.
   - Draai ESLint opnieuw om te verifiëren dat de problemen zijn opgelost.

5. **Rapporteer**
   - Geef een korte, duidelijke samenvatting van:
     - hoeveel problemen er waren (errors/warnings),
     - wat er is opgelost,
     - wat er eventueel nog handmatige aandacht vereist (bijv. architecturale keuzes of onduidelijke regels).

## Aandachtspunten

- Wijzig geen ESLint-regels of configuratie zonder expliciete toestemming van de gebruiker.
- Voer geen `--fix` uit op bestanden die niet onder versiebeheer staan, tenzij de gebruiker dit vraagt.
- Als ESLint niet geïnstalleerd is, meld dit aan de gebruiker en stel voor het te installeren in plaats van dit zelf te doen zonder bevestiging.