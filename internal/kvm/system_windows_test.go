//go:build windows

package kvm

import (
	"os"
	"strings"
	"testing"
	"time"
	"unsafe"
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
