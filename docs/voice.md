# Dicteren: bevindingen en verbeterplan

Stand van 30 november 2026, na de tweede meting. Dicteren zet gesproken tekst op de machine zelf om in getypte tekst met
whisper.cpp; de audio verlaat de computer niet. Dit document legt vast wat er staat, wat we gemeten
hebben, wat de volgende stappen zijn en hoe je zelf meet.

## Hoe het nu werkt

| Laag | Waar | Wat |
| --- | --- | --- |
| Opname | `frontend/src/app/core/voice/microphone.ts` | `getUserMedia` (mono, echo- en ruisonderdrukking), `MediaRecorder`, daarna `decodeAudioData` op 16 kHz; de microfoon gaat alvast open als de muis op de knop komt |
| Voorbewerking | `frontend/src/app/core/voice/wav.ts` | stiltecontrole op de piek (`SILENCE_PEAK = 0.01`), 16 bit mono WAV, base64 |
| Orkestratie | `frontend/src/app/core/state/dictation-store.ts` | één opname tegelijk, de eigenaar krijgt de tekst, taalkeuze |
| Knop | `frontend/src/app/shared/ui/dictate-button.ts` | microfoonknop en taalchip, op vier plekken |
| Service | `internal/services/voice.go` | foutcodes, status, installeren |
| Engine | `internal/voice/voice.go` | `whisper-cli` b5907 (CPU, Windows x64), model `ggml-small-q5_1`, vaste SHA-256 |

Per dictaat start de app `whisper-cli` met `-m <model> -f <wav> -l <taal> -nt -np -t <threads>
--prompt <beginprompt>`. De uitvoer gaat door `Clean`, dat markeringen als `[BLANK_AUDIO]` weghaalt.
De beginprompt hangt aan de taal (`voice.PromptFor`): bij `nl` Nederlandse zinnen met de Engelse
git-termen erin, anders de Engelse lijst. `Clean` verbetert ook een paar woorden die whisper steeds
verkeerd verstaat (`misheard`).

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
- **Microfoon alvast open** (`2eb522c1`). `Recording.warmUp` opent de microfoon bij `pointerenter` en
  `focus` op de knop en sluit hem na 8 s weer. `Recording.start` wacht bij een koude microfoon tot er
  echt geluid binnenkomt (`hasSignal`, hoogstens 800 ms). Dit loste het afgekapte begin op.
- **Termen in zinnen en een woordenlijst achteraf** (`b53e169a`, op `agent/voice2`).
  `VocabularyDutch` bevat nu ook bisect, refactor, squash, amend, revert, reflog, blame, changelog en
  tag in Nederlandse zinnen. `Clean` maakt van "beleem" "blame" en van "revioven" "reviewen" (alleen
  losse woorden; "stage" en "tag" staan er bewust niet in, dat zijn echte woorden).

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
- **De kandidaten winnen ongeveer 2,5 punt, maar dat was nog niet bewezen.** Het gaat om een paar
  woorden (bisect en refactor, eerst "piece-hect" en "reflectors"), en die staan zowel in de prompt als
  in de meetzinnen. A en B verschillen niet. De prompt is daarom pas na de tweede meting aangepast.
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

### Tweede meting, 30 november 2026 (na `2eb522c1`)

9 langere zinnen (8 tot 11 seconden) vol git-termen, Nederlands met Engelse woorden, opgenomen met de
microfoon die alvast opengaat.

**Het afgekapte begin is opgelost.**

| | Eerste set (oude code) | Tweede set |
| --- | --- | --- |
| Eerste 150 ms digitale stilte | 15 van 15 | 1 van 9 |
| Zinnen waarvan het eerste woord ontbreekt | 7 van 15 | 0 van 9 |

De ene opname met nog 150 ms nul is een koude start zonder hover; het eerste woord kwam daar toch
binnen.

| Variant | WER |
| --- | --- |
| `nl`, Nederlandse prompt (toen) | 22,0% |
| `nl`, Engelse prompt | 18,0% |
| `nl`, geen prompt | 26,3% |
| `auto`, Engelse prompt | 18,0% |
| `nl`, kandidaat A: rij vakwoorden | 20,6% |
| `nl`, kandidaat B: vakwoorden in zinnen | 18,0% |

Deze zinnen zijn langer en moeilijker, dus de cijfers zijn niet vergelijkbaar met de eerste set. Ruw
gepoold over beide sets (24 zinnen): toen ongeveer 20%, Engelse prompt 19%, A 18%, **B 17%**, geen
prompt 26%.

- **De oude Nederlandse prompt duwt Engelse zinsdelen naar het Nederlands** ("let the production crash
  in", "diff-dash-amend", "gitgevert"). B bevat Nederlands én de Engelse termen en herstelt `revert`
  (39% naar 13%) en `amend` (33% naar 24%). Daarom staat B nu in `VocabularyDutch`.
- **Blijft fout met elke prompt:** "git blame" wordt "git-beleem" (ook met `blame` in de prompt; nu
  opgevangen door `Clean`), "tag" wordt "deck", "reviewen" wordt "revioven" (ook opgevangen).
- **Het Nederlands van het `small`-model zelf:** "gewijzerd" voor gewijzigd, "samengewoegd", "kranten"
  voor klanten. Dat wijst op de modelgrootte als volgende grens.
- **Eerlijkheid:** de woorden van deze set waren dezelfde als de termen in kandidaat A en B (ik stelde
  ze zelf voor). Deze set is dus niet echt ongezien voor de prompt. Het bewijst dat termen in de prompt
  helpen voor die termen, niet dat andere vakwoorden ook beter gaan.

## Verbeterpunten

Op verwachte winst per moeite, aangepast aan wat we gemeten hebben.

1. **Het afgekapte begin herstellen: gedaan (`2eb522c1`).** De microfoon gaat alvast open. Wat nog
   kan: een `AudioWorklet` in plaats van `MediaRecorder` (zie punt 4) en de restanten van een koude
   start. Een open microfoon laat in Windows een microfoonindicator zien; hij sluit na 8 s.
2. **Vakwoorden in de prompt: gedaan (`b53e169a`).** Termen uit de open repository (branchnamen,
   bestandsnamen, agentnamen, binnen ongeveer 224 tokens) komen nog. De prompt is nu ongeveer 120
   tokens.
3. **Nabewerking in Go** (`Clean`), deels gedaan: `misheard` heeft "beleem" en "revioven". Nog te doen:
   meer woorden (zodra een meting ze laat zien, bijvoorbeeld "gemurkt" voor "gemerged"), een filter
   voor standaard-hallucinaties ("Ondertitels ingediend door de Amara.org gemeenschap", "Thanks for
   watching") en eventueel gesproken leestekens. Een woordenlijst moet voorzichtig zijn: "stage" en
   "tag" zijn ook echte woorden.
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

1. De opnamekant, de prompt met termen in zinnen en een eerste woordenlijst: gedaan.
2. **Een groter model meten** met de meetrun (punt 6), omdat het Nederlands van `small` de grens lijkt.
   Dat is een download van ongeveer 550 MB en een afweging tussen kwaliteit en snelheid.
3. Een derde set met woorden die niet in de prompt staan, om te zien of de termen ook andere vakwoorden
   helpen.
4. Daarna `whisper-server` en de decodeervlaggen (punt 5 en 7), alleen als de meting zegt dat het loont.

## Nog te bewijzen

- Of de termen in de prompt ook andere vakwoorden helpen, of alleen de woorden die erin staan (een
  derde set met ongeziene woorden).
- Hoeveel een groter model wint, en wat het kost aan wachttijd per dictaat.
- Waar de 150 ms stilte bij een koude start vandaan komt: de microfoon, de ruisonderdrukking of
  `MediaRecorder`. Met de alvast geopende microfoon is het geen probleem meer.
- Of de taalchip in de smalle terminalbalk goed past.
