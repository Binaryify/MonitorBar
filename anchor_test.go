package main

import (
	"github.com/egoist/mygo"
	"testing"
)

func TestPanelAnchorUsesIconGeometry(t *testing.T) {
	area := mygo.Rectangle{X: 0, Y: 30, Width: 1920, Height: 1050}
	icon := mygo.Rectangle{X: 1040, Y: 0, Width: 16, Height: 30}
	for _, height := range []int{600, 800} {
		win := anchoredPanelBounds(icon, area, panelWidth, height)
		if win.X+win.Width/2 != icon.X+icon.Width/2 || win.Y != 30 {
			t.Fatalf("panel not centered on the icon: %+v", win)
		}
	}
	// A portrait secondary display can have a negative origin. The popup
	// must stay on that display even when the icon is close to its edge.
	area = mygo.Rectangle{X: -1080, Y: -300, Width: 1080, Height: 1920}
	icon = mygo.Rectangle{X: -30, Y: -330, Width: 16, Height: 30}
	win := anchoredPanelBounds(icon, area, panelWidth, 800)
	if win.X < area.X || win.X+win.Width > 0 || win.Y != area.Y {
		t.Fatalf("panel outside secondary display: %+v", win)
	}
}
