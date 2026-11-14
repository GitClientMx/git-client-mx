# Het icon

![Het icon van Git Client MX](icon-256.png)

Een **M die een commit-graph is**. De twee staande lijnen zijn banen (wit). Elk eindigt bovenaan
in een merge, met als tweede ouder dezelfde commit op een zijtak (groen, midden onder). De M van
MX en een merge in één.

De bron is [build/appicon.svg](../../build/appicon.svg); dit is alleen de documentatie erbij.

## Kleuren

| Wat | Kleur | Waarom |
|---|---|---|
| Achtergrond | verloop `#4a88f5` → `#1f53c2`, met een lichte glans bovenin | Het accent van de app (`#2f6fde`) |
| Banen en commits | `#ffffff` | Het meeste contrast, ook op 16 px |
| Zijtak | `#8fe3a8` | Het groen van de banen in de graph (`#4cc36e`), lichter voor contrast op blauw |

## Vorm

- Canvas 1024 × 1024, een afgeronde vierkant van 896 px met een rand van 64 px en een radius
  van 208.
- Lijnen 88 px dik, commits met een straal van 96. De commits zijn duidelijk dikker dan de lijnen,
  zodat ze als punten in een graph lezen en niet als de uiteinden van een letter.
- De M staat optisch in het midden: x 318 / 512 / 706, y 317 / 577 / 707.

## Hoe het tot stand kwam

Eerste ronde: drie richtingen.

![Concepten, ronde 1](concepten-ronde-1.png)

- **blauw**: wit op het accent. Het best leesbaar op elke maat, maar de punten vallen samen met de
  uiteinden van de letter; het is vooral een M.
- **donker**: de kleuren van de banen op het donkere thema. Het meest herkenbaar als graph, maar
  op een donkere taakbalk verdwijnt het.
- **ringen**: commits als ringen, zoals in de graph van de app. Mooi op 256 px, onrustig op 16.

Tweede ronde: blauw, met grotere commits, in drie kleuren voor de zijtak.

![Concepten, ronde 2](concepten-ronde-2.png)

Het werd **mint**. Door het groen is het verhaal (twee merges van één zijtak) te zien, en de witte
banen houden de M leesbaar. Daarna zijn de lijnen iets dikker gemaakt (88 in plaats van 80), voor
16 px.

De SVG's van alle concepten staan in [concepten/](concepten).

## Kleine maten

De kleine maten van het Windows-icon (verkleind door `wails3 generate icons`) en de favicon
(apart per maat gerasterd), vergroot, op een lichte en een donkere taakbalk:

![Kleine maten](kleine-maten.png)

Het verkleinen van Wails is even scherp als per maat rasteren, dus het Windows-icon komt gewoon uit
de normale build.

## Bestanden

| Bestand | Hoe het ontstaat |
|---|---|
| `build/appicon.svg` | Met de hand; de bron |
| `build/appicon.png` (1024 px) | `npm run icon` in `frontend` |
| `frontend/public/favicon.ico` (16, 32, 48) | `npm run icon`, elke maat apart uit de vector |
| `build/windows/icon.ico`, `build/darwin/icons.icns` | `wails3 task common:generate:icons`, of vanzelf bij de volgende `wails3 build` |
| `build/appicon.icon` | De bron voor Icon Composer op macOS: dezelfde M als laag, het blauw als achtergrond |
| `build/darwin/Assets.car` | Alleen op macOS te maken (bij een build daar); bevat nog het icon van Wails |

De installer en de exe in een release krijgen het icon uit `build/windows/icon.ico`.
