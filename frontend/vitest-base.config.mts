import { defineConfig } from 'vitest/config';

// De Angular-builder (`ng test`) laadt dit bestand door `runnerConfig` in angular.json.
//
// Vitest start standaard een worker per beschikbare kern; hier twee. De merge queue draait de suite in een WSL-VM met 6 GB geheugen, en
// elke worker (jsdom) kost er tot ongeveer 1,9 GB. Gemeten op 28 nov. 2026, dezelfde commit, in die VM, zonder iets anders erop:
//
//                          3 workers         2 workers
//   uitslag                2 specs time-out  1782 van 1782 geslaagd
//   laagste MemAvailable   156 MB            522 MB
//   naar swap geschreven   471 MB            0 MB
//   geheugen gestald       4,7 s             0,5 s
//   duur                   107 s             120 s
//
// Met meer workers loopt de VM vol, gaat hij swappen, en duurt een `beforeEach` die alleen gedraaid 0,1 s kost opeens 10 s: de willekeurige
// timeouts in steeds een andere spec. Meer processors voor de VM helpt daar niet tegen; meer geheugen wel (`memory` in .wslconfig). Wie dat
// verhoogt, kan dit getal weer omhoog zetten, en moet het meten zoals hierboven.
//
// Op de thuisserver (de containers van scripts/queue-remote.sh en de CI) is er meer ruimte: daar zet VITEST_MAX_WORKERS het aantal. Zonder die
// variabele, of met iets anders dan een positief geheel getal, blijft het twee: de laptop verandert niet.
const DEFAULT_MAX_WORKERS = 2;

function maxWorkers(): number {
  const value = Number(process.env['VITEST_MAX_WORKERS']);

  return Number.isInteger(value) && value > 0 ? value : DEFAULT_MAX_WORKERS;
}

export default defineConfig({
  test: {
    maxWorkers: maxWorkers(),
  },
});
