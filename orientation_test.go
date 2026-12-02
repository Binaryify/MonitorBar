package main

import (
	"github.com/binaryify/MonitorBar/internal/display"
	"testing"
)

func TestMonitorPreviewOrientation(t *testing.T) {
	for _, size := range [][2]int{{3840, 2160}, {2160, 3840}, {3440, 1440}, {1440, 2560}} {
		w, h := monitorPreviewSize(display.Mode{PixelWidth: size[0], PixelHeight: size[1]})
		if (w < h) != (size[0] < size[1]) || max(w, h) != 268 {
			t.Fatalf("wrong preview for %v: %v x %v", size, w, h)
		}
	}
}
