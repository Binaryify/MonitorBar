package main

import (
	"encoding/json"
	"testing"
)

func TestInputMirroringDefaults(t *testing.T) {
	var s settings
	if err := json.Unmarshal([]byte(`{"displays":{"external":{"softBrightness":75}}}`), &s); err != nil {
		t.Fatal(err)
	}
	d := s.display("external")
	if s.InputMirroring || d.InputMirroring {
		t.Error("input mirroring is on by default")
	}
	if d.macInput() != 0x11 || d.winInput() != 0x12 {
		t.Errorf("inputs %#x and %#x by default", d.macInput(), d.winInput())
	}
}
