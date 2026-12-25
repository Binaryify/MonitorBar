//go:build windows

package kvm

import (
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// TestLiveInput takes this PC's keyboard and mouse for a moment, with
// MONITORBAR_LIVE_INPUT=1 on the user's desktop (not over SSH). It types F18
// and moves the cursor by a few pixels and back.
func TestLiveInput(t *testing.T) {
	if os.Getenv("MONITORBAR_LIVE_INPUT") == "" {
		t.Skip("set MONITORBAR_LIVE_INPUT=1")
	}
	const f18 = pageKeyboard | 0x6D
	s := newSystem().(*winSystem)
	if !s.Trusted() {
		t.Skip("Windows is locked")
	}
	r := &recorder{}
	before := cursor()
	if err := s.Grab(r); err != nil {
		t.Fatal(err)
	}
	s.Key(f18, true, false) // MonitorBar's own passes
	s.Key(f18, false, false)
	for _, flags := range []uint32{0, typeKeyUp} { // another program's is taken
		in := keyInput{kind: 1, scan: winUsages[f18], flags: typeScanCode | flags}
		procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	}
	in := mouseInput{dx: 7, flags: mouseMove}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	got := ""
	eventually(t, "input taken", func() bool { got += r.take() + " "; return strings.Contains(got, "move:") })
	if strings.Count(got, "key:6d,true") != 1 || strings.Count(got, "key:6d,false") != 1 {
		t.Errorf("took %q", got)
	}
	t.Logf("took %q", got)
	s.Release()
	eventually(t, "the cursor is back", func() bool { return cursor() == before })

	if err := s.Watch(r); err != nil {
		t.Fatal(err)
	}
	defer s.Release()
	s.Enter()
	x := s.x
	s.Move(0.01, 0)
	time.Sleep(50 * time.Millisecond)
	if at := cursor(); at.x != int32(s.x) || s.x == x {
		t.Errorf("cursor at %v, want %v", at, s.x)
	}
	s.x = x
	s.place()
	if got := r.take(); got != "" {
		t.Errorf("MonitorBar's own input passes for the user's: %q", got)
	}
}

// TestLiveLookAround plays a game that hides the cursor and reads the mouse,
// under the same conditions as TestLiveInput.
func TestLiveLookAround(t *testing.T) {
	if os.Getenv("MONITORBAR_LIVE_INPUT") == "" {
		t.Skip("set MONITORBAR_LIVE_INPUT=1")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	before := cursor()
	m := monitorAt(before)
	class, _ := windows.UTF16PtrFromString("Static")
	window, _, _ := procCreateWindowEx.Call(toolWindow|0x8, uintptr(unsafe.Pointer(class)), 0, visiblePopup, // topmost
		uintptr(m.left), uintptr(m.top), uintptr(m.right-m.left), uintptr(m.bottom-m.top), 0, 0, 0, 0)
	defer procDestroyWindow.Call(window)
	device := struct {
		page, usage uint16
		flags       uint32
		window      uintptr
	}{1, 2, 0x100, window} // a mouse, in front or not
	if ok, _, err := user32.NewProc("RegisterRawInputDevices").Call(uintptr(unsafe.Pointer(&device)), 1, unsafe.Sizeof(device)); ok == 0 {
		t.Fatal(err)
	}
	show := user32.NewProc("ShowCursor")
	// read is the movement the game saw, and how often a position instead.
	read := func() (dx, dy, positions int32) {
		var msg message
		for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); time.Sleep(time.Millisecond) {
			for {
				if ok, _, _ := procPeekMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 1); ok == 0 {
					break
				}
				if msg.message == 0xFF { // WM_INPUT
					var raw struct {
						header           [24]byte
						flags            uint16
						_                uint16
						buttons, rawBits uint32
						x, y             int32
						extra            uint32
					}
					size := uint32(unsafe.Sizeof(raw))
					user32.NewProc("GetRawInputData").Call(msg.lParam, 0x10000003, uintptr(unsafe.Pointer(&raw)), uintptr(unsafe.Pointer(&size)), 24)
					if raw.flags&1 != 0 {
						positions++
					} else {
						dx, dy = dx+raw.x, dy+raw.y
					}
				}
				procDispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
			}
		}
		return dx, dy, positions
	}
	s := newSystem().(*winSystem)
	s.Enter()
	read()
	if cursorHidden() {
		t.Fatal("the cursor is hidden already")
	}

	show.Call(0)
	read()
	if !cursorHidden() {
		t.Fatal("the cursor still shows")
	}
	const steps = 400 // twice the display, where a cursor would have stopped
	for range steps {
		s.Move(0.005, 0.0001)
	}
	dx, dy, positions := read()
	wantX, wantY := int32(m.width()*0.005*steps), int32(m.width()*0.0001*steps)
	if dx < wantX-1 || dx > wantX || dy < wantY-1 || dy > wantY || positions != 0 {
		t.Errorf("the game saw %d, %d and %d positions, want %d, %d and none", dx, dy, positions, wantX, wantY)
	}
	t.Logf("the game saw %d, %d and %d positions", dx, dy, positions)

	procSetCursorPos.Call(uintptr((m.left+m.right)/2), uintptr((m.top+m.bottom)/2)) // as a game does
	middle := cursor()
	show.Call(1)
	read()
	s.Move(0.01, 0)
	read()
	if at := cursor(); at.x != middle.x+int32(m.width()*0.01) || at.y != middle.y {
		t.Errorf("once it shows again, the cursor went from %v to %v", middle, at)
	}
	procSetCursorPos.Call(uintptr(before.x), uintptr(before.y))
}
