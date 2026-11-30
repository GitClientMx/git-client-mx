# Dicteren: bevindingen en verbeterplan

Stand van 30 november 2026. Dicteren zet gesproken tekst op de machine zelf om in getypte tekst met
whisper.cpp; de audio verlaat de computer niet. Dit document legt vast wat er staat, wat we gemeten
hebben, wat de volgende stappen zijn en hoe je zelf meet.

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
De beginprompt hangt aan de taal (`voice.PromptFor`): bij `nl` een Nederlandse zin met de Engelse
git-termen erin, anders de Engelse lijst.

## Wat er gedaan is

- **Taalkeuze** (`c23db609`). `DictationStore` heeft `language` (`nl`, `en` of `auto`), standaard
  `nl`, bewaard in `localStorage` onder `dictation-language`. Een chip naast de microfoon wisselt. De
  taal wordt gelezen op het moment van stoppen.
- **Nederlandse prompt** (`c23db609`). `voice.PromptFor(language)` geeft `VocabularyDutch` bij `nl`.
  De Wails-binding `Transcribe(wav, language)` is gelijk gebleven.
- **Meetset** (`160683d9`). `WordErrorRate`, `Engine.Prompt` (overschrijft de prompt),
  `GIT_CLIENT_MX_VOICE_KEEP` (bewaart opnames) en `TestEvaluateRecognition` (de meetrun).
- **Eerlijker WER** (`d3964b78`). Een koppelteken scheidt woorden en een versienummer is één woord.
  `VOICE_EVAL_ONLY` en twee kandidaat-prompts in de meetrun.

## Zelf meten

1. **Opnames verzamelen.** Zet `GIT_CLIENT_MX_VOICE_KEEP` op een map in het terminalvenster waarin je
   de app start, en start de app daar opnieuw. Een variabele die je later zet, bereikt een draaiende
   app niet. Zonder de variabele bewaart de app niets. Dicteer de zinnen; elk dictaat geeft een
   `.wav` en een `.txt` met dezelfde tijdstempel.
2. **Verbeter elke `.txt`** naar wat je werkelijk zei. Dat is de referentie.
3. **Draai de meetrun**, zonder de app:

   ```powershell
   $env:VOICE_EVAL_SAMPLES = "C:\voice-samples"
   go test ./internal/voice -run TestEvaluateRecognition -v -timeout 12m
   ```

   Optioneel: `VOICE_EVAL_ONLY=candidate` beperkt de run tot varianten met die tekst in hun naam, en
   `VOICE_EVAL_ENGINE` wijst naar een andere map met whisper-cli en het model. Zonder
   `VOICE_EVAL_SAMPLES` slaat de test zichzelf over. De varianten staan in `evalVariants` in
   `internal/voice/eval_test.go`; voeg er een toe om iets nieuws te meten.

## Metingen

### Eerste meting, 30 november 2026

15 eigen Nederlandse zinnen over git (4 tot 8 seconden), gedicteerd in de echte app. WER met de
eerlijke meetlat (koppeltekens en versienummers tellen niet als fout):

| Variant | WER | Tijd (15 zinnen) |
| --- | --- | --- |
| `nl`, Nederlandse prompt (nu) | 19,2% | 38 s |
| `nl`, Engelse prompt | 20,3% | 36 s |
| `nl`, geen prompt | 26,2% | 34 s |
| `auto`, Engelse prompt (zoals het was) | 20,3% | 62 s |
| `nl`, kandidaat A: rij vakwoorden erbij | 16,8% | 40 s |
| `nl`, kandidaat B: vakwoorden in zinnen | 16,3% | 42 s |

Wat dit zegt, en wat niet:

- **Een prompt helpt:** 26,2% zonder tegenover 19,2% met de Nederlandse.
- **Nederlandse tegenover Engelse prompt** is bij 15 zinnen niet te onderscheiden (1,1 punt, ongeveer
  één woord).
- **Een vaste taal levert vooral snelheid op**: ongeveer 40% sneller dan `auto`, zo'n 1,6 seconde per
  dictaat. Op heldere Nederlandse spraak was `auto` niet slechter in WER; de vaste taal voorkomt vooral
  dat een korte opname als Duits of Afrikaans wordt gelezen.
- **De kandidaten winnen ongeveer 2,5 punt, maar dat is niet bewezen.** Het gaat om een paar woorden
  (bisect en refactor, eerst "piece-hect" en "reflectors"), en die staan zowel in de prompt als in de
  meetzinnen. A en B verschillen niet. De prompt in de app is daarom niet aangepast; eerst een tweede
  set met zinnen en woorden die niet in de prompt staan.
- **Niet met een prompt op te lossen:** "stash" blijft "stage", "gemerged" wordt "gemurkt" of "gemeerd".

### Het eerste woord ontbreekt

Dit is de grootste bevinding en een opnameprobleem, geen whisper-probleem.

- In alle 15 opnames zijn de eerste 150 ms digitale stilte (piek 0,000).
- Wie meteen na de klik begint te praten, mist het begin: bij 7 van de 15 zinnen is het begin fout.
  "Haal de laatste wijzigingen…" werd "Laatste wijzigingen…", "Zoek de commit…" werd "'mit'…", "Schrijf
  een titel…" werd "De titel…". Het zijn de opnames waar het signaal op 150 tot 300 ms al hard is.
- 500 ms stilte vooraan plakken helpt niet (WER 19,3% in plaats van 20,4%, met de eerste meetlat). Het
  woord zit dus niet in de opname.
- Het zijn juist de werkwoorden die de opdracht dragen ("Zet", "Haal", "Zoek"). Een groter model had
  hier niets aan gehad.

## Verbeterpunten

Op verwachte winst per moeite, aangepast aan wat we gemeten hebben.

1. **Het afgekapte begin herstellen (opnamekant).** Waarschijnlijk de grootste winst. Opties: de
   microfoon alvast openen als de muis op de knop komt, een `AudioWorklet` die ruwe PCM opvangt in
   plaats van `MediaRecorder`, `noiseSuppression` en `autoGainControl` aan of uit testen (de
   opstartvertraging kan van de ruisonderdrukking komen), en pas "opnemen" tonen als er echt audio
   binnenkomt. Dit vraagt een proef in de echte app. Een open microfoon laat in Windows een
   microfoonindicator zien; houd hem alleen open zolang het nodig is.
2. **Vakwoorden in de prompt.** Kandidaat B (zinnen) of A (rij). Eerst bevestigen met een tweede set
   zinnen, daarna `VocabularyDutch` aanpassen. Termen uit de open repository (branchnamen,
   bestandsnamen, agentnamen, binnen ongeveer 224 tokens) komen daarna.
3. **Nabewerking in Go** (`Clean`). Een woordenlijst met bekende verhoren ("stage" wordt "stash" waar
   dat past, "gemurkt" wordt "gemerged"), een filter voor standaard-hallucinaties ("Ondertitels
   ingediend door de Amara.org gemeenschap", "Thanks for watching") en eventueel gesproken leestekens.
   Een woordenlijst moet voorzichtig zijn: "stage" is ook een echt git-woord.
4. **Opname zonder Opus-omweg.** `MediaRecorder` comprimeert naar Opus en `decodeAudioData`
   decodeert het weer. Een `AudioWorklet` lost dit samen met punt 1 op. Daarmee kan ook: normaliseren
   (piek naar ongeveer 0,9), stilte aan het eind weghalen en een stiltecheck op RMS in plaats van op de
   piek (nu laat een klikje of kuch de check door).
5. **Decodeervlaggen.** `-bs 5` (beam search, iets nauwkeuriger en trager), `-nth` en `-sns` (tegen
   verzonnen tekst op stilte), eventueel `--vad` met het Silero-model (extra download met eigen
   SHA-256; onzeker of b5907 het heeft). De vlaggen komen uit kennis van de tool; loop ze eerst na met
   `whisper-cli --help` van b5907.
6. **Groter model.** `large-v3-turbo` (gequantiseerd, ongeveer 550 MB) of `medium-q5_0`. Beter in
   Nederlands, maar op een CPU trager. Alleen kiezen na meting met de meetrun.
7. **`whisper-server` in plaats van `whisper-cli`.** Elk dictaat laadt het model van 190 MB opnieuw.
   De server houdt het in het geheugen en maakt een groter model haalbaarder. Eerst meten hoeveel van
   de wachttijd het laden is.

### Voorgestelde volgorde

1. De opnamekant (punt 1), samen in de echte app. Dit is de grootste winst.
2. Tweede set zinnen met woorden buiten de prompt, daarmee de prompt bevestigen (punt 2).
3. Nabewerking (punt 3).
4. Daarna pas de dingen die snelheid of een groter model kosten (punt 5 tot 7), en alleen als de
   meting zegt dat het loont.

## Nog te bewijzen

- Of kandidaat B ook wint op woorden die niet in de prompt staan (tweede set zinnen).
- Waar de 150 ms stilte aan het begin vandaan komt: de microfoon, de ruisonderdrukking of
  `MediaRecorder`.
- Of de taalchip in de smalle terminalbalk goed past.
