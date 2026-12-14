package main

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strings"

	"github.com/Code-Sphere-Development/HomeSphere/sdk/go/pluginsdk"
	"github.com/Code-Sphere-Development/HomeSphere/sdk/go/pluginutil"
)

// resources is the bridge's data as the CLIP v2 API delivers it:
// resource type -> resource id -> JSON object. Eventstream updates are
// merged into it (mergeResource), so it always holds the full state.
type resources map[string]map[string]map[string]any

// resourceTypes are the types the plugin loads (GET /clip/v2/resource/<type>).
var resourceTypes = []string{"device", "light", "motion", "temperature", "light_level", "button",
	"device_power", "zigbee_connectivity", "room", "scene", "bridge", "grouped_light", "contact", "zone"}

// optionalTypes may be missing on a bridge (older firmware answers 404): they
// are then treated as empty instead of failing the whole connection.
var optionalTypes = map[string]bool{"bridge": true, "grouped_light": true, "contact": true, "zone": true}

// Kinds of binding.
const (
	kindLight       = "light"
	kindPlug        = "plug"
	kindMotion      = "motion"
	kindTemperature = "temperature"
	kindLightLevel  = "light_level"
	kindBattery     = "battery"
	kindButton      = "button"
	kindScene       = "scene"
	kindContact     = "contact"
	kindBridge      = "bridge" // connection of the plugin to the bridge
	kindGroup       = "group"  // grouped_light of a room or zone
	kindEffect      = "effect"
	kindFirmware    = "firmware" // product_data.software_version of the device
)

// binding says where a capability's state comes from and where its commands
// go.
type binding struct {
	CapID   string
	Type    string
	Kind    string
	ResID   string  // Hue resource id (light, motion, button, device_power …)
	Control int     // button: control_id
	Room    string  // scene select: id of the room or zone
	Group   string  // scene select: "room" or "zone"
	V2      bool    // effect: effects_v2 instead of the legacy effects
	HasCT   bool    // light: supports color temperature
	HasXY   bool    // light: supports color
	HasDim  bool    // light: supports brightness
	MirekLo float64 // light: mirek_schema (0: unknown)
	MirekHi float64
}

// --- JSON access -----------------------------------------------------------

func dig(m map[string]any, path ...string) any {
	var cur any = m
	for _, p := range path {
		mm, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = mm[p]
	}
	return cur
}

func digStr(m map[string]any, path ...string) string {
	s, _ := dig(m, path...).(string)
	return s
}

func digNum(m map[string]any, path ...string) (float64, bool) {
	f, ok := dig(m, path...).(float64)
	return f, ok && !math.IsNaN(f) && !math.IsInf(f, 0)
}

func digBool(m map[string]any, path ...string) (bool, bool) {
	b, ok := dig(m, path...).(bool)
	return b, ok
}

// mergeResource merges a partial update into a resource: objects are
// merged recursively (updates often carry only the changed members of
// "color_temperature" or "dimming"), everything else is replaced; null is
// kept as null (unknown).
func mergeResource(dst, upd map[string]any) {
	for k, v := range upd {
		if um, ok := v.(map[string]any); ok {
			if dm, ok := dst[k].(map[string]any); ok {
				mergeResource(dm, um)
				continue
			}
		}
		dst[k] = v
	}
}

// rid returns the rid of a {"rid", "rtype"} reference.
func rid(v any) (id, typ string) {
	m, _ := v.(map[string]any)
	id, _ = m["rid"].(string)
	typ, _ = m["rtype"].(string)
	return
}

// --- names -----------------------------------------------------------------

func lowerLess(a, b string) bool {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la != lb {
		return la < lb
	}
	return a < b
}

var nonHex = regexp.MustCompile(`[^0-9a-f]`)

// normalizeIEEE: "00:17:88:01:0B:AA:BB:CC" -> "001788010baabbcc" (the form
// the Zigbee plugin uses, so the core recognizes the same device).
func normalizeIEEE(mac string) string {
	return nonHex.ReplaceAllString(strings.TrimPrefix(strings.ToLower(strings.TrimSpace(mac)), "0x"), "")
}

func roomDeviceID(roomID string) string { return "room:" + roomID }
func zoneDeviceID(zoneID string) string { return "zone:" + zoneID }

// groupDeviceID is the id of the pseudo device of a room or zone.
func groupDeviceID(typ, id string) string { return typ + ":" + id }

// splitGroupID reverses groupDeviceID for room: and zone: ids.
func splitGroupID(devID string) (typ, id string, ok bool) {
	for _, t := range []string{"room", "zone"} {
		if rest, found := strings.CutPrefix(devID, t+":"); found {
			return t, rest, true
		}
	}
	return "", "", false
}

// --- device mapping ----------------------------------------------------------

// services lists a device's service references of one type, in the device's
// order.
func (r resources) services(dev map[string]any, typ string) []string {
	var ids []string
	list, _ := dev["services"].([]any)
	for _, s := range list {
		if id, t := rid(s); t == typ && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// roomOf returns the id and name of the room a device belongs to.
func (r resources) roomOf(devID string) (id, name string) {
	var ids []string
	for k := range r["room"] {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	for _, rid0 := range ids {
		children, _ := r["room"][rid0]["children"].([]any)
		for _, c := range children {
			if cid, _ := rid(c); cid == devID {
				return rid0, digStr(r["room"][rid0], "metadata", "name")
			}
		}
	}
	return "", ""
}

// mapDevice (capability names in locale) turns a Hue device into a core device and the bindings of its
// capabilities. false: nothing to report (the bridge itself, devices
// without a mappable service).
func mapDevice(r resources, devID, locale string) (pluginsdk.Device, []binding, bool) {
	d := r["device"][devID]
	if d == nil {
		return pluginsdk.Device{}, nil, false
	}
	name := strings.TrimSpace(digStr(d, "metadata", "name"))
	if name == "" {
		name = devID
	}
	model := digStr(d, "product_data", "model_id")
	if model == "" {
		model = digStr(d, "product_data", "product_name")
	}
	dev := pluginsdk.Device{ExternalID: devID, Name: name, Manufacturer: digStr(d, "product_data", "manufacturer_name"), Model: model}
	_, dev.SuggestedArea = r.roomOf(devID)
	for _, zid := range r.services(d, "zigbee_connectivity") {
		if mac := normalizeIEEE(digStr(r["zigbee_connectivity"][zid], "mac_address")); mac != "" {
			dev.Identifiers = append(dev.Identifiers, pluginsdk.Identifier{Kind: "ieee", Value: mac})
		}
	}
	plug := digStr(d, "metadata", "archetype") == "plug" || digStr(d, "product_data", "product_archetype") == "plug"
	var binds []binding
	used := map[string]bool{}
	// add reports a capability; when a device has several services of one
	// kind each gets a number (in the order of the service ids, which is
	// stable), so keys and external IDs stay unique.
	add := func(c pluginsdk.Capability, b binding, n, of int) {
		if of > 1 {
			c.Key += fmt.Sprintf(".%d", n)
			c.Name += fmt.Sprintf(" %d", n)
		}
		if used[c.Key] { // e.g. two buttons with the same control_id
			c.Key += "." + b.ResID
		}
		used[c.Key] = true
		c.ExternalID, b.CapID = devID+"."+c.Key, devID+"."+c.Key
		b.Type = c.Type
		dev.Capabilities = append(dev.Capabilities, c)
		binds = append(binds, b)
	}
	sorted := func(typ string) []string {
		ids := r.services(d, typ)
		sort.Strings(ids)
		return ids
	}
	each := func(typ string, f func(id string, n, of int)) {
		ids := sorted(typ)
		for i, id := range ids {
			f(id, i+1, len(ids))
		}
	}
	each("light", func(id string, n, of int) {
		l := r["light"][id]
		if l == nil {
			return
		}
		if plug {
			add(pluginsdk.Capability{Key: "switch", Name: capName(locale, "switch"), Type: pluginsdk.TypeSwitch, DisplayHint: "outlet", ConfirmsState: true},
				binding{Kind: kindPlug, ResID: id}, n, of)
			return
		}
		add(lightCapability(l, locale), lightBinding(l, id), n, of)
		if values, v2 := effectValues(l); len(values) > 1 {
			add(effectCapability(values, locale), binding{Kind: kindEffect, ResID: id, V2: v2}, n, of)
		}
	})
	each("bridge", func(id string, n, of int) {
		add(pluginsdk.Capability{Key: "connection", Name: capName(locale, "connection"), Type: pluginsdk.TypeBinarySensor, DisplayHint: "connectivity"},
			binding{Kind: kindBridge, ResID: id}, n, of)
	})
	each("contact", func(id string, n, of int) {
		if r["contact"][id] == nil {
			return
		}
		add(pluginsdk.Capability{Key: "contact", Name: capName(locale, "contact"), Type: pluginsdk.TypeBinarySensor, DisplayHint: "door"},
			binding{Kind: kindContact, ResID: id}, n, of)
	})
	each("motion", func(id string, n, of int) {
		add(pluginsdk.Capability{Key: "motion", Name: capName(locale, "motion"), Type: pluginsdk.TypeBinarySensor, DisplayHint: "motion"},
			binding{Kind: kindMotion, ResID: id}, n, of)
	})
	each("temperature", func(id string, n, of int) {
		add(pluginsdk.Capability{Key: "temperature", Name: capName(locale, "temperature"), Type: pluginsdk.TypeSensor, DisplayHint: "temperature",
			Attributes: map[string]any{"unit": "°C"}}, binding{Kind: kindTemperature, ResID: id}, n, of)
	})
	each("light_level", func(id string, n, of int) {
		add(pluginsdk.Capability{Key: "light_level", Name: capName(locale, "light_level"), Type: pluginsdk.TypeSensor,
			Attributes: map[string]any{"unit": "lx"}}, binding{Kind: kindLightLevel, ResID: id}, n, of)
	})
	var powers []string // only device_power services that report a battery level
	for _, id := range sorted("device_power") {
		if _, ok := digNum(r["device_power"][id], "power_state", "battery_level"); ok {
			powers = append(powers, id)
		}
	}
	for i, id := range powers {
		add(pluginsdk.Capability{Key: "battery", Name: capName(locale, "battery"), Type: pluginsdk.TypeSensor, DisplayHint: "battery",
			Attributes: map[string]any{"unit": "%"}}, binding{Kind: kindBattery, ResID: id}, i+1, len(powers))
	}
	for _, id := range r.services(d, "button") { // keyed by control_id, which is unique per device
		n, ok := digNum(r["button"][id], "metadata", "control_id")
		if !ok {
			continue
		}
		c := int(n)
		add(pluginsdk.Capability{Key: fmt.Sprintf("button.%d", c), Name: fmt.Sprintf("%s %d", capName(locale, "button"), c), Type: pluginsdk.TypeEvent,
			Attributes: map[string]any{"events": []string{pluginsdk.EventPress, pluginsdk.EventDoublePress, pluginsdk.EventLongPress, pluginsdk.EventLongRelease}}},
			binding{Kind: kindButton, ResID: id, Control: c}, 1, 1)
	}
	if len(binds) == 0 {
		return pluginsdk.Device{}, nil, false
	}
	if digStr(d, "product_data", "software_version") != "" {
		add(pluginsdk.Capability{Key: "firmware", Name: capName(locale, "firmware"), Type: pluginsdk.TypeSensor, Diagnostic: true,
			Attributes: map[string]any{"report_on_change": true}}, binding{Kind: kindFirmware, ResID: devID}, 1, 1)
	}
	// Diagnostic capabilities (firmware) go last: the first capability gives the
	// device its icon, the others keep their order by ID.
	capLess := func(a, b pluginsdk.Capability) bool {
		if a.Diagnostic != b.Diagnostic {
			return !a.Diagnostic
		}
		return a.ExternalID < b.ExternalID
	}
	sort.SliceStable(dev.Capabilities, func(i, j int) bool { return capLess(dev.Capabilities[i], dev.Capabilities[j]) })
	diagnostic := map[string]bool{}
	for _, c := range dev.Capabilities {
		diagnostic[c.ExternalID] = c.Diagnostic
	}
	sort.SliceStable(binds, func(i, j int) bool {
		if diagnostic[binds[i].CapID] != diagnostic[binds[j].CapID] {
			return !diagnostic[binds[i].CapID]
		}
		return binds[i].CapID < binds[j].CapID
	})
	return dev, binds, true
}

func lightBinding(l map[string]any, id string) binding {
	b := binding{Kind: kindLight, ResID: id}
	b.HasDim = l["dimming"] != nil
	b.HasCT = l["color_temperature"] != nil
	b.HasXY = l["color"] != nil
	lo, okLo := digNum(l, "color_temperature", "mirek_schema", "mirek_minimum")
	hi, okHi := digNum(l, "color_temperature", "mirek_schema", "mirek_maximum")
	if okLo && okHi && lo > 0 && hi > lo {
		b.MirekLo, b.MirekHi = lo, hi
	}
	return b
}

func lightCapability(l map[string]any, locale string) pluginsdk.Capability {
	b := lightBinding(l, "")
	attrs := map[string]any{}
	var modes []string
	if b.HasCT {
		modes = append(modes, "color_temp")
		if b.MirekLo > 0 {
			attrs["min_kelvin"] = math.Round(1e6 / b.MirekHi)
			attrs["max_kelvin"] = math.Round(1e6 / b.MirekLo)
		}
	}
	if b.HasXY {
		modes = append(modes, "xy")
	}
	if len(modes) > 0 {
		attrs["color_modes"] = modes
	}
	c := pluginsdk.Capability{Key: "light", Name: capName(locale, "light"), Type: pluginsdk.TypeLight, ConfirmsState: true}
	if len(attrs) > 0 {
		c.Attributes = attrs
	}
	return c
}

// sceneNames returns the names of a room's or zone's scenes (typ "room" or
// "zone"), sorted by name, without duplicates, and name -> scene id (the
// lowest id of equally named scenes).
func (r resources) sceneNames(typ, groupID string) ([]string, map[string]string) {
	var ids []string
	for id := range r["scene"] {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	byName := map[string]string{}
	var names []string
	for _, id := range ids {
		s := r["scene"][id]
		if gid, t := rid(s["group"]); gid != groupID || t != typ {
			continue
		}
		n := strings.TrimSpace(digStr(s, "metadata", "name"))
		if n == "" {
			continue
		}
		if _, dup := byName[n]; !dup {
			byName[n] = id
			names = append(names, n)
		}
	}
	sort.Slice(names, func(i, j int) bool { return lowerLess(names[i], names[j]) })
	return names, byName
}

// groupedLight returns the grouped_light service of a room or zone ("" if
// the bridge reports none).
func (r resources) groupedLight(group map[string]any) string {
	for _, id := range r.services(group, "grouped_light") {
		if r["grouped_light"][id] != nil {
			return id
		}
	}
	return ""
}

// mapRoom is mapGroup for a room.
func mapRoom(r resources, roomID, locale string) (pluginsdk.Device, []binding, bool) {
	return mapGroup(r, "room", roomID, locale)
}

// mapGroup is the pseudo device of a room or zone: one light for the whole
// group (grouped_light: on and brightness) and one select with its scenes.
// The ids "room:<id>" and capability keys "scene" are what earlier versions
// reported, so existing devices stay the same. false: no such group, or
// neither scenes nor a grouped light.
func mapGroup(r resources, typ, groupID, locale string) (pluginsdk.Device, []binding, bool) {
	group := r[typ][groupID]
	if group == nil {
		return pluginsdk.Device{}, nil, false
	}
	names, _ := r.sceneNames(typ, groupID)
	gl := r.groupedLight(group)
	if len(names) == 0 && gl == "" {
		return pluginsdk.Device{}, nil, false
	}
	name := strings.TrimSpace(digStr(group, "metadata", "name"))
	if name == "" {
		name = groupID
	}
	id := groupDeviceID(typ, groupID)
	model := "Hue room"
	if typ == "zone" {
		model = "Hue zone"
	}
	dev := pluginsdk.Device{ExternalID: id, Name: name, Manufacturer: "Signify", Model: model}
	if typ == "room" {
		dev.SuggestedArea = name // a zone is no area of the home
	}
	var binds []binding
	if gl != "" {
		capID := id + ".light"
		hasDim := r["grouped_light"][gl]["dimming"] != nil
		dev.Capabilities = append(dev.Capabilities, pluginsdk.Capability{ExternalID: capID, Key: "light", Name: capName(locale, "group"),
			Type: pluginsdk.TypeLight, ConfirmsState: true})
		binds = append(binds, binding{CapID: capID, Type: pluginsdk.TypeLight, Kind: kindGroup, ResID: gl, HasDim: hasDim})
	}
	if len(names) > 0 {
		capID := id + ".scene"
		dev.Capabilities = append(dev.Capabilities, pluginsdk.Capability{ExternalID: capID, Key: "scene", Name: capName(locale, "scene"), Type: pluginsdk.TypeSelect,
			ConfirmsState: true, Attributes: map[string]any{"options": names}})
		binds = append(binds, binding{CapID: capID, Type: pluginsdk.TypeSelect, Kind: kindScene, Room: groupID, Group: typ})
	}
	return dev, binds, true
}

// --- effects ---------------------------------------------------------------------

// effectValues lists the effects a light offers (effects_v2 first, then the
// legacy effects); no_effect comes first, the rest sorted. v2 says which API
// the values belong to.
func effectValues(l map[string]any) (values []string, v2 bool) {
	raw, _ := dig(l, "effects_v2", "action", "effect_values").([]any)
	v2 = raw != nil
	if !v2 {
		raw, _ = dig(l, "effects", "effect_values").([]any)
	}
	seen := map[string]bool{}
	var rest []string
	for _, v := range raw {
		if e, _ := v.(string); e != "" && !seen[e] {
			seen[e] = true
			if e != "no_effect" {
				rest = append(rest, e)
			}
		}
	}
	if len(rest) == 0 {
		return nil, v2
	}
	sort.Strings(rest)
	return append([]string{"no_effect"}, rest...), v2
}

var effectLabelsDE = map[string]string{"no_effect": "Kein Effekt", "candle": "Kerze", "fire": "Feuer", "prism": "Prisma", "sparkle": "Funkeln",
	"opal": "Opal", "glisten": "Glitzern", "underwater": "Unterwasser", "cosmos": "Kosmos", "sunbeam": "Sonnenstrahl", "enchant": "Zauber",
	"sunrise": "Sonnenaufgang", "sunset": "Sonnenuntergang"}

var effectLabelsEN = map[string]string{"no_effect": "No effect", "candle": "Candle", "fire": "Fire", "prism": "Prism", "sparkle": "Sparkle",
	"opal": "Opal", "glisten": "Glisten", "underwater": "Underwater", "cosmos": "Cosmos", "sunbeam": "Sunbeam", "enchant": "Enchant",
	"sunrise": "Sunrise", "sunset": "Sunset"}

func effectCapability(values []string, locale string) pluginsdk.Capability {
	table := effectLabelsDE
	if normalizeLocale(locale) == "en" {
		table = effectLabelsEN
	}
	labels := map[string]string{}
	for _, v := range values {
		if l, ok := table[v]; ok {
			labels[v] = l
		}
	}
	return pluginsdk.Capability{Key: "effect", Name: capName(locale, "effect"), Type: pluginsdk.TypeSelect, ConfirmsState: true,
		Attributes: map[string]any{"options": values, "value_labels": labels}}
}

// --- state mapping -------------------------------------------------------------

// lux converts Hue's light level (10000 * log10(lux) + 1) to lux.
func lux(level float64) float64 {
	return math.Round(math.Pow(10, (level-1)/10000)*10) / 10
}

// firstNum returns the first known number of the paths; valid names the
// "…_valid" flag next to the first path (false means unknown).
func firstNum(m map[string]any, valid []string, paths ...[]string) (float64, bool) {
	if len(valid) > 0 {
		if v, ok := digBool(m, valid...); ok && !v {
			return 0, false
		}
	}
	for _, p := range paths {
		if f, ok := digNum(m, p...); ok {
			return f, true
		}
	}
	return 0, false
}

// state translates the resources into the capability's state keys
// (pluginsdk "State keys"). Unknown values are left out, so an unknown state
// is the empty object.
func (b binding) state(r resources, memo *cmdMemo) map[string]any {
	st := map[string]any{}
	switch b.Kind {
	case kindPlug:
		if v, ok := digBool(r["light"][b.ResID], "on", "on"); ok {
			st["on"] = v
		}
	case kindLight:
		b.lightState(r["light"][b.ResID], memo, st)
	case kindGroup:
		b.lightState(r["grouped_light"][b.ResID], memo, st)
	case kindContact:
		switch digStr(r["contact"][b.ResID], "contact_report", "state") {
		case "no_contact":
			st["on"] = true // open
		case "contact":
			st["on"] = false
		}
	case kindEffect:
		l := r["light"][b.ResID]
		e := digStr(l, "effects", "status")
		if b.V2 {
			e = digStr(l, "effects_v2", "status", "effect")
		}
		if e != "" {
			st["option"] = e
		}
	case kindMotion:
		m := r["motion"][b.ResID]
		if m == nil {
			break
		}
		if v, ok := digBool(m, "motion", "motion_valid"); ok && !v {
			break
		}
		if v, ok := digBool(m, "motion", "motion"); ok {
			st["on"] = v
		} else if v, ok := digBool(m, "motion", "motion_report", "motion"); ok {
			st["on"] = v
		}
	case kindTemperature:
		if f, ok := firstNum(r["temperature"][b.ResID], []string{"temperature", "temperature_valid"},
			[]string{"temperature", "temperature"}, []string{"temperature", "temperature_report", "temperature"}); ok {
			st["value"] = f
		}
	case kindLightLevel:
		if f, ok := firstNum(r["light_level"][b.ResID], []string{"light", "light_level_valid"},
			[]string{"light", "light_level"}, []string{"light", "light_level_report", "light_level"}); ok {
			st["value"] = lux(f)
		}
	case kindFirmware:
		if v := digStr(r["device"][b.ResID], "product_data", "software_version"); v != "" {
			st["value"] = v
		}
	case kindBattery:
		if f, ok := digNum(r["device_power"][b.ResID], "power_state", "battery_level"); ok {
			st["value"] = f
		}
	case kindScene:
		names, byName := r.sceneNames(b.Group, b.Room)
		for _, n := range names {
			if a := digStr(r["scene"][byName[n]], "status", "active"); a != "" && a != "inactive" {
				st["option"] = n
				break
			}
		}
	}
	return st
}

func (b binding) lightState(l map[string]any, memo *cmdMemo, st map[string]any) {
	if l == nil {
		return
	}
	if v, ok := digBool(l, "on", "on"); ok {
		st["on"] = v
	}
	if f, ok := digNum(l, "dimming", "brightness"); ok {
		v := math.Round(f)
		if memo != nil && memo.brightness != nil {
			if math.Abs(f-*memo.brightness) <= 1 {
				v = *memo.brightness
			} else {
				memo.brightness = nil // changed elsewhere since: the memo is spent
			}
		}
		st["brightness"] = v
	}
	if valid, ok := digBool(l, "color_temperature", "mirek_valid"); !ok || valid {
		if mirek, ok := digNum(l, "color_temperature", "mirek"); ok && mirek > 0 {
			k := math.Round(1e6 / mirek)
			if memo != nil && memo.kelvin != nil {
				if mirek == memo.mirek {
					k = *memo.kelvin
				} else {
					memo.kelvin = nil
				}
			}
			st["color_temp"] = k
		}
	}
	x, okx := digNum(l, "color", "xy", "x")
	y, oky := digNum(l, "color", "xy", "y")
	if okx && oky && y > 0 {
		hex := pluginutil.XYToHex(x, y)
		if memo != nil && memo.hex != "" {
			if math.Abs(x-memo.x) < xyTolerance && math.Abs(y-memo.y) < xyTolerance {
				hex = memo.hex
			} else {
				memo.hex = ""
			}
		}
		st["color"] = hex
	}
}

// buttonEvent returns the last event of a button resource ("" if none).
func buttonEvent(btn map[string]any) string {
	if e := digStr(btn, "button", "button_report", "event"); e != "" {
		return e
	}
	return digStr(btn, "button", "last_event")
}

// mapButtonEvent translates a Hue button event to the unified event name;
// false: not reported (initial_press: the press is reported on release;
// repeat: sent every 0.5 s while held). Unknown events pass through.
func mapButtonEvent(ev string) (string, bool) {
	switch ev {
	case "", "initial_press", "repeat":
		return "", false
	case "short_release":
		return pluginsdk.EventPress, true
	case "double_short_release":
		return pluginsdk.EventDoublePress, true
	case "long_press":
		return pluginsdk.EventLongPress, true
	case "long_release":
		return pluginsdk.EventLongRelease, true
	}
	return ev, true
}

const xyTolerance = 0.01
