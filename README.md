# HSP-Philips-Hue

Philips-Hue-Plugin für HomeSphere. Es spricht direkt mit der Hue Bridge v2 (CLIP v2, ohne Cloud) und bildet Lampen,
Steckdosen, Sensoren, Taster und Raum-Szenen ab; Zustandsänderungen kommen über den Eventstream der Bridge.
Plugin-ID: `hue`.

## Kopplung

1. In der Verwaltung unter Plugins → Hue die Adresse der Bridge eingeben (oder suchen lassen) und **Koppeln** wählen.
2. Innerhalb von 30 Sekunden die **runde Link-Taste** oben auf der Bridge drücken.

Die Bridge wird beim ersten Koppeln an ihr Zertifikat gebunden (Pinning); wird sie zurückgesetzt oder ersetzt, muss neu
gekoppelt werden.

## Datenablage

Der Schlüssel liegt **unverschlüsselt** im Datenverzeichnis des Plugins: `<data>/plugins/hue/hue.json` (nur für das Plugin
lesbar, 0600). Wer den Schlüssel hat, steuert die Bridge im Heimnetz: die Datei wie ein Geheimnis behandeln. Sie gehört
nicht zur Datensicherung des Kerns; nach Verlust einfach neu koppeln.

## Entwicklung

Das Plugin nutzt das Go-SDK `github.com/Code-Sphere-Development/HomeSphere/sdk/go`. `go.mod` pinnt eine
Platzhalter-Version; lokal wird das SDK des HomeSphere-Checkouts über ein (gitignoriertes) `go.work` eingebunden:

```
go 1.27

use .
use <Pfad zum HomeSphere-Checkout>/sdk/go
replace github.com/Code-Sphere-Development/HomeSphere/sdk/go v0.0.0-00010101000000-000000000000 => <Pfad zum HomeSphere-Checkout>/sdk/go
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
  (Standard `linux/amd64 linux/arm64`; Version aus `plugin/plugin.yaml`).

`SMARTHOME` (Standard `smarthome`) ist das Kern-Binary, z. B. `make check SMARTHOME=<Pfad zum HomeSphere-Checkout>/bin/smarthome`.
