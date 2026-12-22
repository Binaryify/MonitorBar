package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/binaryify/MonitorBar/locales"
)

func TestAppearanceMenuPersistsAndRepaints(t *testing.T) {
	p, _ := testPanel(t)
	p.s.prefs.path = filepath.Join(t.TempDir(), "settings.json")
	tt := newTester(p)
	for _, choice := range []struct{ label, id string }{
		{locales.ThemeLight(), "light"}, {locales.ThemeDark(), "dark"},
		{locales.ThemeSystem(), "system"},
	} {
		if err := tt.Click(locales.MenuMore()); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem(locales.MenuTheme(), choice.label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		data, err := os.ReadFile(p.s.prefs.path)
		if err != nil {
			t.Fatal(err)
		}
		var saved settings
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		if saved.Theme != choice.id || p.s.theme().Dark != (choice.id == "dark") {
			t.Fatalf("theme was not applied and saved: %+v", saved.Theme)
		}
		r, _, _, _ := tt.Image().At(20, 25).RGBA()
		if (r > 32767) != (choice.id != "dark") {
			t.Fatalf("panel background did not repaint for %s", choice.id)
		}
	}
}

func TestSystemAppearanceChangesAndManualOverride(t *testing.T) {
	p, _ := testPanel(t)
	p.s.prefs.Theme = "system"
	tt := newTester(p)
	for _, dark := range []bool{true, false, true} {
		p.s.systemDark = dark
		tt.Frame()
		r, _, _, _ := tt.Image().At(20, 25).RGBA()
		if (r < 32767) != dark {
			t.Fatalf("system change to dark=%v did not repaint", dark)
		}
	}
	p.s.prefs.Theme = "light"
	if p.s.theme().Dark {
		t.Fatal("system dark appearance overrode explicit light choice")
	}
}
