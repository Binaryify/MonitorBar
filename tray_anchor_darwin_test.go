//go:build darwin

package main

import (
	"github.com/egoist/mygo"
	"testing"
)

func TestTrayAnchorIndependentOfClickPosition(t *testing.T) {
	for _, origin := range []trayPoint{{1000, 0}, {-800, -300}, {2000, 400}} {
		for _, local := range []trayPoint{{1, 5}, {15, 15}, {29, 25}} {
			screen := trayPoint{origin.X + local.X, origin.Y + 30 - local.Y}
			got := trayAnchorFromEvent(trayRect{7, 7, 16, 16}, trayRect{0, 0, 30, 30}, local, screen)
			want := mygo.Rectangle{X: int(origin.X) + 7, Y: int(origin.Y), Width: 16, Height: 30}
			if got != want {
				t.Fatalf("click %+v: got %+v, want %+v", local, got, want)
			}
		}
	}
}
