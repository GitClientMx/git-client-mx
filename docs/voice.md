# Dicteren: bevindingen en verbeterplan

Stand van 29 november 2026. Dicteren zet gesproken tekst op de machine zelf om in getypte tekst met
whisper.cpp; de audio verlaat de computer niet. Dit document legt vast wat er staat, wat we
verbeteren kunnen om betere resultaten te krijgen, en wat al gedaan is.

## Hoe het nu werkt

| Laag | Waar | Wat |
| --- | --- | --- |
| Opname | `frontend/src/app/core/voice/microphone.ts` | `getUserMedia` (mono, echo- en ruisonderdrukking), `MediaRecorder`, daarna `decodeAudioData` op 16 kHz |
| Voorbewerking | `frontend/src/app/core/voice/wav.ts` | stiltecontrole op de piek (`SILENCE_PEAK = 0.01`), 16 bit mono WAV, base64 |
| Orkestratie | `frontend/src/app/core/state/dictation-store.ts` | één opname tegelijk, de eigenaar krijgt de tekst, taalkeuze |
| Knop | `frontend/src/app/shared/ui/dictate-button.ts` | microfoonknop en taalchip, op vier plekken |
| Service | `internal/services/voice.go` | foutcodes, status, installeren |
| Engine | `internal/voice/voice.go` | `whisper-cli` b5907 (CPU, Windows x64), model `ggml-small-q5_1`, vaste SHA-256 |

Per dictaat start de app `whisper-cli` met `-m <model> -f <wav> -l <taal> -nt -np -t <threads>
--prompt <beginprompt>`. De uitvoer gaat door `Clean`, dat markeringen als `[BLANK_AUDIO]` weghaalt.

## Bevindingen

Dit onderzoek las alleen de code; er is niets gemeten. De whisper-vlaggen komen uit kennis van de
tool en moeten eerst met `whisper-cli --help` van b5907 worden nagelopen.

De kwaliteit hangt aan drie lagen: de **opname** (wat er in de WAV komt), het **model en de
decodering** (whisper zelf) en de **nabewerking** (wat er met de tekst gebeurt). Tot nu toe was
alleen de middelste laag aangepast, met het beginprompt `Vocabulary`.

### Verbeterpunten, op verwachte winst per moeite

1. **Taal vastzetten.** Voorheen stuurde de store vast `auto`. Taaldetectie op een opname van twee
   seconden kiest regelmatig Duits, Afrikaans of Engels, en dan komt er onzin uit. Waarschijnlijk de
   grootste winst. **Gedaan**, zie hieronder.
2. **Prompt per taal en per repo.** De prompt was Engels. Een Nederlandse zin met de Engelse
   git-termen erin leert whisper dat die termen Engels blijven. **Gedeeltelijk gedaan**: de
   Nederlandse prompt staat erin; termen uit de open repository (branchnamen, bestandsnamen,
   agentnamen, binnen ongeveer 224 tokens) nog niet.
3. **Opname zonder Opus-omweg.** `MediaRecorder` comprimeert naar Opus en `decodeAudioData`
   decodeert het weer: dat is lossy. Vervang door een `AudioWorklet` die ruwe PCM opvangt. Daarmee
   kan ook: normaliseren (piek naar ongeveer 0,9), stilte voor en achter de opname weghalen, een
   stiltecheck op RMS in plaats van op de piek (nu laat een klikje of kuch de check door), en
   `noiseSuppression` aan of uit vergelijken (het kan zachte medeklinkers wegsnijden).
4. **Decodeervlaggen.** `-bs 5` (beam search, iets nauwkeuriger en trager), `-nth` en `-sns`
   (tegen verzonnen tekst op stilte), eventueel `--vad` met het Silero-model (extra download met
   eigen SHA-256; onzeker of b5907 het heeft).
5. **Groter model.** `large-v3-turbo` (gequantiseerd, ongeveer 550 MB) is merkbaar beter in
   Nederlands dan `small`, maar op een CPU een stuk trager omdat de encoder groot blijft;
   `medium-q5_0` is een tussenstap. Alleen kiezen na meting.
6. **`whisper-server` in plaats van `whisper-cli`.** Elk dictaat laadt het model van 190 MB opnieuw.
   De server houdt het in het geheugen en maakt een groter model haalbaarder. Eerst meten hoeveel
   van de wachttijd het laden is.
7. **Nabewerking in Go.** `Clean` haalt alleen annotaties weg. Een woordenlijst met bekende
   verhoren ("get status" naar "git status"), een filter voor standaard-hallucinaties
   ("Ondertitels ingediend door de Amara.org gemeenschap", "Thanks for watching") en eventueel
   gesproken leestekens zijn goedkoop.
8. **Meetinstrument.** Een map `testdata/dictation/` met 10 tot 20 eigen opnames en de verwachte
   tekst, plus een test of script dat WER (woordfoutpercentage) en tijd per instelling uitrekent. De
   `Runner`-injectie in `voice.go` laat dit al toe. Zonder meetset is elke wijziging een gok.

### Voorgestelde volgorde

1. Taalkeuze en Nederlandse prompt (punt 1 en 2). **Klaar.**
2. Meetset (punt 8).
3. Daarmee de punten 3, 4 en 5 testen: RMS-stiltecheck en normaliseren, decodeervlaggen, model.
4. Pas daarna `whisper-server` (punt 6), als het laden echt de bottleneck blijkt.
5. Nabewerking (punt 7) en repo-termen in de prompt (rest van punt 2) kunnen los hiervan.

## Wat er gedaan is

Commit `c23db609` op `agent/voice2` (gemeld als klaar voor de merge queue):

- **Taalkeuze.** `DictationStore` heeft `language` (`nl`, `en` of `auto`), standaard `nl`, bewaard in
  `localStorage` onder `dictation-language`. Een onbekende bewaarde waarde valt terug op `nl`. De
  taal wordt gelezen op het moment van stoppen, dus wie hem tijdens het opnemen wisselt, bedoelt de
  opname die loopt.
- **Taalchip.** Naast de microfoon in `DictateButton` staat een knop met `NL`, `EN` of `AUTO` die bij
  elke klik naar de volgende taal gaat; tijdens opnemen, transcriberen en installeren is hij uit.
- **Nederlandse prompt.** `voice.PromptFor(language)` geeft `VocabularyDutch` bij `nl` en anders de
  Engelse `Vocabulary`. De Wails-binding `Transcribe(wav, language)` is gelijk gebleven. Een test
  controleert dat elke term uit de Engelse lijst ook in de Nederlandse prompt staat.

Gecontroleerd: de Go-tests van `internal/voice` in WSL, `golangci-lint` (0 issues), de 13 tests van
`dictation-store.spec.ts` en ESLint. Niet gedaan: `ng build` en een proef in de echte app.

## Nog te bewijzen

- Of de Nederlandse prompt en het vaste `nl` de herkenning echt verbeteren. Dat is pas te zeggen met
  de meetset uit punt 8, of door in de app te proberen.
- Of de chip in de smalle terminalbalk goed past.
