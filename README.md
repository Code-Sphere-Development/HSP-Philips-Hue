# HSP-Philips-Hue

Philips-Hue-Plugin für HomeSphere. Es spricht direkt mit der Hue Bridge v2 (CLIP v2, ohne Cloud) und bildet Lampen,
Steckdosen, Sensoren, Taster und Raum-Szenen ab; Zustandsänderungen kommen über den Eventstream der Bridge.
Plugin-ID: `hue`.

## Installation

In HomeSphere unter Verwaltung → Erweiterungen → Plugins → **Von GitHub installieren** das Repository
`Code-Sphere-Development/HSP-Philips-Hue` eintragen. Die Pakete (linux/amd64, linux/arm64, darwin/arm64) stammen aus den
GitHub-Releases; ein Release entsteht beim Tag `v<version>` (muss der Version in `plugin/plugin.yaml` entsprechen).

## Kopplung

Über **Gerät hinzufügen** → *Philips Hue Bridge verbinden*:

1. Die Bridge im Netzwerk suchen lassen (mDNS) und wählen, oder ihre Adresse eingeben.
2. Innerhalb von 30 Sekunden die **runde Link-Taste** oben auf der Bridge drücken.

Die Bridge wird beim ersten Koppeln an ihr Zertifikat gebunden (Pinning); wird sie zurückgesetzt oder ersetzt, muss neu
gekoppelt werden.

## Was abgebildet wird

Alles über die lokale CLIP-v2-API, Änderungen kommen per Eventstream (SSE, `/eventstream/clip/v2`) mit Wiederverbindung
und Backoff, nicht per Polling.

| Hue | HomeSphere |
| --- | --- |
| Lampen | Licht: an/aus, Helligkeit, Farbtemperatur (Kelvin, Bereich aus dem Mirek-Schema der Lampe), Farbe (XY) |
| Lampen mit Effekten | zusätzlich eine Auswahl „Effekt“ (effects_v2 oder die älteren effects, mit deutschen/englischen Bezeichnungen) |
| Steckdosen | Schalter (Darstellung Steckdose) |
| Räume und Zonen | je ein eigenes Gerät `room:<id>` / `zone:<id>` mit **Gruppenlicht** (an/aus, Helligkeit) und **Szene** als Auswahl (Szene aktivieren) |
| Bewegungsmelder | Bewegung, Temperatur (°C), Helligkeit (lx), Batterie (%) |
| Taster (Dimmer, Tap, Smart Button) | Ereignis je Taste: `press` (short_release), `double_press`, `long_press`, `long_release` |
| Alle Geräte (auch die Bridge) | zusätzlich **Firmware** als Diagnose-Sensor, sofern die Bridge eine `software_version` meldet |
| Kontaktsensoren | Binärsensor „Kontakt“ (Darstellung Tür; an = offen) |
| Bridge | Gerät mit Binärsensor „Verbindung“ (Darstellung Konnektivität), bleibt verfügbar und zeigt „getrennt“ |
| Zigbee-Verbindung | je Gerät: nicht erreichbar (`zigbee_connectivity` ungleich `connected`) macht das Gerät *nicht verfügbar* |

Bestehende Geräte behalten ihre IDs; neu hinzugekommen sind nur die Bridge, Kontaktsensoren, Zonen, Gruppenlichter und
Effekte. Typen, die eine ältere Firmware nicht kennt (Antwort 404), überspringt das Plugin.

Bewusst nicht abgebildet: `initial_press` und `repeat` der Taster (der Kern kennt press/long_press; `repeat` käme alle
0,5 s), Dreh-Regler (`relative_rotary`), Gruppen-Farbe und -Farbtemperatur, Entertainment-Bereiche, Bewegungs-Zonen.

## Verifiziert und angenommen

Die Tests laufen gegen Fakes (httptest, TLS mit gepinntem Zertifikat, SSE-Fake mit Abbruch und Wiederverbindung). Die
Fixtures sind von Hand aus dem Format der CLIP-v2-API geschrieben, **nicht** von einer echten Bridge aufgezeichnet.

- Getestet (Fake): Kopplung, Pinning, Zuordnung jedes Ressourcentyps, Befehle (PUT-Pfade und -Inhalte), Eventstream samt
  Wiederverbindung und `bridge_offline` nach Karenzzeit, Sandbox-Regeln und Texte der Seite, Schlüssel nie in Logs/Zuständen.
- **Nicht** gegen echte Hardware geprüft: alle Felder von Kontaktsensoren (`contact_report.state`), Effekte (`effects_v2`),
  `grouped_light` (nur `on` und `dimming` werden verwendet), Zonen und das Verhalten älterer Firmware.

## Docker

Das Suchen per mDNS braucht Multicast im LAN: den Container mit `network_mode: host` betreiben. Mit dem Bridge-Netz
funktioniert nur die Eingabe der Adresse; die Bridge selbst ist dann über ihre IP erreichbar. Zum Wiederfinden einer
umgezogenen Bridge gilt dasselbe.

## Datenablage

Der Schlüssel liegt **unverschlüsselt** im Datenverzeichnis des Plugins: `<data>/plugins/hue/hue.json` (nur für das Plugin
lesbar, 0600). Wer den Schlüssel hat, steuert die Bridge im Heimnetz: die Datei wie ein Geheimnis behandeln. Sie gehört
nicht zur Datensicherung des Kerns; nach Verlust einfach neu koppeln.

## Entwicklung

Das Plugin nutzt das Go-SDK `github.com/Code-Sphere-Development/HomeSphere/sdk/go`. `go.mod` pinnt das SDK von
HomeSphere v0.8.2 (Pseudo-Version dieses Commits); zum Entwickeln gegen den lokalen Kern-Checkout wird das SDK über ein
(gitignoriertes) `go.work` mit `replace` eingebunden:

```
go 1.27

use .

replace github.com/Code-Sphere-Development/HomeSphere/sdk/go => <Pfad zum HomeSphere-Checkout>/sdk/go
```

Für private Repos zusätzlich:

```
export GOPRIVATE=github.com/Code-Sphere-Development
git config --global url."git@github.com:".insteadOf https://github.com/
```

## Make-Targets

- `make build` baut `plugin/plugin-hue` (statisch, `CGO_ENABLED=0`).
- `make test` führt `go test ./...` aus.
- `make check` baut und prüft das Paket per `$(SMARTHOME) market pack` (Manifest, Executable).
- `make package` erzeugt `dist/hue-<version>-<os>-<arch>.tar.gz` je Eintrag in `PLATFORMS`
  (Standard `linux/amd64 linux/arm64`, der Release-Workflow baut zusätzlich `darwin/arm64`; Version aus `plugin/plugin.yaml`).

`SMARTHOME` (Standard `smarthome`) ist das Kern-Binary, z. B. `make check SMARTHOME=<Pfad zum HomeSphere-Checkout>/bin/smarthome`.

## Logo

Das Logo (`plugin/ui/logo.svg`) stammt von [Simple Icons](https://simpleicons.org) (CC0). Die Marke gehört ihrem jeweiligen Inhaber; die Nutzung des Logos bedeutet keine Verbindung zum Inhaber.
