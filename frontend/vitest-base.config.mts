import { defineConfig } from 'vitest/config';

// De Angular-builder (`ng test`) laadt dit bestand door `runnerConfig` in angular.json.
//
// Vitest start standaard een worker per beschikbare kern. De merge queue draait de suite in een WSL-VM met 4 vCPU's die zijn kernen deelt
// met Windows en de app; daar liepen 4 workers (jsdom) af en toe over de timeouts van 5 en 10 s heen, telkens in een andere spec die
// alleen gedraaid 0,1 s duurt. Drie workers laten één kern vrij. Meer is geen winst: de suite is CPU-gebonden, en een trage run is
// goedkoper dan een willekeurig falende.
export default defineConfig({
  test: {
    maxWorkers: 3,
  },
});
