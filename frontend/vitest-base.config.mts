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
// 1 december 2026: .wslconfig staat op memory=4GB (de metingen hierboven gingen uit van 6 GB) en met 2 workers stierf er in de queue een worker
// ("Worker exited unexpectedly", diff-panel.spec; de run daarvoor gaf een timeout van 5 s op dezelfde spec, die los 0,4 s duurt). Daarom 1 worker
// tot de VM weer 6 GB heeft; zet het dan terug op 2 en meet opnieuw.
export default defineConfig({
  test: {
    maxWorkers: 1,
  },
});
