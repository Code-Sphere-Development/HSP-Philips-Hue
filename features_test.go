package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Code-Sphere-Development/HomeSphere/sdk/go/pluginsdk"
)

// The bridge reports its connection as an own device; it stays available
// while the devices go bridge_offline.
func TestBridgeConnectionCapability(t *testing.T) {
	fb := newFakeBridge(t, fakeBridgeID)
	h, s, _ := startPlugin(t, fb, pairedCreds(fb))
	h.b.mu.Lock()
	h.b.grace = 60 * time.Millisecond
	h.b.mu.Unlock()
	r := waitState(t, s, "d-bridge.connection", func(r stateRec) bool { return r.Avail == pluginsdk.Available })
	if r.Reported["on"] != true {
		t.Errorf("connection = %+v", r)
	}
	fb.mu.Lock()
	fb.refuse = true
	fb.mu.Unlock()
	fb.drop()
	r = waitState(t, s, "d-bridge.connection", func(r stateRec) bool { return r.Reported["on"] == false })
	if r.Avail != pluginsdk.Available {
		t.Errorf("the connection sensor itself is unavailable: %+v", r)
	}
	waitState(t, s, "d-lamp.light", func(r stateRec) bool { return r.Reason == pluginsdk.ReasonBridgeOffline })
	fb.mu.Lock()
	fb.refuse = false
	fb.mu.Unlock()
	waitState(t, s, "d-bridge.connection", func(r stateRec) bool { return r.Reported["on"] == true })
}

func TestStreamGroupContactAndEffect(t *testing.T) {
	fb := newFakeBridge(t, fakeBridgeID)
	_, s, _ := startPlugin(t, fb, pairedCreds(fb))
	waitState(t, s, "room:r-living.light", func(r stateRec) bool { return r.Reported["brightness"] == 55.0 && r.Reported["on"] == true })
	waitState(t, s, "d-door.contact", func(r stateRec) bool { return r.Reported["on"] == true })
	waitState(t, s, "zone:zone-1.light", func(r stateRec) bool { return r.Reported["brightness"] == 80.0 })

	fb.sendEvents("update", `{"id":"g-living","type":"grouped_light","owner":{"rid":"r-living","rtype":"room"},"on":{"on":false}}`)
	waitState(t, s, "room:r-living.light", func(r stateRec) bool { return r.Reported["on"] == false && r.Reported["brightness"] == 55.0 })
	fb.sendEvents("update", `{"id":"c-door","type":"contact","contact_report":{"state":"contact"}}`)
	waitState(t, s, "d-door.contact", func(r stateRec) bool { return r.Reported["on"] == false })
	fb.sendEvents("update", `{"id":"l-multi-b","type":"light","effects_v2":{"status":{"effect":"prism"}}}`)
	waitState(t, s, "d-multi.effect.2", func(r stateRec) bool { return r.Reported["option"] == "prism" })
	// battery of the contact sensor is merged into its other states
	if r, _ := s.last("d-door.contact"); r.Reported["battery"] != 64.0 {
		t.Errorf("contact state = %v", r.Reported)
	}
}

func TestCommandsGroupEffectZoneScene(t *testing.T) {
	fb := newFakeBridge(t, fakeBridgeID)
	h, s, _ := startPlugin(t, fb, pairedCreds(fb))
	waitState(t, s, "room:r-living.light", func(r stateRec) bool { return r.Avail == pluginsdk.Available })
	waitState(t, s, "d-multi.effect.1", func(r stateRec) bool { return r.Avail == pluginsdk.Available })
	ctx := context.Background()
	last := func() putRec {
		l := fb.putLog()
		if len(l) == 0 {
			t.Fatal("no PUT")
		}
		return l[len(l)-1]
	}
	for _, c := range []struct {
		cap, name  string
		args       map[string]any
		path, body string
	}{
		{"room:r-living.light", "turn_off", nil, "/clip/v2/resource/grouped_light/g-living", `{"on":{"on":false}}`},
		{"room:r-living.light", "set_brightness", map[string]any{"value": 30.0}, "/clip/v2/resource/grouped_light/g-living", `{"dimming":{"brightness":30}}`},
		{"room:r-living.light", "toggle", nil, "/clip/v2/resource/grouped_light/g-living", `{"on":{"on":false}}`},
		{"d-multi.effect.1", "select_option", map[string]any{"option": "fire"}, "/clip/v2/resource/light/l-multi-a", `{"effects":{"effect":"fire"}}`},
		{"d-multi.effect.2", "select_option", map[string]any{"option": "prism"}, "/clip/v2/resource/light/l-multi-b", `{"effects_v2":{"action":{"effect":"prism"}}}`},
		{"zone:zone-1.scene", "select_option", map[string]any{"option": "Zonenszene"}, "/clip/v2/resource/scene/s-zone", `{"recall":{"action":"active"}}`},
	} {
		if err := h.Command(ctx, c.cap, c.name, c.args); err != nil {
			t.Fatalf("%s %s: %v", c.cap, c.name, err)
		}
		if p := last(); p.Path != c.path || p.Body != c.body {
			t.Errorf("%s %s: PUT %+v, want %s %s", c.cap, c.name, p, c.path, c.body)
		}
	}
	for _, c := range []struct {
		cap, name string
		args      map[string]any
	}{
		{"room:r-living.light", "set_color_temp", map[string]any{"kelvin": 3000.0}},
		{"room:r-living.light", "set_color", map[string]any{"rgb": "#ff0000"}},
		{"d-multi.effect.1", "select_option", map[string]any{"option": "prism"}},
		{"d-multi.effect.1", "turn_on", nil},
		{"d-bridge.connection", "turn_on", nil},
		{"d-door.contact", "turn_on", nil},
	} {
		if err := h.Command(ctx, c.cap, c.name, c.args); err == nil {
			t.Errorf("%s %s was accepted", c.cap, c.name)
		}
	}
}

// Resource types an older bridge does not know (404) do not stop the plugin.
func TestOptionalResourceMissing(t *testing.T) {
	fb := newFakeBridge(t, fakeBridgeID)
	fb.mu.Lock()
	delete(fb.data, "contact")
	delete(fb.data, "zone")
	fb.mu.Unlock()
	_, s, _ := startPlugin(t, fb, pairedCreds(fb))
	waitState(t, s, "d-lamp.light", func(r stateRec) bool { return r.Avail == pluginsdk.Available })
	if _, ok := s.device("zone:zone-1"); ok {
		t.Error("zone reported without zone resources")
	}
	// the contact resource is gone: the sensor has no contact capability
	waitFor(t, "door device", func() bool { _, ok := s.device("d-door"); return ok })
	d, _ := s.device("d-door")
	for _, id := range capIDs(d) {
		if strings.HasSuffix(id, ".contact") {
			t.Errorf("contact capability %s without contact resource", id)
		}
	}
}

// The required resource types still fail the connection when missing.
func TestRequiredResourceMissing(t *testing.T) {
	fb := newFakeBridge(t, fakeBridgeID)
	fb.mu.Lock()
	delete(fb.data, "light")
	fb.mu.Unlock()
	_, s, _ := startPlugin(t, fb, pairedCreds(fb))
	waitFor(t, "error log", func() bool { return s.hasLog("loading light") })
	if s.deviceCount() != 0 {
		t.Error("devices reported although loading failed")
	}
}

// The application key never shows up in anything the plugin reports.
func TestSecretNeverReported(t *testing.T) {
	fb := newFakeBridge(t, fakeBridgeID)
	h, s, _ := startPlugin(t, fb, pairedCreds(fb))
	waitState(t, s, "d-lamp.light", func(r stateRec) bool { return r.Avail == pluginsdk.Available })
	fb.drop()
	waitFor(t, "reconnect", func() bool { return fb.streamCount() >= 2 })
	_ = h.Command(context.Background(), "d-lamp.light", "set_brightness", map[string]any{"value": 1000.0})
	_ = h.Command(context.Background(), "d-lamp.light", "turn_on", nil)
	st, _ := json.Marshal(h.status())
	s.mu.Lock()
	all, _ := json.Marshal(struct {
		D []pluginsdk.Device
		S []stateRec
		L []string
	}{s.devices, s.states, s.logs})
	s.mu.Unlock()
	for _, out := range []string{string(st), string(all)} {
		if strings.Contains(out, fakeKey) {
			t.Error("the application key is in the output")
		}
	}
}
