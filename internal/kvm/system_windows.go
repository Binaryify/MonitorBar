//go:build windows

package kvm

import (
	"errors"
	"math"
	"runtime"
	"sync/atomic"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32                      = windows.NewLazySystemDLL("user32.dll")
	kernel32                    = windows.NewLazySystemDLL("kernel32.dll")
	procSetWindowsHookEx        = user32.NewProc("SetWindowsHookExW")
	procUnhookWindowsHookEx     = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHookEx          = user32.NewProc("CallNextHookEx")
	procPeekMessage             = user32.NewProc("PeekMessageW")
	procGetMessage              = user32.NewProc("GetMessageW")
	procPostThreadMessage       = user32.NewProc("PostThreadMessageW")
	procDispatchMessage         = user32.NewProc("DispatchMessageW")
	procCreateWindowEx          = user32.NewProc("CreateWindowExW")
	procDestroyWindow           = user32.NewProc("DestroyWindow")
	procSetForegroundWindow     = user32.NewProc("SetForegroundWindow")
	procSendInput               = user32.NewProc("SendInput")
	procSetCursorPos            = user32.NewProc("SetCursorPos")
	procGetCursorPos            = user32.NewProc("GetCursorPos")
	procGetCursorInfo           = user32.NewProc("GetCursorInfo")
	procGetSystemMetrics        = user32.NewProc("GetSystemMetrics")
	procMonitorFromPoint        = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfo          = user32.NewProc("GetMonitorInfoW")
	procGetAsyncKeyState        = user32.NewProc("GetAsyncKeyState")
	procGetModuleHandle         = kernel32.NewProc("GetModuleHandleW")
	procSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")
)

const (
	whKeyboardLL = 13
	whMouseLL    = 14

	wmQuit        = 0x12
	wmMouseMove   = 0x200
	wmLeftDown    = 0x201
	wmLeftUp      = 0x202
	wmRightDown   = 0x204
	wmRightUp     = 0x205
	wmMiddleDown  = 0x207
	wmMiddleUp    = 0x208
	wmMouseWheel  = 0x20A
	wmXDown       = 0x20B
	wmXUp         = 0x20C
	wmMouseHWheel = 0x20E

	keyExtended   = 0x01 // KBDLLHOOKSTRUCT.flags
	keyInjected   = 0x10
	keyReleased   = 0x80
	mouseInjected = 0x01 // MSLLHOOKSTRUCT.flags

	mouseMove     = 0x1 // MOUSEINPUT.dwFlags
	mouseWheel    = 0x800
	mouseHWheel   = 0x1000
	mouseDesktop  = 0x4000
	mouseAbsolute = 0x8000

	typeExtended = 0x1 // KEYBDINPUT.dwFlags
	typeKeyUp    = 0x2
	typeScanCode = 0x8

	toolWindow   = 0x80 // WS_EX_TOOLWINDOW: not in the taskbar
	visiblePopup = 0x90000000

	stayAwake = 0x80000003 // ES_CONTINUOUS | ES_SYSTEM_REQUIRED | ES_DISPLAY_REQUIRED
	mayRest   = 0x80000000 // ES_CONTINUOUS

	magic = 0x4D4F4E42 // marks what MonitorBar types
)

type point struct{ x, y int32 }

type message struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	pt             point
	private        uint32
}

type mouseHook struct {
	pt                point
	data, flags, time uint32
	extra             uintptr
}

type keyHook struct {
	vk, scan, flags, time uint32
	extra                 uintptr
}

// mouseInput and keyInput are INPUT, whose union is the size of a mouse's
// and starts at a pointer's alignment.
type mouseInput struct {
	kind              uint32
	_                 uint32
	dx, dy            int32
	data, flags, time uint32
	extra             uintptr
}

type keyInput struct {
	kind        uint32
	_           uint32
	vk, scan    uint16
	flags, time uint32
	extra       uintptr
	_           [8]byte
}

// Windows takes no input of another size.
var (
	_ [40]byte = [unsafe.Sizeof(mouseInput{})]byte{}
	_ [40]byte = [unsafe.Sizeof(keyInput{})]byte{}
)

type cursorInfo struct {
	size, flags uint32
	handle      uintptr
	at          point
}

type monitorInfo struct {
	size                     uint32
	left, top, right, bottom int32
	work                     [4]int32
	flags                    uint32
}

// winSystem takes input with low-level hooks and types with SendInput. It
// reaches neither the lock screen, nor windows running as administrator
// unless MonitorBar does too.
type winSystem struct {
	x, y   float64 // the cursor, with the fractions Windows drops
	hidden bool    // it was, so that only programs know where it went
	dx, dy float64 // movement short of a pixel while it is
}

func newSystem() system { return &winSystem{} }

// Trusted is false while Windows asks for a password or an administrator's
// consent, on a desktop of its own that no program reaches.
func (*winSystem) Trusted() bool {
	var p point
	ok, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return ok != 0
}

// MARK: Taking input

// hookRun is a pair of hooks on a thread of its own: Windows holds all input
// until they return.
type hookRun struct {
	h       handler
	grab    bool
	desktop *desktop // to take input on the one in use, or nil
	thread  uint32
	width   float64 // of the display the cursor waits on
	touched int32
	last    point
	placed  bool
}

var (
	currentHook   atomic.Pointer[hookRun]
	mouseCallback = windows.NewCallback(mouseHooked)
	keyCallback   = windows.NewCallback(keyHooked)
)

func (s *winSystem) Grab(h handler) error  { return startHooks(&hookRun{h: h, grab: true}) }
func (s *winSystem) Watch(h handler) error { return startHooks(&hookRun{h: h}) }

func startHooks(r *hookRun) error {
	ready := make(chan error)
	go func() {
		runtime.LockOSThread() // for good: the thread ends with this
		if r.desktop != nil {
			if err := r.desktop.follow(); err != nil {
				ready <- err
				return
			}
			defer r.desktop.close()
		}
		r.thread = windows.GetCurrentThreadId()
		var msg message
		procPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0) // makes the queue Release posts to
		var before point
		var front uintptr
		if r.grab {
			// Before the hooks: Windows may call them meanwhile, and they wait
			// for the engine, which waits for this.
			if r.desktop == nil { // else Windows keeps nothing from it
				if front = takeFront(); adminInFront() {
					procDestroyWindow.Call(front)
					ready <- errAdmin
					return
				}
			}
			// The cursor stays in the middle, from where a movement is never
			// cut short by the screen's edge.
			before = cursor()
			m := monitorAt(before)
			r.width = m.width()
			procSetCursorPos.Call(uintptr((m.left+m.right)/2), uintptr((m.top+m.bottom)/2))
		}
		module, _, _ := procGetModuleHandle.Call(0)
		currentHook.Store(r)
		mouse, _, err := procSetWindowsHookEx.Call(whMouseLL, mouseCallback, module, 0)
		if mouse == 0 {
			procDestroyWindow.Call(front)
			currentHook.CompareAndSwap(r, nil)
			ready <- err
			return
		}
		key, _, err := procSetWindowsHookEx.Call(whKeyboardLL, keyCallback, module, 0)
		if key == 0 {
			procUnhookWindowsHookEx.Call(mouse)
			procDestroyWindow.Call(front)
			currentHook.CompareAndSwap(r, nil)
			ready <- err
			return
		}
		if r.grab { // asleep or locked, it could not pass the keyboard on
			procSetThreadExecutionState.Call(stayAwake)
		}
		ready <- nil
		for {
			if ok, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0); int32(ok) <= 0 {
				break
			}
			procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
		procUnhookWindowsHookEx.Call(mouse)
		procUnhookWindowsHookEx.Call(key)
		if r.grab {
			procDestroyWindow.Call(front) // the window behind it is in front again
			procSetThreadExecutionState.Call(mayRest)
			procSetCursorPos.Call(uintptr(before.x), uintptr(before.y))
		}
	}()
	return <-ready
}

var errAdmin = errors.New("kvm: a program running as administrator is in front")

// takeFront puts a window of one pixel in front. Windows keeps input from the
// hooks while the window in front runs as administrator, as many games do.
func takeFront() uintptr {
	class, _ := windows.UTF16PtrFromString("Static")
	window, _, _ := procCreateWindowEx.Call(toolWindow, uintptr(unsafe.Pointer(class)), 0, visiblePopup,
		0, 0, 1, 1, 0, 0, 0, 0)
	procSetForegroundWindow.Call(window)
	return window
}

// adminInFront is whether the window in front has rights MonitorBar lacks.
func adminInFront() bool {
	if windows.GetCurrentProcessToken().IsElevated() {
		return false
	}
	var pid uint32
	if _, err := windows.GetWindowThreadProcessId(windows.GetForegroundWindow(), &pid); err != nil {
		return false
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(process)
	var token windows.Token
	if windows.OpenProcessToken(process, windows.TOKEN_QUERY, &token) != nil {
		return false
	}
	defer token.Close()
	return token.IsElevated()
}

// LastClick can't be told: Windows only says when there was any input.
func (*winSystem) LastClick() time.Time { return time.Time{} }

func (s *winSystem) Release() {
	if r := currentHook.Swap(nil); r != nil {
		procPostThreadMessage.Call(uintptr(r.thread), wmQuit, 0, 0)
	}
}

func mouseHooked(code int32, wParam, lParam uintptr) uintptr {
	if r := currentHook.Load(); code >= 0 && r != nil {
		m := *(**mouseHook)(unsafe.Pointer(&lParam))
		if m.extra != magic && r.mouse(uint32(wParam), m) {
			return 1
		}
	}
	next, _, _ := procCallNextHookEx.Call(0, uintptr(code), wParam, lParam)
	return next
}

func keyHooked(code int32, wParam, lParam uintptr) uintptr {
	if r := currentHook.Load(); code >= 0 && r != nil {
		k := *(**keyHook)(unsafe.Pointer(&lParam))
		if k.extra != magic && r.key(k) {
			return 1
		}
	}
	next, _, _ := procCallNextHookEx.Call(0, uintptr(code), wParam, lParam)
	return next
}

func (r *hookRun) mouse(kind uint32, m *mouseHook) bool {
	if !r.grab {
		if m.flags&mouseInjected == 0 && r.touch(kind, m.pt) {
			r.h.onTouch()
		}
		return false
	}
	high := int16(m.data >> 16)
	extra := uint8(4) // back, or
	if high == 2 {
		extra = 5 // forward
	}
	switch kind {
	case wmMouseMove:
		// The hook tells where the cursor would go; it is still where it was.
		at := cursor()
		if dx, dy := m.pt.x-at.x, m.pt.y-at.y; dx != 0 || dy != 0 {
			r.h.onMove(float32(float64(dx)/r.width), float32(float64(dy)/r.width))
		}
		return true
	case wmMouseWheel:
		r.h.onWheel(int32(high), 0, high%120 != 0)
		return true
	case wmMouseHWheel:
		r.h.onWheel(0, int32(high), high%120 != 0)
		return true
	case wmLeftDown, wmLeftUp:
		return r.h.onButton(1, kind == wmLeftDown)
	case wmRightDown, wmRightUp:
		return r.h.onButton(2, kind == wmRightDown)
	case wmMiddleDown, wmMiddleUp:
		return r.h.onButton(3, kind == wmMiddleDown)
	case wmXDown, wmXUp:
		return r.h.onButton(extra, kind == wmXDown)
	}
	return false
}

// touch is whether an event means that someone is using this computer's own
// mouse, rather than having nudged the desk.
func (r *hookRun) touch(kind uint32, at point) bool {
	if kind != wmMouseMove {
		return true
	}
	if r.placed {
		r.touched += max(at.x-r.last.x, r.last.x-at.x) + max(at.y-r.last.y, r.last.y-at.y)
	}
	r.last, r.placed = at, true
	return r.touched > 4
}

func (r *hookRun) key(k *keyHook) bool {
	if !r.grab {
		if k.flags&keyInjected == 0 {
			r.h.onTouch()
		}
		return false
	}
	down := k.flags&keyReleased == 0
	repeat := false
	if down { // pressed already, for this computer: keys taken here don't count
		state, _, _ := procGetAsyncKeyState.Call(uintptr(k.vk))
		repeat = state&0x8000 != 0
	}
	return r.h.onKey(winUsage(k.vk, k.scan, k.flags&keyExtended != 0), down, repeat)
}

func cursor() (p point) {
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	return p
}

// monitorAt is the monitor nearest to a point.
func monitorAt(p point) monitorInfo {
	const nearest = 2
	at := *(*uint64)(unsafe.Pointer(&p)) // a POINT goes by value
	handle, _, _ := procMonitorFromPoint.Call(uintptr(at), nearest)
	m := monitorInfo{}
	m.size = uint32(unsafe.Sizeof(m))
	if ok, _, _ := procGetMonitorInfo.Call(handle, uintptr(unsafe.Pointer(&m))); ok == 0 {
		w, _, _ := procGetSystemMetrics.Call(0)
		h, _, _ := procGetSystemMetrics.Call(1)
		m.right, m.bottom = int32(w), int32(h)
	}
	return m
}

func (m monitorInfo) width() float64 { return float64(max(m.right-m.left, 1)) }

// MARK: Typing

func sendMouse(dx, dy int32, data, flags uint32) {
	in := mouseInput{kind: 0, dx: dx, dy: dy, data: data, flags: flags, extra: magic}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}

func (s *winSystem) Enter() {
	at := cursor()
	s.x, s.y, s.hidden = float64(at.x), float64(at.y), false
	s.place() // wakes the display
}

// place puts the cursor where it should be. An absolute position, unlike a
// movement, is not subject to this computer's pointer acceleration.
func (s *winSystem) place() {
	metric := func(i uintptr) float64 {
		v, _, _ := procGetSystemMetrics.Call(i)
		return float64(int32(v))
	}
	left, top, w, h := metric(76), metric(77), max(metric(78), 2), max(metric(79), 2) // the whole desktop
	sendMouse(int32((math.Floor(s.x)-left+0.5)*65536/w), int32((math.Floor(s.y)-top+0.5)*65536/h), 0,
		mouseMove|mouseAbsolute|mouseDesktop)
}

func (s *winSystem) Move(dx, dy float32) {
	if cursorHidden() {
		if !s.hidden {
			s.hidden, s.dx, s.dy = true, 0, 0
		}
		s.push(dx, dy)
		return
	}
	if s.hidden { // back, wherever the program left it
		at := cursor()
		s.x, s.y, s.hidden = float64(at.x), float64(at.y), false
	}
	width := monitorAt(point{int32(s.x), int32(s.y)}).width()
	x, y := s.x+float64(dx)*width, s.y+float64(dy)*width
	m := monitorAt(point{int32(x), int32(y)})
	s.x, s.y = clampTo([]screen{{float64(m.left), float64(m.top), float64(m.right), float64(m.bottom)}}, x, y)
	s.place()
}

// push moves the mouse rather than the cursor. A program that hides the
// cursor, as a game does to look around, wants to know how far the mouse
// went, and gets nothing out of where the cursor is.
func (s *winSystem) push(dx, dy float32) {
	at := cursor()
	width := monitorAt(at).width()
	s.dx, s.dy = s.dx+float64(dx)*width, s.dy+float64(dy)*width
	x, y := int32(s.dx), int32(s.dy)
	if x == 0 && y == 0 {
		return
	}
	s.dx, s.dy = s.dx-float64(x), s.dy-float64(y)
	sendMouse(x, y, 0, mouseMove)
	// Without a mouse, Windows hides the cursor by itself. The pointer's
	// acceleration must not show then.
	const mousePresent = 19
	if ok, _, _ := procGetSystemMetrics.Call(mousePresent); ok == 0 {
		procSetCursorPos.Call(uintptr(at.x+x), uintptr(at.y+y))
	}
}

// cursorHidden is false if it can't be told.
func cursorHidden() bool {
	const showing = 1
	c := cursorInfo{}
	c.size = uint32(unsafe.Sizeof(c))
	ok, _, _ := procGetCursorInfo.Call(uintptr(unsafe.Pointer(&c)))
	return ok != 0 && c.flags&showing == 0
}

func (s *winSystem) Button(b uint8, down bool) {
	if b < 1 || b > 5 {
		return
	}
	flags := [...]uint32{0x2, 0x8, 0x20, 0x80, 0x80}[b-1] // pressing; releasing is the next bit
	if !down {
		flags <<= 1
	}
	var data uint32
	if b > 3 {
		data = uint32(b - 3)
	}
	sendMouse(0, 0, data, flags)
}

func (s *winSystem) Wheel(dy, dx int32, continuous bool) {
	if dy != 0 {
		sendMouse(0, 0, uint32(dy), mouseWheel)
	}
	if dx != 0 {
		sendMouse(0, 0, uint32(dx), mouseHWheel)
	}
}

func (s *winSystem) Key(usage uint32, down, repeat bool) {
	vk, scan, ok := winKey(usage)
	if !ok {
		return
	}
	in := keyInput{kind: 1, vk: vk, extra: magic}
	if vk == 0 {
		in.scan, in.flags = scan&0xFF, typeScanCode
		if scan&winExtended != 0 {
			in.flags |= typeExtended
		}
	}
	if !down {
		in.flags |= typeKeyUp
	}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
}
