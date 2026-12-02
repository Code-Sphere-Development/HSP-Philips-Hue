package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// The core validates the manifest itself (make check runs market pack).
// These tests check what market pack does not: the admin-only declarations
// and the page texts and script.

func readTexts(t *testing.T) map[string]map[string]string {
	t.Helper()
	texts := map[string]map[string]string{}
	for _, lang := range []string{"de", "en"} {
		b, err := os.ReadFile(filepath.Join("plugin", "i18n", lang+".json"))
		if err != nil {
			t.Fatal(err)
		}
		tx := map[string]string{}
		if err := json.Unmarshal(b, &tx); err != nil {
			t.Fatal(err)
		}
		texts[lang] = tx
	}
	return texts
}

// TestManifestAdminOnly: the page and every action are admin-only (they
// pair, unpair or reveal bridges), and the expected actions are declared.
func TestManifestAdminOnly(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("plugin", "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ID         string `yaml:"id"`
		Executable string `yaml:"executable"`
		Builtin    bool   `yaml:"builtin"`
		Needs      []any  `yaml:"needs"`
		UI         struct {
			Pages []struct {
				ID      string `yaml:"id"`
				Element string `yaml:"element"`
				Min     string `yaml:"min"`
			} `yaml:"pages"`
			Actions []struct {
				ID  string `yaml:"id"`
				Min string `yaml:"min"`
			} `yaml:"actions"`
		} `yaml:"ui"`
	}
	if err := yaml.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	if m.ID != "hue" || m.Builtin || m.Executable != "plugin-hue" || len(m.Needs) != 0 {
		t.Errorf("manifest = %+v", m)
	}
	// The overview and the pairing page of the "Gerät hinzufügen" dialog, both admin only.
	if len(m.UI.Pages) != 2 || m.UI.Pages[0].ID != "hue" || m.UI.Pages[0].Element != "hue-page" ||
		m.UI.Pages[1].ID != "pair" || m.UI.Pages[1].Element != "hue-pair-page" {
		t.Errorf("pages = %+v", m.UI.Pages)
	}
	for _, p := range m.UI.Pages {
		if p.Min != "admin" {
			t.Errorf("page %s: min %q, want admin", p.ID, p.Min)
		}
	}
	got := map[string]bool{}
	for _, a := range m.UI.Actions {
		got[a.ID] = true
		if a.Min != "admin" {
			t.Errorf("action %s: min %q, want admin", a.ID, a.Min)
		}
	}
	for _, want := range []string{"discover", "pair", "status", "unpair"} {
		if !got[want] {
			t.Errorf("action %s missing", want)
		}
	}
}

// TestPageTextsComplete: the page script only uses texts that exist in
// German and English (also the error codes the plugin can send), both
// languages have the same keys, and the script builds no HTML strings.
func TestPageTextsComplete(t *testing.T) {
	texts := readTexts(t)
	for k := range texts["de"] {
		if texts["en"][k] == "" {
			t.Errorf("en lacks %s", k)
		}
	}
	for k := range texts["en"] {
		if texts["de"][k] == "" {
			t.Errorf("de lacks %s", k)
		}
	}
	b, err := os.ReadFile(filepath.Join("plugin", "ui", "hue-page.js"))
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, k := range regexp.MustCompile("['`](hue\\.[A-Za-z0-9_.]*[A-Za-z0-9_])['`]").FindAllStringSubmatch(js, -1) {
		for lang, tx := range texts {
			if tx[k[1]] == "" {
				t.Errorf("hue-page.js uses %s: no %s text", k[1], lang)
			}
		}
	}
	// the error codes the plugin reports in the pairing status and actions
	for _, code := range []string{"link_button_not_pressed", "bridge_unreachable", "certificate_mismatch", "not_a_hue_bridge", "save_failed", "invalid_args", "discovery_failed"} {
		for lang, tx := range texts {
			if tx["hue.err."+code] == "" {
				t.Errorf("no %s text for hue.err.%s", lang, code)
			}
		}
	}
	for _, bad := range []string{"innerHTML", "outerHTML", "insertAdjacentHTML", "document.write", "import "} {
		if strings.Contains(js, bad) {
			t.Errorf("hue-page.js contains %q", bad)
		}
	}
}

// The page runs in a sandboxed iframe (allow-scripts only, opaque origin):
// no form submit, no window.top, no fetch except the guarded text fallback,
// texts from window.smarthome.t first, actions only via pluginAction.
func TestPageWorksInSandbox(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("plugin", "ui", "hue-page.js"))
	if err != nil {
		t.Fatal(err)
	}
	js := string(b)
	for _, bad := range []string{"createElement('form'", "el('form'", "addEventListener('submit'", "window.top", "window.parent", "parent.", "XMLHttpRequest", "localStorage", "document.cookie", "/api/v1/admin/plugins/${PLUGIN_ID}/actions"} {
		if strings.Contains(js, bad) {
			t.Errorf("page uses %q, which does not work in the sandbox", bad)
		}
	}
	if n := strings.Count(js, "fetch("); n != 1 || !strings.Contains(js, "window.origin === 'null'") {
		t.Errorf("%d fetch calls, the only one must be the text fallback guarded against the sandbox", n)
	}
	if i, j := strings.Index(js, "window.smarthome.t"), strings.Index(js, "texts[key]"); i < 0 || j < 0 || i > j {
		t.Error("window.smarthome.t must be asked before the fallback texts")
	}
	if !strings.Contains(js, "type: 'button'") || !strings.Contains(js, "ev.key === 'Enter'") {
		t.Error("buttons must be type=button and Enter handled by hand")
	}
	if !strings.Contains(js, "window.smarthome.pluginAction(") {
		t.Error("actions must go through window.smarthome.pluginAction")
	}
	declared := map[string]bool{"discover": true, "pair": true, "status": true, "unpair": true}
	calls := regexp.MustCompile(`call\('(\w+)'`).FindAllStringSubmatch(js, -1)
	if len(calls) == 0 {
		t.Error("no actions called")
	}
	for _, c := range calls {
		if !declared[c[1]] {
			t.Errorf("page calls action %q, which the manifest does not declare", c[1])
		}
	}
}

// Both files hold exactly the keys the page and the plugin use: keys of the
// page are found in the script, the rest must belong to the dynamic groups
// (error codes, config fields, enum labels of the plugin).
func TestPageTextKeysBothWays(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("plugin", "ui", "hue-page.js"))
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	for _, m := range regexp.MustCompile("['`](hue\\.[A-Za-z0-9_.]*[A-Za-z0-9_])['`]").FindAllStringSubmatch(string(b), -1) {
		used[m[1]] = true
	}
	for lang, tx := range readTexts(t) {
		for k := range tx {
			dynamic := strings.HasPrefix(k, "hue.err.") || strings.HasPrefix(k, "hue.config.") || k == "hue.title"
			if !used[k] && !dynamic {
				t.Errorf("%s: key %s is not used by the page", lang, k)
			}
		}
	}
}
