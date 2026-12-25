//go:build darwin

package kvm

import (
	"errors"
	"math"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"

	"github.com/binaryify/MonitorBar/internal/mediakeys"
)

type cgPoint struct{ X, Y float64 }
type cgRect struct{ X, Y, W, H float64 }

const (
	evLeftDown      = 1
	evLeftUp        = 2
	evRightDown     = 3
	evRightUp       = 4
	evMoved         = 5
	evLeftDragged   = 6
	evRightDragged  = 7
	evKeyDown       = 10
	evKeyUp         = 11
	evFlagsChanged  = 12
	evSystemDefined = 14 // the media keys
	evScroll        = 22
	evOtherDown     = 25
	evOtherUp       = 26
	evOtherDragged  = 27
	evTapTimeout    = 0xFFFFFFFE
	evTapDisabled   = 0xFFFFFFFF

	fieldClicks       = 1
	fieldButton       = 3
	fieldDeltaX       = 4
	fieldDeltaY       = 5
	fieldRepeat       = 8
	fieldKeycode      = 9
	fieldSourcePID    = 41 // 0 for hardware
	fieldUserData     = 42
	fieldContinuous   = 88
	fieldScrollLinesY = 93 // fixed-point lines
	fieldScrollLinesX = 94
	fieldScrollY      = 96 // pixels
	fieldScrollX      = 97

	mediaSubtype = 8 // NX_SUBTYPE_AUX_CONTROL_BUTTONS
	magic        = 0x4D4F4E42
)

var (
	cgEventTapCreate            func(tap, place, options uint32, mask uint64, callback, info uintptr) uintptr
	cgEventTapEnable            func(tap uintptr, enable bool)
	cgEventGetInteger           func(event uintptr, field uint32) int64
	cgEventGetDouble            func(event uintptr, field uint32) float64
	cgEventSetInteger           func(event uintptr, field uint32, value int64)
	cgEventGetFlags             func(event uintptr) uint64
	cgEventSetFlags             func(event uintptr, flags uint64)
	cgEventSetType              func(event uintptr, kind uint32)
	cgEventGetLocation          func(event uintptr) cgPoint
	cgEventPost                 func(tap uint32, event uintptr)
	cgEventCreate               func(source uintptr) uintptr
	cgEventCreateMouse          func(source uintptr, kind uint32, at cgPoint, button uint32) uintptr
	cgEventCreateKeyboard       func(source uintptr, code uint16, down bool) uintptr
	cgEventCreateScroll         func(source uintptr, unit, wheels uint32, y, x, z int32) uintptr
	cgEventSourceCreate         func(state int32) uintptr
	cgEventSourceFlags          func(state int32) uint64
	cgEventSourceSince          func(state int32, kind uint32) float64
	cgAssociateMouse            func(connected bool) int32
	cgWarpMouse                 func(to cgPoint) int32
	cgGetActiveDisplayList      func(max uint32, ids *uint32, count *uint32) int32
	cgDisplayBounds             func(id uint32) cgRect
	cfMachPortCreateSource      func(alloc, port uintptr, order int) uintptr
	cfMachPortInvalidate        func(port uintptr)
	cfRunLoopGetCurrent         func() uintptr
	cfRunLoopAddSource          func(loop, source, mode uintptr)
	cfRunLoopRunInMode          func(mode uintptr, seconds float64, once bool) int32
	cfRelease                   func(ref uintptr)
	cfStringCreateWithCString   func(alloc uintptr, s string, encoding uint32) uintptr
	iopmDeclareUserActivity     func(name uintptr, kind int32, id *uint32) int32
	defaultMode, eventCallback  uintptr
	activityName                uintptr
	loadOnce                    sync.Once
	errTap                      = errors.New("kvm: macOS gave no event tap")
	classEvent, classPool       objc.Class
	selNew, selDrain, selCG     objc.SEL
	selWithCG, selSubtype, selD objc.SEL
	selDoubleClick, selOther    objc.SEL
)

func load() {
	loadOnce.Do(func() {
		lib := func(name string) uintptr {
			h, err := purego.Dlopen("/System/Library/Frameworks/"+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
			if err != nil {
				panic(err)
			}
			return h
		}
		cg, cf, io := lib("CoreGraphics"), lib("CoreFoundation"), lib("IOKit")
		lib("AppKit")
		for fn, name := range map[any]string{
			&cgEventTapCreate: "CGEventTapCreate", &cgEventTapEnable: "CGEventTapEnable",
			&cgEventGetInteger: "CGEventGetIntegerValueField", &cgEventGetDouble: "CGEventGetDoubleValueField",
			&cgEventSetInteger: "CGEventSetIntegerValueField", &cgEventGetFlags: "CGEventGetFlags",
			&cgEventSetFlags: "CGEventSetFlags", &cgEventSetType: "CGEventSetType",
			&cgEventGetLocation: "CGEventGetLocation", &cgEventPost: "CGEventPost", &cgEventCreate: "CGEventCreate",
			&cgEventCreateMouse: "CGEventCreateMouseEvent", &cgEventCreateKeyboard: "CGEventCreateKeyboardEvent",
			&cgEventCreateScroll: "CGEventCreateScrollWheelEvent2", &cgEventSourceCreate: "CGEventSourceCreate",
			&cgEventSourceFlags: "CGEventSourceFlagsState", &cgAssociateMouse: "CGAssociateMouseAndMouseCursorPosition",
			&cgEventSourceSince: "CGEventSourceSecondsSinceLastEventType",
			&cgWarpMouse:        "CGWarpMouseCursorPosition", &cgGetActiveDisplayList: "CGGetActiveDisplayList",
			&cgDisplayBounds: "CGDisplayBounds",
		} {
			purego.RegisterLibFunc(fn, cg, name)
		}
		for fn, name := range map[any]string{
			&cfMachPortCreateSource: "CFMachPortCreateRunLoopSource", &cfMachPortInvalidate: "CFMachPortInvalidate",
			&cfRunLoopGetCurrent: "CFRunLoopGetCurrent", &cfRunLoopAddSource: "CFRunLoopAddSource",
			&cfRunLoopRunInMode: "CFRunLoopRunInMode", &cfRelease: "CFRelease",
			&cfStringCreateWithCString: "CFStringCreateWithCString",
		} {
			purego.RegisterLibFunc(fn, cf, name)
		}
		purego.RegisterLibFunc(&iopmDeclareUserActivity, io, "IOPMAssertionDeclareUserActivity")
		mode, err := purego.Dlsym(cf, "kCFRunLoopDefaultMode")
		if err != nil {
			panic(err)
		}
		defaultMode = **(**uintptr)(unsafe.Pointer(&mode))
		activityName = cfStringCreateWithCString(0, "MonitorBar keyboard and mouse", 0x08000100)
		eventCallback = purego.NewCallback(tapped)
		classEvent, classPool = objc.GetClass("NSEvent"), objc.GetClass("NSAutoreleasePool")
		selNew, selDrain, selCG = objc.RegisterName("new"), objc.RegisterName("drain"), objc.RegisterName("CGEvent")
		selWithCG, selSubtype, selD = objc.RegisterName("eventWithCGEvent:"), objc.RegisterName("subtype"), objc.RegisterName("data1")
		selDoubleClick = objc.RegisterName("doubleClickInterval")
		selOther = objc.RegisterName("otherEventWithType:location:modifierFlags:timestamp:windowNumber:context:subtype:data1:data2:")
	})
}

// macSystem takes input with an event tap and types with posted events, both
// of which need the Accessibility permission.
type macSystem struct {
	source      uintptr
	x, y        float64 // the cursor, with the fractions macOS drops
	modifiers   map[uint32]bool
	caps        bool
	held        map[uint8]bool
	lastButton  uint8
	lastClick   time.Time
	lastX       float64
	lastY       float64
	clicks      int64
	linesY      float64 // scrolling short of a line
	linesX      float64
	active      time.Time // when macOS was last told of the user
	activity    uint32
	doubleClick time.Duration
}

func newSystem() system {
	return &macSystem{modifiers: map[uint32]bool{}, held: map[uint8]bool{}}
}

func (*macSystem) Trusted() bool { return mediakeys.Trusted() }

// MARK: Taking input

// tapRun is an event tap on a thread of its own, so that drawing the panel
// never holds the mouse up.
type tapRun struct {
	h       handler
	grab    bool
	tap     uintptr
	stopped atomic.Bool
	anchor  cgPoint // where the cursor stays during a grab
	at      cgPoint // where it was last
	width   float64 // of the display it is on
	placed  bool
	warped  bool // put back, but not there yet
	warp    func(to cgPoint)
	touched float64 // how far the mouse went during a watch
	touchAt time.Time
}

var currentTap atomic.Pointer[tapRun]

func (s *macSystem) Grab(h handler) error {
	return startTap(&tapRun{h: h, grab: true, warp: warpCursor})
}
func (s *macSystem) Watch(h handler) error { return startTap(&tapRun{h: h}) }

func startTap(r *tapRun) error {
	load()
	ready := make(chan error)
	go func() {
		runtime.LockOSThread() // for good: the thread and its run loop end with this
		mask := uint64(0)
		for _, kind := range []int{evLeftDown, evLeftUp, evRightDown, evRightUp, evMoved, evLeftDragged, evRightDragged,
			evKeyDown, evKeyUp, evFlagsChanged, evSystemDefined, evScroll, evOtherDown, evOtherUp, evOtherDragged} {
			mask |= 1 << kind
		}
		r.tap = cgEventTapCreate(1, 0, 0, mask, eventCallback, 0) // session, first in line, may take events
		if r.tap == 0 {
			ready <- errTap
			return
		}
		source := cfMachPortCreateSource(0, r.tap, 0)
		cfRunLoopAddSource(cfRunLoopGetCurrent(), source, defaultMode)
		currentTap.Store(r)
		if r.grab {
			cgAssociateMouse(false)
		}
		cgEventTapEnable(r.tap, true)
		ready <- nil
		for !r.stopped.Load() {
			cfRunLoopRunInMode(defaultMode, 0.05, false)
		}
		cfMachPortInvalidate(r.tap)
		cfRelease(source)
		cfRelease(r.tap)
	}()
	return <-ready
}

func (*macSystem) LastClick() time.Time {
	load()
	const session, hardware, leftDown = 0, 1, 1
	ago := min(cgEventSourceSince(session, leftDown), cgEventSourceSince(hardware, leftDown))
	return time.Now().Add(-time.Duration(min(ago, 1e6) * float64(time.Second)))
}

func (s *macSystem) Release() {
	if r := currentTap.Swap(nil); r != nil {
		r.stopped.Store(true)
		if r.grab {
			cgAssociateMouse(true)
		}
	}
}

// tapped is the tap's callback: it returns the event to let it through, or
// 0 to take it.
func tapped(proxy uintptr, kind uint32, event, info uintptr) uintptr {
	r := currentTap.Load()
	if r == nil {
		return event
	}
	if kind == evTapTimeout || kind == evTapDisabled { // macOS turned the tap off: on again
		cgEventTapEnable(r.tap, true)
		return event
	}
	if cgEventGetInteger(event, fieldUserData) == magic {
		return event
	}
	pid := cgEventGetInteger(event, fieldSourcePID) // 0 for a real keyboard or mouse
	if !r.grab {
		if pid == 0 && r.touch(kind, event) {
			r.h.onTouch()
		}
		return event
	}
	// What another app types, such as a remote desktop's, is for this
	// computer. If it comes from the other one, sending it back would type
	// everything twice there.
	if pid != 0 && pid != int64(os.Getpid()) {
		return event
	}
	if r.take(kind, event) {
		return 0
	}
	return event
}

// touch is whether an event means that someone is using this computer's own
// keyboard or mouse, rather than having nudged the desk.
func (r *tapRun) touch(kind uint32, event uintptr) bool {
	switch kind {
	case evKeyDown, evFlagsChanged, evLeftDown, evRightDown, evOtherDown, evScroll:
		return true
	case evMoved, evLeftDragged, evRightDragged, evOtherDragged:
		if now := time.Now(); now.Sub(r.touchAt) > 500*time.Millisecond {
			r.touched, r.touchAt = 0, now
		} else {
			r.touchAt = now
		}
		r.touched += math.Abs(cgEventGetDouble(event, fieldDeltaX)) + math.Abs(cgEventGetDouble(event, fieldDeltaY))
		return r.touched > 3
	}
	return false
}

func (r *tapRun) take(kind uint32, event uintptr) bool {
	switch kind {
	case evMoved, evLeftDragged, evRightDragged, evOtherDragged:
		dx, dy := r.moved(cgEventGetLocation(event), cgEventGetDouble(event, fieldDeltaX), cgEventGetDouble(event, fieldDeltaY))
		r.h.onMove(float32(dx/r.width), float32(dy/r.width))
		return true
	case evLeftDown, evLeftUp:
		return r.h.onButton(1, kind == evLeftDown)
	case evRightDown, evRightUp:
		return r.h.onButton(2, kind == evRightDown)
	case evOtherDown, evOtherUp:
		b := uint8(3)
		if n := cgEventGetInteger(event, fieldButton); n == 3 || n == 4 {
			b = uint8(n) + 1
		}
		return r.h.onButton(b, kind == evOtherDown)
	case evScroll:
		if cgEventGetInteger(event, fieldContinuous) != 0 {
			r.h.onWheel(int32(math.Round(cgEventGetDouble(event, fieldScrollY)*12)),
				int32(math.Round(-cgEventGetDouble(event, fieldScrollX)*12)), true)
		} else {
			r.h.onWheel(int32(math.Round(cgEventGetDouble(event, fieldScrollLinesY)*120)),
				int32(math.Round(-cgEventGetDouble(event, fieldScrollLinesX)*120)), false)
		}
		return true
	case evKeyDown, evKeyUp:
		usage := macUsages[uint16(cgEventGetInteger(event, fieldKeycode))]
		return r.h.onKey(usage, kind == evKeyDown, cgEventGetInteger(event, fieldRepeat) != 0)
	case evFlagsChanged:
		usage := macUsages[uint16(cgEventGetInteger(event, fieldKeycode))]
		if usage == keyCapsLock { // tells only that it changed
			took := r.h.onKey(usage, true, false)
			r.h.onKey(usage, false, false)
			return took
		}
		if m, ok := macModifiers[usage]; ok {
			return r.h.onKey(usage, cgEventGetFlags(event)&m.side != 0, false)
		}
	case evSystemDefined:
		pool := objc.ID(classPool).Send(selNew)
		defer pool.Send(selDrain)
		ns := objc.ID(classEvent).Send(selWithCG, event)
		if ns == 0 || objc.Send[int16](ns, selSubtype) != mediaSubtype {
			return false
		}
		data := objc.Send[int](ns, selD)
		if usage := macMediaUsage(data >> 16 & 0xFFFF); usage != 0 {
			return r.h.onKey(usage, data>>8&0xFF == 0xA, data&1 != 0)
		}
	}
	return false
}

// moved is how far the mouse went, and puts the cursor back should it move.
// It is parted from the mouse during a grab, but macOS does that only for
// the app in front, and a cursor out of sight would set off hot corners.
//
// The cursor may take some events to be back. macOS counts its way in the
// movement it arrives with, and in no other.
func (r *tapRun) moved(at cgPoint, dx, dy float64) (float64, float64) {
	if !r.placed {
		b := displayAt(at)
		r.at, r.width, r.placed = at, b.W, true
		// Away from the edges, where the cursor stops by itself.
		r.anchor.X = min(max(at.X, b.X+pinRadius), b.X+b.W-pinRadius)
		r.anchor.Y = min(max(at.Y, b.Y+pinRadius), b.Y+b.H-pinRadius)
	}
	away := math.Hypot(at.X-r.anchor.X, at.Y-r.anchor.Y)
	if r.warped && away < 1 {
		dx, dy, r.warped = dx+r.at.X-r.anchor.X, dy+r.at.Y-r.anchor.Y, false
	}
	if away > pinRadius && at != r.at {
		r.warp(r.anchor)
		r.warped = true
	}
	r.at = at
	return dx, dy
}

const pinRadius = 100

func warpCursor(to cgPoint) {
	cgWarpMouse(to)
	cgAssociateMouse(false)
}

// displayAt is the bounds of the display a point is on, else the main one's.
func displayAt(at cgPoint) cgRect {
	screens := displays()
	for _, b := range screens {
		if at.X >= b.X && at.X < b.X+b.W && at.Y >= b.Y && at.Y < b.Y+b.H {
			return b
		}
	}
	if len(screens) == 0 {
		return cgRect{W: 1920, H: 1080}
	}
	return screens[0]
}

func displays() (bounds []cgRect) {
	var ids [16]uint32
	var n uint32
	cgGetActiveDisplayList(uint32(len(ids)), &ids[0], &n)
	for _, id := range ids[:n] {
		bounds = append(bounds, cgDisplayBounds(id))
	}
	return bounds
}

// MARK: Typing

func (s *macSystem) Enter() {
	load()
	if s.source == 0 {
		s.source = cgEventSourceCreate(-1) // private: the keys held here don't mix in
		s.doubleClick = time.Duration(objc.Send[float64](objc.ID(classEvent), selDoubleClick) * float64(time.Second))
	}
	if e := cgEventCreate(0); e != 0 {
		at := cgEventGetLocation(e)
		s.x, s.y = at.X, at.Y
		cfRelease(e)
	}
	clear(s.modifiers)
	clear(s.held)
	s.caps = cgEventSourceFlags(0)&macCapsLockFlag != 0
	s.linesX, s.linesY = 0, 0
	s.wakeDisplay()
}

func (s *macSystem) flags() (f uint64) {
	for usage := range s.modifiers {
		f |= macModifiers[usage].kind | macModifiers[usage].side
	}
	if s.caps {
		f |= macCapsLockFlag
	}
	return f
}

func (s *macSystem) post(e uintptr, flags uint64) {
	if e == 0 {
		return
	}
	cgEventSetFlags(e, flags)
	cgEventSetInteger(e, fieldUserData, magic)
	cgEventPost(0, e)
	cfRelease(e)
	s.wakeDisplay()
}

// wakeDisplay tells macOS that the user is here: posted events alone neither
// wake the display nor keep it on.
func (s *macSystem) wakeDisplay() {
	if time.Since(s.active) > time.Second {
		s.active = time.Now()
		iopmDeclareUserActivity(activityName, 0, &s.activity)
	}
}

func (s *macSystem) Move(dx, dy float32) {
	var screens []screen
	for _, b := range displays() {
		screens = append(screens, screen{b.X, b.Y, b.X + b.W, b.Y + b.H})
	}
	width := displayAt(s.at()).W
	fromX, fromY := math.Floor(s.x), math.Floor(s.y)
	s.x, s.y = clampTo(screens, s.x+float64(dx)*width, s.y+float64(dy)*width)
	kind, button := uint32(evMoved), uint32(0)
	switch {
	case s.held[1]:
		kind = evLeftDragged
	case s.held[2]:
		kind, button = evRightDragged, 1
	case len(s.held) > 0:
		kind, button = evOtherDragged, 2
	}
	e := cgEventCreateMouse(s.source, kind, s.at(), button)
	if e != 0 {
		cgEventSetInteger(e, fieldDeltaX, int64(math.Floor(s.x)-fromX))
		cgEventSetInteger(e, fieldDeltaY, int64(math.Floor(s.y)-fromY))
	}
	s.post(e, s.flags())
}

func (s *macSystem) at() cgPoint { return cgPoint{math.Floor(s.x), math.Floor(s.y)} }

func (s *macSystem) Button(b uint8, down bool) {
	if b < 1 || b > 5 {
		return
	}
	kinds := [2]uint32{evOtherUp, evOtherDown}
	switch b {
	case 1:
		kinds = [2]uint32{evLeftUp, evLeftDown}
	case 2:
		kinds = [2]uint32{evRightUp, evRightDown}
	}
	if down { // apps count on the event to say it is a double click
		if b == s.lastButton && time.Since(s.lastClick) <= s.doubleClick && math.Hypot(s.x-s.lastX, s.y-s.lastY) <= 4 {
			s.clicks++
		} else {
			s.clicks = 1
		}
		s.lastButton, s.lastClick, s.lastX, s.lastY = b, time.Now(), s.x, s.y
		s.held[b] = true
	} else {
		delete(s.held, b)
	}
	e := cgEventCreateMouse(s.source, kinds[flag(down)], s.at(), uint32(b-1))
	if e != 0 {
		cgEventSetInteger(e, fieldButton, int64(b-1))
		cgEventSetInteger(e, fieldClicks, s.clicks)
	}
	s.post(e, s.flags())
}

func (s *macSystem) Wheel(dy, dx int32, continuous bool) {
	if continuous {
		e := cgEventCreateScroll(s.source, 0, 2, int32(math.Round(float64(dy)/12)), int32(math.Round(-float64(dx)/12)), 0)
		if e != 0 {
			cgEventSetInteger(e, fieldContinuous, 1)
		}
		s.post(e, s.flags())
		return
	}
	s.linesY += float64(dy) / 120
	s.linesX += float64(dx) / 120
	y, x := math.Trunc(s.linesY), math.Trunc(s.linesX)
	if y == 0 && x == 0 {
		return
	}
	s.linesY, s.linesX = s.linesY-y, s.linesX-x
	s.post(cgEventCreateScroll(s.source, 1, 2, int32(y), int32(-x), 0), s.flags())
}

func (s *macSystem) Key(usage uint32, down, repeat bool) {
	if code, ok := macMedia[usage]; ok {
		s.media(code, down)
		return
	}
	code, ok := macKeys[usage&0xFFFF]
	if !ok || usage&^0xFFFF != pageKeyboard {
		return
	}
	_, modifier := macModifiers[usage]
	switch {
	case modifier && down:
		s.modifiers[usage] = true
	case modifier:
		delete(s.modifiers, usage)
	case usage == keyCapsLock:
		if !down || repeat {
			return
		}
		s.caps = !s.caps
	}
	e := cgEventCreateKeyboard(s.source, code, down)
	if e == 0 {
		return
	}
	flags := s.flags()
	if modifier || usage == keyCapsLock {
		cgEventSetType(e, evFlagsChanged)
	} else {
		flags |= macKeyFlags(usage)
		if repeat {
			cgEventSetInteger(e, fieldRepeat, 1)
		}
	}
	s.post(e, flags)
}

func (s *macSystem) media(code int, down bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := objc.ID(classPool).Send(selNew)
	defer pool.Send(selDrain)
	state := 0xB00
	if down {
		state = 0xA00
	}
	ns := objc.Send[objc.ID](objc.ID(classEvent), selOther, uint(evSystemDefined), cgPoint{}, uint(state),
		float64(0), int(0), uintptr(0), int16(mediaSubtype), code<<16|state, -1)
	if ns == 0 {
		return
	}
	// The event belongs to ns: post it as it is, its flags carry the state.
	if e := uintptr(ns.Send(selCG)); e != 0 {
		cgEventSetInteger(e, fieldUserData, magic)
		cgEventPost(0, e)
		s.wakeDisplay()
	}
}
