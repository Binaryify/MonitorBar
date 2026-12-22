package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/binaryify/MonitorBar/internal/display"
	"github.com/binaryify/MonitorBar/internal/mitv"
)

// twoDisplays is the test panel with a second display, a Dell reached by
// neither the LAN nor DDC/CI, and records the gamma each display was given.
func twoDisplays(t *testing.T) (*panel, map[string][2]float64) {
	t.Helper()
	p, _ := testPanel(t)
	s := p.s
	gammas := map[string][2]float64{}
	s.setGamma = func(b, w float64) error { gammas[s.monitor.Key] = [2]float64{b, w}; return nil }
	dell := &output{monitor: display.Monitor{Key: "dell", Name: "DELL U2723QE"}, soft: 100, lastBuiltin: -1}
	s.outputs = append(s.outputs, dell)
	return p, gammas
}

// Each display keeps its own picture; the switcher shows the one chosen.
func TestDisplaysApart(t *testing.T) {
	p, gammas := twoDisplays(t)
	s := p.s
	tt := newTester(p)
	if !tt.HasText("DELL U2723QE") || !tt.HasText("同步") {
		t.Fatalf("no switcher in %q", tt.Texts())
	}
	if err := tt.Click("DELL U2723QE"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.monitor.Key != "dell" || s.prefs.Display != "dell" {
		t.Fatalf("shows %q, kept %q", s.monitor.Key, s.prefs.Display)
	}
	if tt.HasText("HDMI1") || tt.HasText("显示器音量") {
		t.Error("the Dell shows the inputs and volume of the Mi Monitor")
	}
	if err := tt.Click("夜间"); err != nil {
		t.Fatal(err)
	}
	if gammas["dell"] != [2]float64{0.3, 0.55} {
		t.Errorf("the Dell's gamma %v", gammas["dell"])
	}
	if _, touched := gammas["mi"]; touched || s.outputs[0].soft != 100 {
		t.Errorf("the scene reached the Mi Monitor: gamma %v, brightness %v", gammas["mi"], s.outputs[0].soft)
	}

	// Each is kept by its key.
	s.prefs.path = filepath.Join(t.TempDir(), "settings.json")
	s.dirty = true
	s.save()
	if d := s.prefs.Displays["dell"]; d == nil || d.SoftBrightness != 30 || d.Warmth != 55 {
		t.Errorf("the Dell's settings %+v", d)
	}
	if d := s.prefs.Displays["mi"]; d == nil || d.SoftBrightness != 100 || s.prefs.SoftBrightness != 100 {
		t.Errorf("the Mi Monitor's settings %+v, the first display's %v", d, s.prefs.SoftBrightness)
	}
}

// In sync, the picture, the volume and the input change on every display
// that has them.
func TestDisplaysInSync(t *testing.T) {
	p, gammas := twoDisplays(t)
	s := p.s
	second := &output{monitor: display.Monitor{Key: "mi2", Name: "Mi Monitor"}, soft: 100, lastBuiltin: -1,
		link: mitv.New("192.0.2.2"), inputs: s.inputs, volume: 40, hasVolume: true, deviceVolume: 40}
	s.outputs = append(s.outputs, second)
	tt := newTester(p)
	for _, want := range []string{"Mi Monitor 1", "Mi Monitor 3", "DELL U2723QE"} {
		if !tt.HasText(want) {
			t.Errorf("switcher: missing %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("同步"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("阅读"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"mi", "dell", "mi2"} {
		if gammas[key] != [2]float64{0.55, 0.25} {
			t.Errorf("%s: gamma %v, want the reading scene", key, gammas[key])
		}
	}
	if err := tt.Click("DP"); err != nil {
		t.Fatal(err)
	}
	if s.outputs[0].input != 29 || second.input != 29 || s.outputs[1].input != 0 {
		t.Errorf("inputs %d %d %d, want DP on both Mi Monitors", s.outputs[0].input, s.outputs[1].input, second.input)
	}
	s.toggleMute()
	if s.outputs[0].volume != 0 || second.volume != 0 || second.unmuted != 40 {
		t.Errorf("muted: %v and %v (back to %v)", s.outputs[0].volume, second.volume, second.unmuted)
	}
	s.toggleMute()
	if s.outputs[0].volume != 80 || second.volume != 40 {
		t.Errorf("unmuted: %v and %v", s.outputs[0].volume, second.volume)
	}
}

// The monitors found on the LAN pair as last time, then in turn, Xiaomi's
// displays first; choosing one for a display gives the other display the
// one it had.
func TestPairLinks(t *testing.T) {
	p, _ := twoDisplays(t)
	s := p.s
	dell, mi := s.outputs[1], s.outputs[0]
	s.outputs = []*output{dell, mi} // the Dell first, as macOS may list them
	mi.link, mi.inputs = nil, nil
	second := &output{monitor: display.Monitor{Key: "mi2", Name: "Redmi 27"}, soft: 100, lastBuiltin: -1}
	s.outputs = append(s.outputs, second)
	lm := func(host string) lanMonitor {
		return lanMonitor{link: mitv.New(host), name: "Xiaomi 显示器", sources: []mitv.Source{{ID: 29, Name: "DP"}}, volume: 10, hasVolume: true}
	}
	s.lan = []lanMonitor{lm("192.0.2.10"), lm("192.0.2.11")}
	s.prefs.display("mi2").NetworkHost = "192.0.2.11"
	s.pairLinks()
	host := func(o *output) string {
		if o.link == nil {
			return ""
		}
		return o.link.Host
	}
	if host(dell) != "" || host(mi) != "192.0.2.10" || host(second) != "192.0.2.11" {
		t.Fatalf("paired: dell %q, mi %q, redmi %q", host(dell), host(mi), host(second))
	}
	if !mi.hasVolume || mi.volume != 10 || len(mi.inputs) != 1 {
		t.Errorf("the Mi Monitor's remote: volume %v %v, inputs %v", mi.hasVolume, mi.volume, mi.inputs)
	}

	s.showDisplay(mi)
	s.chooseLink("192.0.2.11")
	if host(mi) != "192.0.2.11" || host(second) != "192.0.2.10" {
		t.Errorf("after choosing: mi %q, redmi %q; want them swapped", host(mi), host(second))
	}
	s.chooseLink("")
	if host(mi) != "" || host(second) != "192.0.2.10" || s.prefs.display("mi").NetworkHost != noLink {
		t.Errorf("after choosing none: mi %q, redmi %q, kept %q", host(mi), host(second), s.prefs.display("mi").NetworkHost)
	}
	s.pairLinks() // as at the next launch: the choice of none stays
	if host(mi) != "" || host(second) != "192.0.2.10" {
		t.Errorf("paired again: mi %q, redmi %q", host(mi), host(second))
	}
}

// A display seen for the first time starts from the settings of the one
// MonitorBar managed before, and the first keeps its LAN remote.
func TestFirstDisplayKeepsOldSettings(t *testing.T) {
	p, _ := testPanel(t)
	s := p.s
	s.prefs.SoftBrightness, s.prefs.Warmth, s.prefs.NetworkHost = 60, 20, "192.0.2.1"
	if d := s.prefs.display("new"); d.SoftBrightness != 60 || d.Warmth != 20 {
		t.Errorf("a new display's settings %+v", d)
	}
	if s.savedHost(s.outputs[0]) != "192.0.2.1" {
		t.Errorf("the first display's host %q", s.savedHost(s.outputs[0]))
	}
}

// A temporarily empty capabilities reply after power cycling must not
// remove the inputs and their shortcut rows from a known display.
func TestDDCInputsSurviveEmptyCapabilities(t *testing.T) {
	p, _ := testPanel(t)
	s := p.s
	s.link, s.inputs = nil, nil
	s.ddc = &display.DDC{} // applyDDC consumes readings without hardware I/O
	inputs := []mitv.Source{{ID: 15, Name: "DP"}, {ID: 17, Name: "HDMI 1"}}
	s.applyDDC(ddcReading{inputs: inputs})
	s.applyDDC(ddcReading{values: map[byte][2]int{display.VCPInput: {15, 19}}})
	if len(s.sources()) != 2 || s.input != 15 {
		t.Fatalf("lost inputs after empty capabilities: %v, selected %d", s.sources(), s.input)
	}
	if got := len(s.panelShortcuts()); got != len(shortcuts)+2 {
		t.Fatalf("shortcut rows: %d, want %d", got, len(shortcuts)+2)
	}
	s.ddc = nil
	s.applyDDC(ddcReading{})
	if len(s.sources()) != 2 || len(s.panelShortcuts()) != len(shortcuts)+2 {
		t.Fatal("a failed DDC connection removed known inputs and shortcuts")
	}
	s.ddc = &display.DDC{}
	// A successful read still replaces the list, rather than accumulating ports.
	s.applyDDC(ddcReading{inputs: inputs[:1]})
	if len(s.sources()) != 1 {
		t.Fatal("did not update inputs after a successful read")
	}
}

// Both displays expose the same ports, but each shortcut targets a different
// port on each display. Resolution must not depend on port ordering.
func TestSharedInputShortcut(t *testing.T) {
	p, _ := twoDisplays(t)
	s := p.s
	for i, o := range s.outputs {
		s.on(o, func() {
			s.link = nil
			s.ddcInputs = []mitv.Source{{ID: 15, Name: "DP"}, {ID: 17, Name: "HDMI1"}}
			s.setKeys(s.inputShortcut(s.ddcInputs[i]).id, "Ctrl+W")
			s.setKeys(s.inputShortcut(s.ddcInputs[1-i]).id, "Ctrl+M")
		})
	}
	bindings := map[string]shortcut{}
	for _, sc := range s.boundShortcuts() {
		keys := s.prefs.keys(sc)
		if keys == "" {
			continue
		}
		if _, exists := bindings[keys]; exists {
			t.Fatalf("duplicate registration for %s", keys)
		}
		bindings[keys] = sc
	}
	for i, o := range s.outputs {
		s.on(o, func() {
			for _, tc := range []struct {
				keys string
				want int
			}{{"Ctrl+W", s.ddcInputs[i].ID}, {"Ctrl+M", s.ddcInputs[1-i].ID}} {
				src, ok := s.inputForShortcut(tc.keys)
				if !ok || src.ID != tc.want {
					t.Fatalf("display %d: %s resolved to %+v, %v", i, tc.keys, src, ok)
				}
			}
		})
	}
	// Offline cached inputs remain available to configure, but a shortcut
	// must leave the selected input untouched and explain why it failed.
	for _, sync := range []bool{false, true} {
		s.prefs.SyncDisplays = sync
		s.notice = ""
		bindings["Ctrl+W"].run(s)
		if s.notice == "" {
			t.Fatal("missing offline feedback")
		}
		for _, o := range s.outputs {
			if o.input != 0 {
				t.Fatal("offline shortcut changed selection")
			}
		}
	}
}

func TestAmbiguousLegacyInputShortcut(t *testing.T) {
	p, _ := twoDisplays(t)
	s := p.s
	s.prefs.Shortcuts = map[string]string{"input-15": "Ctrl+W", "input-17": "Ctrl+W"}
	for _, o := range s.outputs {
		o.link = nil
		o.ddcInputs = []mitv.Source{{ID: 15, Name: "DP"}, {ID: 17, Name: "HDMI1"}}
	}
	if _, ok := s.inputForShortcut("Ctrl+W"); ok || s.notice == "" {
		t.Fatal("ambiguous legacy binding guessed a target")
	}
	s.setKeys(s.inputShortcut(s.ddcInputs[1]).id, "Ctrl+W")
	if src, ok := s.inputForShortcut("Ctrl+W"); !ok || src.ID != 17 {
		t.Fatal("recording did not resolve ambiguity")
	}
	s.on(s.outputs[1], func() {
		if _, ok := s.inputForShortcut("Ctrl+W"); ok {
			t.Fatal("recording changed another display's mapping")
		}
	})
	s.setKeys(s.inputShortcut(s.ddcInputs[1]).id, "")
	if _, ok := s.inputForShortcut("Ctrl+W"); ok {
		t.Fatal("cleared keys fell back to a legacy binding")
	}
}

func TestDDCInputsSurviveReconnectAndRestart(t *testing.T) {
	p, _ := testPanel(t)
	s := p.s
	m := display.Monitor{Key: "pg", Name: "PG27UQR"}
	s.output = s.newOutput(m)
	s.outputs = []*output{s.output}
	s.ddc = &display.DDC{}
	s.prefs.Shortcuts = map[string]string{"input-15": "Ctrl+W", "input-17": "Ctrl+M"}
	s.applyDDC(ddcReading{inputs: []mitv.Source{{ID: 15, Name: "DP"}, {ID: 17, Name: "HDMI 1"}}})
	if !s.ddcInputsRead {
		t.Fatal("successful capability read was not recorded")
	}
	s.prefs.path = filepath.Join(t.TempDir(), "settings.json")
	s.save()
	data, err := os.ReadFile(s.prefs.path)
	if err != nil {
		t.Fatal(err)
	}
	for _, restart := range []bool{false, true} {
		if restart {
			s.prefs = &settings{}
			if err := json.Unmarshal(data, s.prefs); err != nil {
				t.Fatal(err)
			}
		}
		s.output = s.newOutput(m)
		s.outputs = []*output{s.output}
		s.applyDDC(ddcReading{}) // reconnect's first probe fails
		if len(s.panelShortcuts()) != len(shortcuts)+2 || s.ddcInputsRead {
			t.Fatalf("restart=%v: shortcuts lost or cached inputs treated as a fresh read", restart)
		}
		if s.sources()[0].Name != "DP" || s.sources()[1].Name != "HDMI 1" {
			t.Fatalf("wrong restored input labels: %v", s.sources())
		}
		for _, sc := range s.panelShortcuts()[len(shortcuts):] {
			if s.prefs.keys(sc) == "" {
				t.Fatalf("lost keys for %s", sc.id)
			}
		}
		if len(s.newOutput(display.Monitor{Key: "other"}).ddcInputs) != 0 {
			t.Fatal("input cache leaked to another display")
		}
	}
}

// Opening the panel looks again for the DDC/CI of a display known to answer
// it, and leaves alone those that never did.
func TestRefreshDDCProbesKnownDisplaysOnly(t *testing.T) {
	p, _ := testPanel(t)
	s := p.s
	s.refreshDDC()
	if s.probingDDC {
		t.Error("probed a display without DDC/CI")
	}
	s.ddcInputs = []mitv.Source{{ID: 15, Name: "DP"}}
	s.refreshDDC()
	if !s.probingDDC {
		t.Error("did not probe a display that answered before")
	}
}
