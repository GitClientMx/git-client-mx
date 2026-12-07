# Ontwerp: goedkeuren vanaf de telefoon (ROADMAP 109)

Stand 7 dec. 2026. Alleen ontwerp; er is niets gebouwd. **Besluit van 7 dec. 2026: niet doen** (zie 109 in `ROADMAP.md`); bewaard voor als gebruikers erom vragen.

## Doel

Weg van de laptop toch kunnen beslissen over wat de app zelf vraagt, zodat agents niet stilstaan. Het werkt alleen als de computer aan staat en de app draait.

## Besluit 1: de servermodus gaat niet open

De wens noemt de servermodus als webapp. Dat is niet veilig te doen:

- De servermodus biedt **alle services** van de app aan, dus ook git, bestanden en terminals.
- Er is **geen aanmelding**. De enige bescherming is dat hij standaard op `localhost` luistert, met een controle op de kop `Host`.
- `WAILS_SERVER_HOST` kan hem aan het netwerk hangen; dan kan iedereen die erbij kan alles.
- Hij is gebouwd voor tests in de browser.

Daarom: een **eigen, kleine listener** in de desktop-app (`internal/remote`), standaard uit, die alleen de routes hieronder kent. Wat niet als route bestaat, kan niet misbruikt worden.

## Verbinding

De listener bindt alleen op `127.0.0.1`. Hoe de telefoon daar komt, regel je buiten de app:

| Weg | Voor | Tegen |
|---|---|---|
| **Tailscale** (`tailscale serve`) | geldig certificaat, werkt overal, geen open poort | account bij een derde; de naam van je machine komt in openbare certificaatlogs |
| WireGuard met een eigen proxy op de thuisserver | niets bij derden | meer inrichten; zelf certificaten regelen |
| Alleen thuis op het netwerk | eenvoudig | werkt niet onderweg; zelfondertekend certificaat |
| Open poort op de router of een relay | | **doen we niet** |

Voorstel: de app weet niets van Tailscale of WireGuard. Je geeft alleen het externe adres op; de app controleert `Host` en `Origin` daarop en weigert al het andere.

## Koppelen

1. In de instellingen kies je "Telefoon koppelen". De app toont een QR-code met het adres en een eenmalig geheim, 5 minuten geldig.
2. De telefoon wisselt dat geheim in voor een eigen toestelsleutel (256 bits willekeurig), in een cookie met `Secure`, `HttpOnly` en `SameSite=Strict`.
3. De app bewaart alleen de hash, met een naam, en toont elk gekoppeld toestel met "laatst gezien".
4. Intrekken kan per toestel. Na 30 dagen niet gebruikt vervalt de koppeling.

## Wat de telefoon mag

| Vraag | Telefoon, fase 1 |
|---|---|
| MCP-actie die niet gevaarlijk is (stage, commit, branch) | goedkeuren of weigeren |
| MCP-actie met `Danger` (push, bisect-opdracht) | **alleen weigeren** |
| Bevestiging van de assistent voor een gevaarlijk commando | **alleen weigeren** |
| Vraag van een agent met keuzes (`report_status` met `options`) | een keuze aantikken |
| Vraag van een agent met vrije tekst | alleen lezen |
| Land na een groene wachtrij | landen, alleen precies de geteste commit |

Vrije tekst is uitgesloten omdat die in de terminal van een agent terechtkomt: wie de telefoon heeft, kan dan opdrachten laten uitvoeren op je computer. Git-acties starten, instellingen wijzigen, bestanden lezen en terminals bestaan niet op de telefoon.

## Regels voor een beslissing

- Een beslissing hoort bij een bestaande vraag: id **en** een hash van wat getoond werd. Is de inhoud veranderd, dan telt hij niet.
- Eén keer te gebruiken; wie het eerst antwoordt (laptop of telefoon) wint, en de ander ziet dat.
- Elke beslissing komt in het auditlog, met de naam van het toestel.
- Na 5 mislukte aanmeldingen gaat de listener dicht tot je hem op de laptop weer aanzet.

## Wat de telefoon ziet

Titel, repositorynaam, branch en de detailregels van de vraag (paden, commitbericht). Geen diffs en geen code. Alles als platte tekst, een strikte Content-Security-Policy en geen bestanden van derden.

## Meldingen

- **Fase 1: geen.** Je opent de pagina zelf; die ververst vanzelf.
- **Fase 2, na jouw keuze:** een eigen ntfy op de thuisserver, of Web Push. Web Push loopt via de dienst van Google, Apple of Mozilla; de inhoud is versleuteld, maar zij zien dat en wanneer er iets komt. De melding zelf zegt alleen "er wacht een vraag". Voor ntfy op iOS moet vóór het bouwen nagegaan worden of er een relay van derden nodig is.

## Een knelpunt: de wachttijd

Een MCP-vraag vervalt nu na **2 minuten** (`confirmTimeout`). Dat is te kort voor een telefoon, zeker zonder meldingen. Langer wachten (bijvoorbeeld 10 minuten, alleen met een gekoppeld toestel) helpt alleen als de MCP-client zelf zo lang wacht. Dat moet eerst geprobeerd worden; lukt het niet, dan zijn in fase 1 alleen agentvragen en Land bruikbaar.

## Dreigingen

| Dreiging | Maatregel | Wat overblijft |
|---|---|---|
| Iemand op hetzelfde netwerk | alleen loopback, toegang via je eigen tunnel | de tunnel zelf |
| Website die de listener aanspreekt (CSRF, DNS-rebinding) | `Host`- en `Origin`-controle, `SameSite=Strict` | |
| Gestolen of geleende telefoon | schermvergrendeling, intrekken, geen gevaarlijke acties of vrije tekst | commits en Land tot je intrekt |
| Agent die een misleidende titel meegeeft | platte tekst, de app maakt de titel zelf, bron zichtbaar | commitberichten komen van de agent |
| Afgevangen QR-code | eenmalig en 5 minuten; de laptop toont dat er gekoppeld is | |
| Malware op de laptop | niet in dit ontwerp: die kan al meer | |

## Fasen

1. **Proef:** wacht een MCP-client 10 minuten op antwoord?
2. Listener, koppelen, agentvragen met keuzes en Land.
3. MCP-acties zonder `Danger`.
4. Meldingen.

## Open keuzes

1. Welke verbinding: Tailscale, WireGuard of alleen thuis?
2. Welke telefoon (iPhone of Android)?
3. Is "gevaarlijk alleen weigeren" goed, of wil je push ook vanaf de telefoon?
4. Is het zonder meldingen al de moeite waard? Zo niet, dan hoort fase 4 vóór fase 3.
