package main

import "testing"

func TestNormalizeLocale(t *testing.T) {
	for in, want := range map[string]string{"": "de", "de": "de", "DE": "de", "de-DE": "de", "en": "en", "en_US": "en",
		" en ": "en", "fr": "de"} {
		if got := normalizeLocale(in); got != want {
			t.Errorf("normalizeLocale(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCapNameFallback(t *testing.T) {
	if got := capName("en", "unknown_key"); got != "unknown_key" {
		t.Errorf("unknown key = %q, want the key", got)
	}
	for _, k := range []string{"light", "switch", "motion", "temperature", "light_level", "battery", "button", "scene"} {
		if nameDE[k] == "" || nameEN[k] == "" {
			t.Errorf("%s: no name in both languages", k)
		}
	}
}

// TestCapabilityNamesFollowLocale: names follow the system language, numbers
// of repeated services and the user's device and room names stay.
func TestCapabilityNamesFollowLocale(t *testing.T) {
	res := loadFixtures(t)
	for locale, w := range map[string]struct{ light, light2, temp, motion, scene string }{
		"":   {"Licht", "Licht 2", "Temperatur", "Bewegung", "Szene"},
		"de": {"Licht", "Licht 2", "Temperatur", "Bewegung", "Szene"},
		"fr": {"Licht", "Licht 2", "Temperatur", "Bewegung", "Szene"},
		"en": {"Light", "Light 2", "Temperature", "Motion", "Scene"},
	} {
		multi, _, _ := mapDevice(res, "d-multi", locale)
		if n := capByID(t, multi, "d-multi.light.2").Name; n != w.light2 {
			t.Errorf("%q: light 2 = %q, want %q", locale, n, w.light2)
		}
		if n := capByID(t, multi, "d-multi.temperature.1").Name; n != w.temp+" 1" {
			t.Errorf("%q: temperature 1 = %q", locale, n)
		}
		lamp, _, _ := mapDevice(res, "d-lamp", locale)
		if n := capByID(t, lamp, "d-lamp.light").Name; n != w.light {
			t.Errorf("%q: light = %q, want %q", locale, n, w.light)
		}
		if lamp.Name == "" || lamp.Name == w.light {
			t.Errorf("device name must stay the user's: %q", lamp.Name)
		}
		mot, _, _ := mapDevice(res, "d-motion", locale)
		if n := capByID(t, mot, "d-motion.motion").Name; n != w.motion {
			t.Errorf("%q: motion = %q, want %q", locale, n, w.motion)
		}
		room, _, _ := mapRoom(res, "r-living", locale)
		if n := capByID(t, room, "room:r-living.scene").Name; n != w.scene || room.Name != "Wohnzimmer" {
			t.Errorf("%q: scene = %q, room = %q", locale, n, room.Name)
		}
	}
}

func TestButtonAndPlugNamesFollowLocale(t *testing.T) {
	res := loadFixtures(t)
	for locale, w := range map[string][2]string{"": {"Taste 3", "Steckdose"}, "en": {"Button 3", "Outlet"}} {
		d, _, _ := mapDevice(res, "d-dimmer", locale)
		if n := capByID(t, d, "d-dimmer.button.3").Name; n != w[0] {
			t.Errorf("%q: button = %q, want %q", locale, n, w[0])
		}
		p, _, _ := mapDevice(res, "d-plug", locale)
		if n := capByID(t, p, "d-plug.switch").Name; n != w[1] {
			t.Errorf("%q: plug = %q, want %q", locale, n, w[1])
		}
	}
}
