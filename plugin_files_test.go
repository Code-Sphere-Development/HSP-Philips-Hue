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
