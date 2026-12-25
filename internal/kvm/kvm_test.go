package kvm

import (
	"errors"
	"fmt"
	"math"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeSystem records what is typed on it, and lets a test use its keyboard.
type fakeSystem struct {
	mu       sync.Mutex
	typed    []string
	h        handler
	grabbing bool
	denied   bool
	clicked  time.Time
}

func (f *fakeSystem) add(format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.typed = append(f.typed, fmt.Sprintf(format, args...))
}
func (f *fakeSystem) set(h handler, grab bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.h, f.grabbing = h, grab
	return nil
}
func (f *fakeSystem) take() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := strings.Join(f.typed, " ")
	f.typed = nil
	return s
}
func (f *fakeSystem) deny(on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.denied = on
}
func (f *fakeSystem) click(at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clicked = at
}
func (f *fakeSystem) LastClick() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.clicked
}
func (f *fakeSystem) Trusted() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.denied
}
func (f *fakeSystem) Grab(h handler) error         { return f.set(h, true) }
func (f *fakeSystem) Watch(h handler) error        { return f.set(h, false) }
func (f *fakeSystem) Release()                     { f.set(nil, false) }
func (f *fakeSystem) Enter()                       { f.add("enter") }
func (f *fakeSystem) Move(dx, dy float32)          { f.add("move:%g,%g", dx, dy) }
func (f *fakeSystem) Button(b uint8, down bool)    { f.add("button:%d,%v", b, down) }
func (f *fakeSystem) Wheel(dy, dx int32, _ bool)   { f.add("wheel:%d,%d", dy, dx) }
func (f *fakeSystem) Key(u uint32, down, rep bool) { f.add("key:%x,%v,%v", u&0xFFFF, down, rep) }

type computer struct {
	*Engine
	sys    *fakeSystem
	cfg    Config
	mu     sync.Mutex
	paired []Peer
}

func newComputer(t *testing.T, name string) *computer {
	t.Helper()
	c := &computer{sys: &fakeSystem{}}
	c.Engine = newEngine(c.sys, func() {}, func(p Peer) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.paired = append(c.paired, p)
	})
	id, err := LoadIdentity(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.cfg = Config{Name: name, Identity: id}
	t.Cleanup(c.Stop)
	return c
}

func (c *computer) peers() []Peer {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.paired)
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("never:", what)
}

func freeAddress(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

// pairOf is a Mac that listens and a PC that dials, paired by the user.
func pairOf(t *testing.T) (mac, pc *computer) {
	t.Helper()
	mac, pc = newComputer(t, "Mac"), newComputer(t, "PC")
	mac.cfg.Listen = freeAddress(t)
	pc.cfg.Dial = mac.cfg.Listen
	mac.Start(mac.cfg)
	pc.Start(pc.cfg)
	eventually(t, "both show a code", func() bool { return mac.Status().Code != "" && pc.Status().Code != "" })
	if m, p := mac.Status(), pc.Status(); m.Code != p.Code || m.Peer != "PC" || p.Peer != "Mac" {
		t.Fatalf("codes %q of %s and %q of %s", m.Code, m.Peer, p.Code, p.Peer)
	}
	pc.Confirm(true)
	if time.Sleep(20 * time.Millisecond); pc.Status().Connected || mac.Status().Connected {
		t.Fatal("connected with one side's word")
	}
	mac.Confirm(true)
	eventually(t, "both connect", func() bool { return mac.Status().Connected && pc.Status().Connected })
	eventually(t, "both remember", func() bool { return len(mac.peers()) == 1 && len(pc.peers()) == 1 })
	mac.cfg.Peer, pc.cfg.Peer = mac.peers()[0], pc.peers()[0]
	return mac, pc
}

// settle has whoever arrived at c be there for a while.
func (c *computer) settle() {
	c.Engine.mu.Lock()
	defer c.Engine.mu.Unlock()
	c.arriving, c.arrived = false, time.Time{}
}

func (c *computer) is(m Mode) func() bool { return func() bool { return c.Status().Mode == m } }

func TestKeyboardFollows(t *testing.T) {
	mac, pc := pairOf(t)
	pc.SetSwap(true)
	if !pc.ToPeer() {
		t.Fatal("not handed over")
	}
	eventually(t, "the Mac is controlled", mac.is(Controlled))
	if !pc.sys.grabbing || mac.sys.grabbing {
		t.Fatal("the wrong keyboard is taken")
	}
	// Ctrl+C on the PC is Command-C on the Mac.
	ctrl, c := uint32(keyLeftCtrl), uint32(pageKeyboard|0x06)
	for _, k := range []struct {
		usage uint32
		down  bool
	}{{ctrl, true}, {c, true}, {c, true}, {c, false}, {ctrl, false}} {
		if !pc.onKey(k.usage, k.down, false) {
			t.Errorf("key %x,%v reached the PC too", k.usage, k.down)
		}
	}
	pc.onMove(1.5, 2)
	pc.onMove(1, 1)
	pc.onButton(1, true)
	pc.onButton(1, false)
	pc.onWheel(-120, 0, false)
	want := "enter key:e3,true,false key:6,true,false key:6,true,true key:6,false,false key:e3,false,false " +
		"move:2.5,3 button:1,true button:1,false wheel:-120,0"
	got := ""
	eventually(t, "all typed", func() bool { got += " " + mac.sys.take(); return strings.Contains(got, "wheel") })
	if got = strings.Join(strings.Fields(got), " "); got != want {
		// The writer may have sent the movement in two.
		if two := strings.Replace(want, "move:2.5,3", "move:1.5,2 move:1,1", 1); got != two {
			t.Errorf("typed %s\nwant  %s", got, want)
		}
	}

	// Switching back happens on the Mac, with a key of the shortcut held.
	pc.onKey(ctrl, true, false)
	eventually(t, "Ctrl held", func() bool { return strings.Contains(mac.sys.take(), "key:e3,true") })
	if !mac.ToPeer() {
		t.Fatal("not given back")
	}
	eventually(t, "both on their own", func() bool { return mac.is(Local)() && pc.is(Local)() })
	if got := mac.sys.take(); got != "key:e3,false,false" {
		t.Errorf("left behind on the Mac: %q", got)
	}
	if pc.onKey(ctrl, false, false) || pc.onKey(c, true, false) {
		t.Error("keys still taken on the PC")
	}
}

// The keys of the shortcut that hands the keyboard over were pressed on this
// computer, which must see them let go.
func TestShortcutKeysStayWhereTheyWerePressed(t *testing.T) {
	mac, pc := pairOf(t)
	pc.ToPeer()
	eventually(t, "the Mac is controlled", mac.is(Controlled))
	mac.sys.take()
	one := uint32(pageKeyboard | 0x1E)
	if pc.onKey(one, true, true) || pc.onKey(one, false, false) || pc.onButton(1, false) {
		t.Error("a key pressed before was taken")
	}
	pc.onKey(one, true, false)
	eventually(t, "typed", func() bool { return mac.sys.take() == "key:1e,true,false" })
}

func TestWaysBack(t *testing.T) {
	mac, pc := pairOf(t)
	cross := func() {
		t.Helper()
		pc.ToPeer()
		eventually(t, "crossed", func() bool { return mac.is(Controlled)() && pc.is(Controlling)() })
	}
	back := func(how string) {
		t.Helper()
		eventually(t, "back by "+how, func() bool { return mac.is(Local)() && pc.is(Local)() })
	}
	cross()
	pc.ToHere()
	back("switching here")

	cross()
	mac.settle()
	mac.onTouch()
	back("using the Mac's own keyboard")

	cross()
	for _, k := range []uint32{keyLeftCtrl, keyLeftAlt + 4, keyLeftShift} {
		pc.onKey(k, true, false)
	}
	pc.onKey(keyEscape, true, false)
	back("Ctrl+Alt+Shift+Esc")

	for _, c := range []*computer{mac, pc} { // as Windows gets locked
		cross()
		c.sys.deny(true)
		back("losing touch with " + c.cfg.Name)
		c.sys.deny(false)
	}

	mac.sys.deny(true)
	pc.ToPeer()
	back("the Mac's refusal")
	if mac.sys.take(); mac.sys.grabbing {
		t.Error("taken without permission")
	}
}

// A connection that breaks lets go of every key, and the keyboard goes back
// as it returns.
func TestReconnect(t *testing.T) {
	mac, pc := pairOf(t)
	pc.ToPeer()
	eventually(t, "crossed", mac.is(Controlled))
	pc.onKey(keyLeftShift, true, false)
	eventually(t, "Shift held", func() bool { return strings.Contains(mac.sys.take(), "key:e1,true") })
	mac.mu.Lock()
	mac.Engine.mu.Lock()
	mac.link.conn.Close()
	mac.Engine.mu.Unlock()
	mac.mu.Unlock()
	eventually(t, "Shift let go", func() bool { return strings.Contains(mac.sys.take(), "key:e1,false") })
	eventually(t, "crossed again", func() bool { return mac.is(Controlled)() && pc.is(Controlling)() })

	pc.Stop()
	eventually(t, "the Mac on its own", mac.is(Local))
	if pc.ToPeer() {
		t.Error("handed over while stopped")
	}
	pc.Start(pc.cfg) // paired before: no code this time
	eventually(t, "connected again", func() bool { return pc.Status().Connected })
	if time.Sleep(50 * time.Millisecond); pc.Status().Mode != Local {
		t.Error("crossed after being stopped")
	}
}

// The keyboard goes back to a computer that was locked or restarted, once
// someone is there, unless the user took it back meanwhile.
func TestArrival(t *testing.T) {
	pc, mac := pairOf(t) // the keyboard is the first one's, the Mac's in real life
	kept := func(why string) {
		t.Helper()
		if time.Sleep(2 * pingInterval); pc.Status().Mode != Local || mac.Status().Mode != Local {
			t.Error("crossed", why)
		}
	}
	crossed := func(why string) {
		t.Helper()
		eventually(t, "crossed "+why, func() bool { return mac.is(Controlled)() && pc.is(Controlling)() })
	}
	kept("without being asked")

	pc.ToPeer()
	crossed("when asked")
	mac.sys.deny(true)
	eventually(t, "back while locked", func() bool { return mac.is(Local)() && pc.is(Local)() })
	kept("while locked")
	mac.sys.deny(false)
	crossed("once unlocked")
	mac.onTouch() // the keyboard that typed the password
	if time.Sleep(100 * time.Millisecond); mac.Status().Mode != Controlled {
		t.Error("sent back by the keyboard that unlocked it")
	}
	mac.Engine.mu.Lock()
	mac.arrived = time.Now().Add(time.Second) // nearly over
	mac.Engine.mu.Unlock()
	mac.onTouch()
	mac.Engine.mu.Lock()
	if time.Until(mac.arrived) < arrivalTime/2 {
		t.Error("the time didn't start over with that keyboard in use")
	}
	mac.Engine.mu.Unlock()

	restart := func() { // longer than resumeTime
		mac.Stop()
		eventually(t, "back while off", pc.is(Local))
		pc.Engine.mu.Lock()
		pc.resume = time.Time{}
		pc.Engine.mu.Unlock()
	}
	restart()
	mac.settle() // only the network was gone
	mac.Start(mac.cfg)
	eventually(t, "connected", func() bool { return pc.Status().Connected })
	kept("after the user may have moved on")
	mac.Engine.mu.Lock()
	mac.arriving = true // as in a new process
	mac.Engine.mu.Unlock()
	crossed("after signing in")

	restart()
	pc.sys.click(time.Now()) // the last one there, as the keyboard came back
	mac.Engine.mu.Lock()
	mac.arriving = true
	mac.Engine.mu.Unlock()
	mac.Start(mac.cfg)
	crossed("after signing in again")
	restart()
	pc.sys.click(time.Now().Add(2 * time.Second)) // the user goes on over here
	mac.Engine.mu.Lock()
	mac.arriving = true
	mac.Engine.mu.Unlock()
	mac.Start(mac.cfg)
	eventually(t, "connected", func() bool { return pc.Status().Connected })
	kept("while the user clicks here")
	pc.ToPeer()
	crossed("when asked after that")

	restart()
	pc.ToHere()
	mac.Engine.mu.Lock()
	mac.arriving = true
	mac.Engine.mu.Unlock()
	mac.Start(mac.cfg)
	eventually(t, "connected", func() bool { return pc.Status().Connected })
	kept("after the user switched here")

	pc.ToPeer()
	crossed("when asked again")
	mac.ToPeer()
	eventually(t, "given back", func() bool { return mac.is(Local)() && pc.is(Local)() })
	kept("after the user switched back over there")
}

func TestStrangersStayOut(t *testing.T) {
	mac, pc := pairOf(t)
	stranger := newComputer(t, "Stranger")
	stranger.cfg.Dial = mac.cfg.Listen
	stranger.Start(stranger.cfg)
	eventually(t, "refused", func() bool { return errors.Is(stranger.Status().Err, ErrPairedElsewhere) })
	if st := mac.Status(); !st.Connected || st.Code != "" || !pc.Status().Connected {
		t.Error("the stranger got in the way")
	}
	// Even one that says it is the PC.
	stranger.cfg.Peer = Peer{ID: pc.cfg.Peer.ID, Name: "Mac"}
	stranger.Start(stranger.cfg)
	eventually(t, "refused again", func() bool { return errors.Is(stranger.Status().Err, ErrPairedElsewhere) })
}

// TestFixedNeverPairs: the service must not take a computer that no
// administrator agreed to, though any program could press its buttons.
func TestFixedNeverPairs(t *testing.T) {
	mac, pc := pairOf(t)
	pc.cfg.Fixed = true
	pc.Start(pc.cfg)
	eventually(t, "connected with the one paired", func() bool { return pc.Status().Connected })
	mac.cfg.Peer = Peer{} // unpaired there, so it would ask
	mac.Start(mac.cfg)
	eventually(t, "refused", func() bool { return errors.Is(pc.Status().Err, ErrPairedElsewhere) })
	if mac.Status().Code != "" || pc.Status().Code != "" {
		t.Error("shows a code")
	}
}

func TestRefusedCode(t *testing.T) {
	mac, pc := newComputer(t, "Mac"), newComputer(t, "PC")
	mac.cfg.Listen = freeAddress(t)
	pc.cfg.Dial = mac.cfg.Listen
	mac.Start(mac.cfg)
	pc.Start(pc.cfg)
	eventually(t, "a code", func() bool { return mac.Status().Code != "" && pc.Status().Code != "" })
	pc.Confirm(true)
	mac.Confirm(false)
	eventually(t, "both hear of it", func() bool {
		return errors.Is(mac.Status().Err, ErrRefused) && errors.Is(pc.Status().Err, ErrRefused)
	})
	if len(mac.peers())+len(pc.peers()) != 0 || mac.Status().Connected || pc.Status().Connected {
		t.Error("paired all the same")
	}
}

func TestIdentityIsKept(t *testing.T) {
	dir := t.TempDir()
	var ids []string
	for range 2 {
		cert, err := LoadIdentity(dir)
		if err != nil {
			t.Fatal(err)
		}
		c := newComputer(t, "")
		c.cfg.Identity = cert
		a, b := net.Pipe()
		go secure(t.Context(), a, cert, true)
		conn, err := secure(t.Context(), b, cert, false)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, identityOf(conn.ConnectionState().PeerCertificates[0]))
	}
	if ids[0] != ids[1] || len(ids[0]) != 64 {
		t.Errorf("identities %q", ids)
	}
}

func TestMalformedInput(t *testing.T) {
	for kind, body := range map[byte][]byte{msgMove: moveBody(float32(math.NaN()), 0), msgKey: {1}, msgButton: nil, msgWheel: {1, 2}, 99: {}} {
		if _, err := parseInput(kind, body); err == nil {
			t.Errorf("message %d with %v accepted", kind, body)
		}
	}
	if _, err := parseInput(msgMove, moveBody(float32(math.Inf(1)), 0)); err == nil {
		t.Error("infinite movement accepted")
	}
	if _, _, err := readMessage(strings.NewReader("\xff\xff")); err == nil {
		t.Error("oversized message accepted")
	}
}

func FuzzParseInput(f *testing.F) {
	f.Add(byte(msgKey), keyBody(keyEscape, true, false))
	f.Fuzz(func(t *testing.T, kind byte, body []byte) { parseInput(kind, body) })
}

// Every key a PC keyboard has but the few a Mac lacks must work there, and
// every key of a Mac's on the PC.
func TestKeyTables(t *testing.T) {
	missing := map[uint32]bool{}
	for scan, usage := range winScans {
		if got := winUsage(0, uint32(scan&0xFF), scan&winExtended != 0); got != usage {
			t.Errorf("scan code %x reads as %x, want %x", scan, got, usage)
		}
		if _, _, ok := winKey(usage); !ok {
			t.Errorf("usage %x can't be typed on Windows", usage)
		}
		if _, ok := macKeys[usage&0xFFFF]; !ok {
			missing[usage&0xFFFF] = true
		}
	}
	if got := winUsage(0xA1, 0x36, true); got != pageKeyboard|0xE5 {
		t.Errorf("the right Shift reads as %x", got)
	}
	for id := range missing {
		if id <= 0x67 && id != 0x66 || id >= 0xE0 {
			t.Errorf("usage %x can't be typed on a Mac", id)
		}
	}
	for code, usage := range macUsages {
		if usage&pageConsumer != pageConsumer && macKeys[usage&0xFFFF] != code {
			t.Errorf("Mac key %x reads as %x, which types %x", code, usage, macKeys[usage&0xFFFF])
		}
		if _, _, ok := winKey(usage); !ok {
			t.Errorf("Mac key %x (usage %x) can't be typed on Windows", code, usage)
		}
	}
	for usage := range winMedia {
		if _, ok := macMedia[usage]; !ok && usage&pageConsumer == pageConsumer && usage != pageConsumer|0xB7 { // Stop
			t.Errorf("media key %x can't be typed on a Mac", usage)
		}
	}
	for usage := range macModifiers {
		if swapCtrlCmd(swapCtrlCmd(usage)) != usage {
			t.Errorf("modifier %x is lost", usage)
		}
	}
}

func TestClampTo(t *testing.T) {
	screens := []screen{{0, 0, 1000, 800}, {1000, 200, 1500, 600}}
	for _, c := range [][4]float64{{500, 500, 500, 500}, {-5, 900, 0, 799}, {1200, 100, 1200, 200}, {1700, 300, 1499, 300}, {1010, 50, 999, 50}} {
		if x, y := clampTo(screens, c[0], c[1]); x != c[2] || y != c[3] {
			t.Errorf("clampTo(%v, %v) = %v, %v", c[0], c[1], x, y)
		}
	}
	if x, y := clampTo(nil, 3, 4); x != 3 || y != 4 {
		t.Error("moved without screens")
	}
}

// recorder is a handler that takes everything.
type recorder struct{ fakeSystem }

func (r *recorder) onKey(u uint32, down, rep bool) bool {
	r.Key(u, down, rep)
	return true
}
func (r *recorder) onButton(b uint8, down bool) bool { r.Button(b, down); return true }
func (r *recorder) onMove(dx, dy float32)            { r.Move(dx, dy) }
func (r *recorder) onWheel(dy, dx int32, c bool)     { r.Wheel(dy, dx, c) }
func (r *recorder) onTouch()                         { r.add("touch") }
