package main

import "strings"

// defaultLocale is used when the core sends no or an unknown language.
const defaultLocale = "de"

// normalizeLocale reduces the system language sent by the core ("de", "en",
// perhaps "de-DE") to a supported one; anything else becomes "de".
func normalizeLocale(locale string) string {
	l := strings.ToLower(strings.TrimSpace(locale))
	if i := strings.IndexAny(l, "-_"); i > 0 {
		l = l[:i]
	}
	if l == "de" || l == "en" {
		return l
	}
	return defaultLocale
}

// nameDE and nameEN are the capability names by base key (without the
// number of a repeated service). Device and room names are given by the
// user in the Hue app and are never translated.
var nameDE = map[string]string{
	"light": "Licht", "switch": "Steckdose", "motion": "Bewegung", "temperature": "Temperatur",
	"light_level": "Helligkeit", "battery": "Batterie", "button": "Taste", "scene": "Szene",
	"contact": "Kontakt", "connection": "Verbindung", "group": "Gruppe", "effect": "Effekt", "firmware": "Firmware",
}

var nameEN = map[string]string{
	"light": "Light", "switch": "Outlet", "motion": "Motion", "temperature": "Temperature",
	"light_level": "Illuminance", "battery": "Battery", "button": "Button", "scene": "Scene",
	"contact": "Contact", "connection": "Connection", "group": "Group", "effect": "Effect", "firmware": "Firmware",
}

// capName is the name of the capability with the base key in the locale
// (normalized here); a key the tables do not know keeps its key as name.
func capName(locale, key string) string {
	table := nameDE
	if normalizeLocale(locale) == "en" {
		table = nameEN
	}
	if n, ok := table[key]; ok {
		return n
	}
	return key
}

// Hue reports no text sensors (button events are the unified event names of
// the core, which it translates itself), so there are no enum labels here.
