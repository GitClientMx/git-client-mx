// Vergelijkt de uitvoer van `go test -bench` (scripts/bench.sh) met scripts/bench-baseline.json en faalt bij een
// duidelijke verslechtering: een benchmark die meer dan `factor` keer zo traag is als de basislijn.
//
// Gebruik:  node scripts/bench-check.mjs bin/bench.txt            vergelijken
//           node scripts/bench-check.mjs bin/bench.txt --update   de basislijn vervangen door deze run
//
// De drempel is ruim (standaard 3x): de runner en de ontwikkelmachine zijn verschillend en de runs zijn kort. Het
// gaat om een duidelijke verslechtering (een O(n) die O(n²) werd), niet om een paar procent. Daarom draait
// bench.sh elke benchmark een paar keer (-count) en telt hier alleen de snelste run mee: een losstaande piek
// (de gedeelde thuisserver die even druk is) telt niet mee, een echte regressie is bij élke run traag.
import { readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';

const baselinePath = fileURLToPath(new URL('./bench-baseline.json', import.meta.url));
const [, , input, flag] = process.argv;
if (!input) {
  console.error('gebruik: node scripts/bench-check.mjs <bench.txt> [--update]');
  process.exit(2);
}

// Een regel: BenchmarkLog/pagina-eerste-8   3   12345 ns/op   ...
// Met -count staat elke benchmark er vaker in: de snelste (laagste) run telt.
const results = {};
for (const line of readFileSync(input, 'utf8').split(/\r?\n/)) {
  const match = /^(Benchmark\S+?)(?:-\d+)?\s+\d+\s+([\d.]+) ns\/op/.exec(line);
  if (match) {
    const ns = Math.round(Number(match[2]));
    if (results[match[1]] === undefined || ns < results[match[1]]) {
      results[match[1]] = ns;
    }
  }
}
if (Object.keys(results).length === 0) {
  console.error('geen benchmarkresultaten gevonden in', input);
  process.exit(2);
}

if (flag === '--update') {
  const baseline = { factor: 3, commits: Number(process.env.GITMX_BENCH_COMMITS) || 100000, nsPerOp: results };
  writeFileSync(baselinePath, JSON.stringify(baseline, null, 2) + '\n');
  console.log('basislijn bijgewerkt:', baselinePath);
  process.exit(0);
}

const baseline = JSON.parse(readFileSync(baselinePath, 'utf8'));
const commits = Number(process.env.GITMX_BENCH_COMMITS) || 100000;
if (commits !== baseline.commits) {
  console.log(`basislijn is voor ${baseline.commits} commits, deze run voor ${commits}: niet vergeleken`);
  process.exit(0);
}

let failed = false;
for (const [name, base] of Object.entries(baseline.nsPerOp)) {
  const now = results[name];
  if (now === undefined) {
    console.error(`FAIL  ${name}: niet gemeten`);
    failed = true;
    continue;
  }
  const ratio = now / base;
  const verdict = ratio > baseline.factor ? 'FAIL' : 'ok  ';
  failed ||= ratio > baseline.factor;
  console.log(`${verdict}  ${name}: ${(now / 1e6).toFixed(1)} ms (basislijn ${(base / 1e6).toFixed(1)} ms, ${ratio.toFixed(2)}x)`);
}
process.exit(failed ? 1 : 0);
