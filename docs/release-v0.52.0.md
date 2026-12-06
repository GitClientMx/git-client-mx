# Releasevoorstel v0.52.0

Opgesteld op 6 december 2026. Er is niets getagd, gepusht of gepubliceerd.

- Versie: **v0.52.0** (minor: nieuwe functies G1 t/m G16, o.a. squash merge, stash van hunks, LFS, subtree, archief/bundle)
- Vorige tag: v0.51.0 (`bebc7e5d`), 64 commits geleden
- Te taggen commit: `85caf255298e7ebea1fc7315686ae4894d041077` (`main`)
- CI op die commit (origin, commit-status-API): **groen**, 4 van 4 geslaagd (run 320).
- Codeberg: geen status voor deze commit, want hij staat er nog niet.

## Nakijken

- De drie regels zonder uitleg hebben er nu een: `internal/releasenotes` kapt een te lange eerste alinea af op
  hele zinnen (maximaal 300 tekens) in plaats van haar weg te laten. Een paar regels zijn nog intern
  ("queue-proef beoordeeld", "bindings na G16 bijgewerkt").
- De notes worden openbaar.
- Het pushen van de tag naar `origin` start `release.yml`, en die publiceert vanzelf.

## Commando's

```sh
git tag -a v0.52.0 85caf255298e7ebea1fc7315686ae4894d041077 -m "Versie 0.52.0"
git push origin main
git push origin v0.52.0
git push codeberg main
git push codeberg v0.52.0
```

## Release-notes (gegenereerd, `go run ./cmd/release-notes -previous v0.51.0 -ref main`)

Zie de uitvoer van de tool; de merges van `agent/git-features` (G1-G16), `agent/compare` (handleiding) en kleine
reparaties zitten erin.
