# Een ondertekende release maken

Stap voor stap, van het insteken van de kaartlezer tot de release op Forgejo, Codeberg en GitHub. De achtergrond (waarom het zo is opgezet, welke bestanden wat doen) staat in [ONTWIKKELEN.md](ONTWIKKELEN.md#releases-en-updates).

In het kort: de laptop bouwt de installers en ondertekent ze met het certificaat op de kaart van Certum, en zet ze bij de release op de eigen Forgejo. De releasejob op knorretje controleert de handtekeningen, zet er `SHA256SUMS` met de update-handtekening bij en publiceert op alle drie de servers. De sleutel van het certificaat komt nooit van de kaart af, en de update-sleutel komt nooit van de server af.

```mermaid
flowchart TD
  A[Kaartlezer in de USB-poort] --> B[Certificaat in de Windows-opslag]
  B --> C["git tag -a vX.Y.Z"]
  C --> D["build/release/windows.sh vX.Y.Z"]
  D --> E[Bouwen uit de tag]
  E --> F[Ondertekenen: jij typt de pincode]
  F --> G[Controleren: signtool verify en signedby]
  G --> H[Tag naar origin]
  H --> I[Installers bij de release op Forgejo]
  H -. start .-> J[Releasejob op knorretje]
  I --> J
  J --> K[Controleren: osslsigncode en signedby]
  K --> L[SHA256SUMS en update-handtekening]
  L --> M[Release op Forgejo, Codeberg en GitHub]
```

## Wat je nodig hebt

Eenmalig klaar te zetten:

- **De kaart en de lezer.** Een kaart van Certum in een ACS ACR40T, de lezer in de vorm van een USB-stick. Op de kaart staat het certificaat *Open Source Developer Martijn Schimmel*, uitgegeven door *Certum Code Signing 2021 CA*, geldig tot 9 december 2027.
- **De software van Certum**: proCertum CardManager (4.18.0 bij het inrichten). Daarmee kent Windows de kaart, en daarin beheer je de pincode en de PUK.
- **Gereedschap op de laptop**: Git for Windows (Git Bash), de Windows SDK (voor `signtool.exe`), NSIS (`makensis`), Go, Node en `wails3`. Het script zoekt ze zelf en zegt welke ontbreekt.
- **Een token van de eigen Forgejo** met schrijfrechten op de repository. Maak het in Forgejo onder **Instellingen → Applicaties → Nieuw token genereren**, met **repository** op lezen en schrijven (`write:repository`). Bewaar het in je wachtwoordkluis, niet in de repository.
- **De openbare update-sleutel** (`UPDATE_PUBLIC_KEY`). Die staat in Forgejo bij de repository onder **Instellingen → Actions → Variabelen**. Hij is openbaar; zonder deze sleutel zoekt de gebouwde app niet naar updates.
- **Internet**: `time.certum.pl` voor het tijdstempel, `codeberg.org` voor de controle van de update-sleutel en `forgejo.thuisserver.local` voor de upload.

## Stap 1: de kaartlezer insteken

1. Steek de lezer in een USB-poort, met de kaart erin.
2. Windows start de smartcarddiensten (`SCardSvr` en `CertPropSvc`). Die zetten het certificaat in je persoonlijke certificaatopslag (`Cert:\CurrentUser\My`), met een verwijzing naar de sleutel op de kaart. De sleutel zelf blijft op de kaart.
3. Draait proCertum CardManager niet, start hem dan. Hij laat zien of de kaart gelezen wordt.

Controleer in PowerShell of Windows het certificaat met sleutel ziet:

```powershell
Get-Item Cert:\CurrentUser\My\bd3c92efea320457f1d0b378354eb2a2b38eb918 | Format-List Subject, NotAfter, HasPrivateKey
```

Goed is: een `Subject` met `CN=Open Source Developer Martijn Schimmel`, `NotAfter` in de toekomst en `HasPrivateKey : True`. Geeft het commando niets, dan ziet Windows de kaart niet: steek de lezer opnieuw in en kijk in proCertum CardManager.

## Stap 2: nagaan of `main` klaar is

1. Alles wat in de release moet, staat in `main` en is naar origin gepusht.
2. De CI op die commit is groen. De releasejob draait de tests niet opnieuw.
3. Lees de release-notes vooraf. Ze komen uit de merge-berichten, en gaan ongewijzigd naar de drie servers:

   ```powershell
   go run ./cmd/release-notes -previous v0.55.0 -ref main
   ```

   Staat er iets in dat niet openbaar hoort, haal het dan na de release met de hand uit de notes. De workflow overschrijft bestaande notes niet.

## Stap 3: de tag maken

```powershell
git tag -a v0.56.0 -m "Versie 0.56.0"
```

Het moet een annotated tag zijn (`-a`); het script weigert een kale tag. Pushen hoeft niet: dat doet het script vlak voor het uploaden. Eerder pushen mag ook, want de releasejob wacht tot 45 minuten op de installers.

## Stap 4: token en sleutel klaarzetten

In PowerShell, in `C:\projects\git-client-mx`. `Read-Host` houdt het token uit je PowerShell-geschiedenis:

```powershell
$env:FORGEJO_TOKEN = Read-Host "Forgejo-token"
```

```powershell
$env:UPDATE_PUBLIC_KEY = Read-Host "UPDATE_PUBLIC_KEY"
```

## Stap 5: het script starten

```powershell
& "C:\Program Files\Git\bin\bash.exe" build/release/windows.sh v0.56.0
```

Gebruik de bash van Git met het volle pad. Een kale `bash` start in PowerShell de bash van WSL, en daar zijn geen signtool en geen kaart; het script stopt dan meteen. In Git Bash zelf kan het korter: `build/release/windows.sh v0.56.0`, of `wails3 task release:windows -- v0.56.0`.

Wat het script doet, in deze volgorde:

1. **Gereedschap en certificaat zoeken.** Het zoekt `signtool`, `makensis`, Go, Node en `wails3`, en kiest het eerste certificaat uit [build/release/signing-certificate.txt](../build/release/signing-certificate.txt) dat met sleutel in de Windows-opslag staat en nog geldig is. Je ziet `Certificaat: bd3c92ef…`.
2. **Controles voor een release.** Het token en de sleutel moeten er zijn, en de tag moet annotated zijn. Daarna haalt het `SHA256SUMS` en `SHA256SUMS.sig` van de nieuwste release op Codeberg en controleert die met `UPDATE_PUBLIC_KEY`. Klopt de sleutel niet, dan zou de nieuwe versie in de app nooit als update verschijnen; het script stopt dan. Je ziet `UPDATE_PUBLIC_KEY klopt met de nieuwste release op Codeberg.`
3. **De bron.** `git archive` van de tag naar een tijdelijke map. Zo komt in de release precies wat getagd is, niet wat er toevallig in je werkmap staat.
4. **Bouwen.** De frontend (`npm ci`, `ng build`), de Windows-resources met de versie uit de tag, en de exe's voor amd64 en arm64. Daarin gaan de versie, Codeberg als updatebron en de update-sleutel. `check-pe.sh` controleert de architectuur van elke exe.
5. **De exe's ondertekenen.** Eén aanroep van `signtool` via [build/windows/sign.cmd](../build/windows/sign.cmd), voor beide exe's: SHA-256, met een tijdstempel van Certum. Hier komt de eerste vraag om de pincode (zie stap 6).
6. **De installers bouwen.** NSIS bouwt per architectuur een installer en ondertekent zelf eerst de uninstaller en dan de installer, met hetzelfde `sign.cmd`. Mislukt een handtekening, dan faalt de build. Er komt dus nooit een installer met een niet-ondertekende uninstaller uit.
7. **Controleren.** `signtool verify` per bestand (de handtekening klopt volgens Windows en komt van dit certificaat), en `build/release/signedby`, dezelfde controle als de CI straks doet. Je ziet per bestand `ondertekend door CN=Open Source Developer Martijn Schimmel, …, met tijdstempel`.
8. **De tag naar origin**, als hij daar nog niet staat: alleen deze tag, nooit geforceerd. Staat hij op origin al op een ander object, dan stopt het script. Het pushen van de tag start de releasejob.
9. **Uploaden naar Forgejo.** `publish.sh` maakt de release eerst als concept, zet de twee installers erbij en maakt hem dan zichtbaar, met lege notes. Die vult de releasejob in.
10. Het script eindigt met een link naar de actions van de repository.

Het bouwen duurt ongeveer drie minuten, plus de tijd voor de pincode.

## Stap 6: de pincode

Bij elke aanroep van `signtool` kan het venster van Certum om de pincode vragen. Er zijn vijf aanroepen: één voor beide exe's, en per architectuur één voor de uninstaller en één voor de installer. Samen zijn dat zes handtekeningen.

- Typ de pincode zelf in het venster van Certum. Zet hem nooit in een script, een omgevingsvariabele of een bestand.
- Typ je hem fout of klik je op annuleren, dan mislukt die handtekening en stopt het script. Er is dan niets gepusht of geüpload. Start het script gewoon opnieuw.
- Na te veel foute pogingen blokkeert de kaart. Deblokkeren gaat met de PUK in proCertum CardManager.

## Stap 7: de releasejob op Forgejo

Het pushen van de tag start [release.yml](../.forgejo/workflows/release.yml), job **Windows-installer**, op de runner knorretje. Volgen kan via de link aan het eind van het script. De stappen:

1. **Checkout en "Tag zoals hij gepusht is".** De checkout maakt van de tag een kale tag. Deze stap haalt de annotated tag opnieuw van origin, zodat Codeberg en GitHub dezelfde tag krijgen.
2. **Versie en bron** en **Controleer het token van Codeberg.** Een ongeldig token valt al hier op, voordat er iets gepubliceerd is.
3. **Gereedschap**: o.a. `osslsigncode`.
4. **Ondertekende installers van de laptop** ([build/release/fetch-signed.sh](../build/release/fetch-signed.sh)). Kijkt elke 20 seconden of beide installers bij de release staan, hoogstens 45 minuten. Daarna twee controles per installer:
   - `osslsigncode verify`: de handtekening klopt bij de inhoud, de keten loopt tot een vertrouwde root en het tijdstempel klopt;
   - `signedby`: de ondertekenaar staat in `signing-certificate.txt` en er is een tijdstempel. Zonder deze controle zou een handtekening van elk geldig certificaat volstaan.
5. **SHA256SUMS en update-handtekening.** De checksums van de installers, met de regel `# version x.y.z`, ondertekend met `UPDATE_SIGN_KEY`. Die sleutel staat alleen als secret op de server.
6. **Release-notes**: wat er sinds de vorige tag veranderde.
7. **Release op de eigen Forgejo.** Vult de release van de laptop aan met `SHA256SUMS`, `SHA256SUMS.sig` en de notes.
8. **Tag naar Codeberg** en **Release op Codeberg**: dezelfde bestanden en notes. Hier zoekt de app naar updates.
9. **Release op GitHub**: nog een plek om te downloaden.
10. **main naar Codeberg** en **main naar GitHub**: `main` daar tot de commit van de tag, nooit geforceerd.

Bij v0.55.0 duurde de job een minuut.

## Stap 8: nakijken

1. Op [Forgejo](https://forgejo.thuisserver.local/Martijn/git-client-mx/releases), [Codeberg](https://codeberg.org/MartijnSchimmel/git-client-mx/releases) en [GitHub](https://github.com/GitClientMx/git-client-mx/releases) staat de release met vier bestanden: twee installers, `SHA256SUMS` en `SHA256SUMS.sig`, en overal dezelfde notes.
2. Controleer de handtekening van een download, zoals een gebruiker hem krijgt:

   ```powershell
   Invoke-WebRequest https://codeberg.org/MartijnSchimmel/git-client-mx/releases/download/v0.56.0/git-client-mx-amd64-installer.exe -OutFile "$env:TEMP\gcmx-amd64.exe"
   Get-AuthenticodeSignature "$env:TEMP\gcmx-amd64.exe" | Format-List Status, SignerCertificate, TimeStamperCertificate
   Get-FileHash "$env:TEMP\gcmx-amd64.exe" -Algorithm SHA256
   ```

   Goed is: `Status : Valid`, het certificaat van *Open Source Developer Martijn Schimmel*, een tijdstempelcertificaat van Certum, en een hash die gelijk is aan de regel in `SHA256SUMS`.

3. Een geïnstalleerde oudere versie biedt de nieuwe binnen een dag als update aan, of meteen met **Settings → General → Updates → Check now**.
4. Haal het token uit de omgeving, en de kaartlezer uit de laptop. De CI heeft de kaart niet nodig.

   ```powershell
   Remove-Item Env:FORGEJO_TOKEN, Env:UPDATE_PUBLIC_KEY
   ```

## Een proef zonder release

```powershell
& "C:\Program Files\Git\bin\bash.exe" build/release/windows.sh --proef
```

Bouwt en ondertekent uit de werkmap, ook niet-gecommitte bestanden, als versie 0.0.0, en voert dezelfde controles uit. Er wordt niets gepusht of geüpload, en token en sleutel zijn niet nodig. De twee exe's en de twee installers komen in `bin/release-proef`; de uninstallers zitten in de installers. Handig na een wijziging aan de scripts of de installer, of om de kaart en de pincode te proberen.

## Als het misgaat

| Melding of verschijnsel | Oorzaak | Wat te doen |
| --- | --- | --- |
| `dit script draait in Git Bash op Windows` | Gestart met de bash van WSL | Start met `& "C:\Program Files\Git\bin\bash.exe" …` |
| `geen certificaat uit build/release/signing-certificate.txt in de opslag van Windows` | Kaart niet in de lezer, Windows ziet de kaart niet, of het certificaat is verlopen of nieuw | Stap 1 opnieuw; bij een nieuw certificaat zie hieronder |
| `signtool.exe niet gevonden` | Geen Windows SDK | Installeer de Windows SDK, of zet `SIGNTOOL` op het pad van `signtool.exe` |
| `FORGEJO_TOKEN ontbreekt` of `UPDATE_PUBLIC_KEY ontbreekt` | Stap 4 overgeslagen, of in een ander venster gedaan | Stap 4 in hetzelfde PowerShell-venster |
| `… bestaat niet of is geen annotated tag` | Tag vergeten, of zonder `-a` gemaakt | Nog niet gepusht: `git tag -d v0.56.0`, dan stap 3 |
| `UPDATE_PUBLIC_KEY past niet bij de nieuwste release op Codeberg` | Verkeerde waarde geplakt | Kopieer de variabele opnieuw uit Forgejo |
| `signtool` faalt bij het tijdstempel | Geen verbinding met `time.certum.pl` | Controleer de internetverbinding en start opnieuw |
| `signtool` faalt na de pincode | Foute pincode of geannuleerd | Start opnieuw; zie stap 6 bij een geblokkeerde kaart |
| `… staat op origin op …, hier op …` | De tag op origin wijst naar iets anders dan je lokale tag | Zoek uit welke de goede is; het script forceert nooit |
| In de job: `Na 45 minuten staan de ondertekende installers nog niet bij …` | Het script is niet (helemaal) gedraaid | Draai `windows.sh` met de tag en start de job daarna opnieuw |
| In de job: `De handtekening van … klopt niet`, of `signedby` noemt een onbekende ondertekenaar | Een bestand dat niet van de kaart komt, of een nieuw certificaat dat nog niet in de lijst staat | Codeberg en GitHub krijgen niets, en de app ziet de release dus niet. Op Forgejo staan de installers van de laptop wel al: verwijder ze daar, zoek de oorzaak en draai `windows.sh` opnieuw |

Opnieuw draaien is veilig. `publish.sh` vult een bestaande release alleen aan: bestanden die er al staan, blijft hij af, en notes vult hij alleen in als ze leeg zijn. Wil je een installer vervangen die al bij de release staat, verwijder hem dan eerst met de hand in Forgejo.

## Eén keer per jaar: een nieuw certificaat

Het certificaat is een jaar geldig. Handtekeningen met een tijdstempel blijven daarna geldig; alleen nieuwe handtekeningen hebben het nieuwe certificaat nodig.

1. Zet het nieuwe certificaat op de kaart met de software van Certum.
2. Bepaal de waarden, met de kaart in de lezer:

   ```powershell
   Get-ChildItem Cert:\CurrentUser\My | Where-Object { $_.Issuer -like '*Certum Code Signing*' } |
     ForEach-Object { ([Security.Cryptography.SHA256]::Create().ComputeHash($_.RawData) |
       ForEach-Object { $_.ToString('x2') }) -join ''; $_.Thumbprint.ToLower(); $_.NotAfter }
   ```

3. Zet de nieuwe regel bovenaan in [build/release/signing-certificate.txt](../build/release/signing-certificate.txt): `<sha256> <thumbprint> <geldig tot>`. Laat de oude staan tot de eerste release met het nieuwe certificaat uit is. Commit dat, en zorg dat het in de getagde commit zit: de CI aanvaardt alleen certificaten uit de lijst van die commit.
4. Een nieuw certificaat begint bij SmartScreen zonder reputatie. De eerste downloads kunnen weer **Windows protected your PC** geven.

## De updatesleutel vervangen of intrekken

Dit is een andere sleutel dan het certificaat hierboven: het ed25519-paar (`UPDATE_SIGN_KEY` en `UPDATE_PUBLIC_KEY`) waarmee `SHA256SUMS` ondertekend wordt. De publieke sleutel zit in elke build (`-X main.updateKey`); een geïnstalleerde app vertrouwt dus alleen de sleutel waarmee hij gebouwd is. Er is geen ingebouwde intrekking: een app die de oude sleutel heeft, controleert nooit tegen een nieuwe.

**Geplande vervanging (de sleutel is niet gelekt):**

1. Maak een nieuw paar: `go run ./build/release/sumsign -generate`. Bewaar de nieuwe geheime sleutel buiten de repository.
2. Bouw een release (versie N) met de **nieuwe** publieke sleutel in `UPDATE_PUBLIC_KEY`, maar onderteken `SHA256SUMS` nog met de **oude** geheime sleutel. Geïnstalleerde apps accepteren die update, en daarna vertrouwen ze de nieuwe sleutel.
3. Zet pas daarna `UPDATE_SIGN_KEY` op de nieuwe geheime sleutel; release N+1 en later zijn met de nieuwe sleutel ondertekend.
4. Wacht met het weggooien van de oude geheime sleutel tot de meeste gebruikers op N of nieuwer zitten. Een app die N overslaat, kan N+1 niet meer controleren: die gebruiker moet de installer van N of nieuwer zelf downloaden.

**Gelekte of vermoedelijk gelekte geheime sleutel:**

1. Zet de oude `UPDATE_SIGN_KEY` meteen uit de CI-geheimen en publiceer niets meer daarmee.
2. Maak een nieuw paar en bouw een release met de nieuwe publieke sleutel. Een aanvaller met de oude sleutel kan nog steeds updates tekenen die bestaande installaties aanvaarden; die installaties kunnen we niet op afstand intrekken.
3. Zeg de gebruikers in de release-notes en op de site dat ze de nieuwe installer **met de hand** downloaden en dat de automatische update van oudere versies niet te vertrouwen is. Dit is de enige manier om de oude sleutel uit een bestaande installatie te krijgen.
4. Ondertekende installers (het Certum-certificaat) blijven een tweede controle: een installer zonder geldige handtekening geeft Windows SmartScreen.
