//go:build darwin

package main

import (
	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
	"math"
)

type trayRect struct{ X, Y, W, H float64 }
type trayPoint struct{ X, Y float64 }

var trayEventLocation = func() func(uintptr) trayPoint {
	lib, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_LAZY|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	var location func(uintptr) trayPoint
	purego.RegisterLibFunc(&location, lib, "CGEventGetLocation")
	return location
}()

// Both positions come from the same event, so moving the pointer after a
// click cannot move the anchor. Window coordinates also identify the copy
// of the menu bar clicked on a secondary display.
func trayAnchorFromEvent(image, bounds trayRect, local, screen trayPoint) mygo.Rectangle {
	return mygo.Rectangle{X: int(math.Round(screen.X - local.X + image.X)),
		Y:     int(math.Round(screen.Y + local.Y - bounds.Y - bounds.H)),
		Width: int(math.Round(image.W)), Height: int(math.Round(bounds.H))}
}

// clickedTrayAnchor reads AppKit geometry and the click event, never the live pointer position or
// MyGo's click-derived Tray.Bounds. Called from the tray callback on main.
func clickedTrayAnchor() (mygo.Rectangle, bool) {
	app := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
	event := app.Send(objc.RegisterName("currentEvent"))
	window := event.Send(objc.RegisterName("window"))
	if window == 0 {
		return mygo.Rectangle{}, false
	}
	button := findStatusButton(window.Send(objc.RegisterName("contentView")))
	if button == 0 {
		return mygo.Rectangle{}, false
	}
	bounds := objc.Send[trayRect](button, objc.RegisterName("bounds"))
	image := objc.Send[trayRect](button.Send(objc.RegisterName("cell")), objc.RegisterName("imageRectForBounds:"), bounds)
	if image.W <= 0 {
		return mygo.Rectangle{}, false
	}
	image = objc.Send[trayRect](button, objc.RegisterName("convertRect:toView:"), image, objc.ID(0))
	bounds = objc.Send[trayRect](button, objc.RegisterName("convertRect:toView:"), bounds, objc.ID(0))
	if cg := event.Send(objc.RegisterName("CGEvent")); cg != 0 && trayEventLocation != nil {
		local := objc.Send[trayPoint](event, objc.RegisterName("locationInWindow"))
		return trayAnchorFromEvent(image, bounds, local, trayEventLocation(uintptr(cg))), true
	}
	// Synthetic events may have no CGEvent; use the window geometry then.
	image = objc.Send[trayRect](window, objc.RegisterName("convertRectToScreen:"), image)
	bounds = objc.Send[trayRect](window, objc.RegisterName("convertRectToScreen:"), bounds)
	screens := objc.ID(objc.GetClass("NSScreen")).Send(objc.RegisterName("screens"))
	if objc.Send[uintptr](screens, objc.RegisterName("count")) == 0 {
		return mygo.Rectangle{}, false
	}
	primary := screens.Send(objc.RegisterName("objectAtIndex:"), uintptr(0))
	frame := objc.Send[trayRect](primary, objc.RegisterName("frame"))
	return mygo.Rectangle{X: int(math.Round(image.X)), Y: int(math.Round(frame.Y + frame.H - bounds.Y - bounds.H)),
		Width: int(math.Round(image.W)), Height: int(math.Round(bounds.H))}, true
}

func findStatusButton(view objc.ID) objc.ID {
	if view == 0 {
		return 0
	}
	if objc.Send[bool](view, objc.RegisterName("isKindOfClass:"), objc.GetClass("NSStatusBarButton")) {
		return view
	}
	children := view.Send(objc.RegisterName("subviews"))
	for i, n := uintptr(0), objc.Send[uintptr](children, objc.RegisterName("count")); i < n; i++ {
		if button := findStatusButton(children.Send(objc.RegisterName("objectAtIndex:"), i)); button != 0 {
			return button
		}
	}
	return 0
}
