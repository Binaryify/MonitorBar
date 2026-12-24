//go:build darwin

package kvm

import (
	"math"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ebitengine/purego/objc"
)

// The events are made and read back, without posting any.
func TestMacEvents(t *testing.T) {
	load()
	e := cgEventCreateMouse(0, evRightDown, cgPoint{12, 34}, 1)
	if at := cgEventGetLocation(e); at != (cgPoint{12, 34}) {
		t.Errorf("mouse event at %v", at)
	}
	cgEventSetInteger(e, fieldUserData, magic)
	cgEventSetInteger(e, fieldClicks, 2)
	if cgEventGetInteger(e, fieldUserData) != magic || cgEventGetInteger(e, fieldClicks) != 2 || cgEventGetInteger(e, fieldButton) != 1 {
		t.Error("mouse event's fields are lost")
	}
	cfRelease(e)

	e = cgEventCreateKeyboard(0, macKeys[0x04], true)
	cgEventSetFlags(e, macModifiers[keyLeftGUI].kind)
	if macUsages[uint16(cgEventGetInteger(e, fieldKeycode))] != pageKeyboard|0x04 || cgEventGetFlags(e)&0x100000 == 0 {
		t.Error("keyboard event's fields are lost")
	}
	cfRelease(e)

	e = cgEventCreateScroll(0, 1, 2, 3, -2, 0)
	if y, x := cgEventGetDouble(e, fieldScrollLinesY), cgEventGetDouble(e, fieldScrollLinesX); y != 3 || x != -2 {
		t.Errorf("scrolled %v, %v lines", y, x)
	}
	cfRelease(e)

	runtime.LockOSThread() // a pool belongs to its thread
	defer runtime.UnlockOSThread()
	pool := objc.ID(classPool).Send(selNew)
	defer pool.Send(selDrain)
	ns := objc.Send[objc.ID](objc.ID(classEvent), selOther, uint(evSystemDefined), cgPoint{}, uint(0xA00),
		float64(0), int(0), uintptr(0), int16(mediaSubtype), 7<<16|0xA00, -1)
	if ns == 0 || objc.Send[int16](ns, selSubtype) != mediaSubtype || objc.Send[int](ns, selD) != 7<<16|0xA00 || ns.Send(selCG) == 0 {
		t.Error("media key event's fields are lost")
	}
}

// TestMovedPastWarp has the cursor drift, hold still and be put back as macOS
// was seen to do it: none of that must count as the mouse's movement.
func TestMovedPastWarp(t *testing.T) {
	for name, step := range map[string]func(i int) float64{
		"slow":  func(int) float64 { return 1 },
		"fast":  func(int) float64 { return -140 },
		"hand":  func(i int) float64 { return math.Round(90 * math.Sin(float64(i)/9)) },
		"turns": func(i int) float64 { return []float64{61.3, -123.1, 3.7, 109.9, -7.3}[i/7%5] },
	} {
		for _, late := range []int{0, 1, 5, 40} { // events until the cursor is back
			for _, holds := range []bool{false, true} { // meanwhile, or drifts on
				at, back, still, warps := cgPoint{600, 500}, -1, 0, 0
				r := &tapRun{placed: true, anchor: at, at: at, width: 1920}
				r.warp = func(cgPoint) {
					if warps++; back < 0 {
						back = late
					}
				}
				for i := range 600 {
					want := step(i)
					dx := want
					switch {
					case back == 0:
						dx += r.anchor.X - at.X
						at, still = r.anchor, 10
					case still > 0 || back > 0 && holds:
						still--
					default:
						at.X += want
					}
					back = max(back-1, -1)
					if got, _ := r.moved(at, dx, 0); math.Abs(got-want) > 1e-9 {
						t.Fatalf("%s, back %d events late, holds %v: event %d went %v, want %v", name, late, holds, i, got, want)
					}
				}
				if warps == 0 {
					t.Errorf("%s: never put back", name)
				}
			}
		}
	}
}

func TestAnchorIsOffTheEdges(t *testing.T) {
	load()
	b := displayAt(cgPoint{})
	for _, c := range [][2]cgPoint{
		{{b.X, b.Y}, {b.X + pinRadius, b.Y + pinRadius}},
		{{b.X + b.W - 1, b.Y + 300}, {b.X + b.W - pinRadius, b.Y + 300}},
		{{b.X + 300, b.Y + 300}, {b.X + 300, b.Y + 300}},
	} {
		r := &tapRun{warp: func(cgPoint) {}}
		if r.moved(c[0], 1, 0); r.anchor != c[1] {
			t.Errorf("from %v the cursor is put at %v, want %v", c[0], r.anchor, c[1])
		}
	}
}

// TestLiveInput takes this Mac's keyboard and mouse for a moment, with
// MONITORBAR_LIVE_INPUT=1 and the Accessibility permission. It types F18 and
// moves the cursor by a point and back.
func TestLiveInput(t *testing.T) {
	if os.Getenv("MONITORBAR_LIVE_INPUT") == "" {
		t.Skip("set MONITORBAR_LIVE_INPUT=1")
	}
	s := newSystem().(*macSystem)
	if !s.Trusted() {
		t.Skip("no Accessibility permission")
	}
	r := &recorder{}
	s.Enter()
	x, y := math.Floor(s.x), math.Floor(s.y)
	if err := s.Grab(r); err != nil {
		t.Fatal(err)
	}
	defer s.Release()
	const f18 = pageKeyboard | 0x6D
	post := func(user int64) { // as another program would, or as MonitorBar does
		for _, down := range []bool{true, false} {
			e := cgEventCreateKeyboard(0, macKeys[0x6D], down)
			cgEventSetInteger(e, fieldUserData, user)
			cgEventPost(0, e)
			cfRelease(e)
		}
	}
	post(magic)
	post(0)
	var got string
	eventually(t, "F18 taken", func() bool { got += r.take() + " "; return strings.Contains(got, "key:6d,false") })
	if n := strings.Count(got, "key:6d,true"); n != 1 {
		t.Errorf("took %q: MonitorBar's own keys must pass", got)
	}
	s.Release()

	if err := s.Watch(r); err != nil {
		t.Fatal(err)
	}
	r.take()
	s.Key(f18, true, false)
	s.Key(f18, false, false)
	point := float32(1.001 / displayAt(s.at()).W)
	s.Move(point, 0)
	time.Sleep(100 * time.Millisecond)
	e := cgEventCreate(0)
	at := cgEventGetLocation(e)
	cfRelease(e)
	s.Move(-point, 0)
	if at.X != x+1 || at.Y != y {
		t.Errorf("cursor went from %v, %v to %v (or someone used the mouse); during the watch: %q", x, y, at, r.take())
	}
}
