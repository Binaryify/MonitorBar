package main

import (
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/binaryify/MonitorBar/internal/kvm"
	"github.com/binaryify/MonitorBar/internal/mitv"
)

// fakeKeyboard records what the panel asks of the engine.
type fakeKeyboard struct {
	status kvm.Status
	did    []string
	stuck  bool
}

func (f *fakeKeyboard) add(what string)      { f.did = append(f.did, what) }
func (f *fakeKeyboard) Start(cfg kvm.Config) { f.add("start " + cfg.Peer.Name + cfg.Dial) }
func (f *fakeKeyboard) Stop()                { f.add("stop") }
func (f *fakeKeyboard) Status() kvm.Status   { return f.status }
func (f *fakeKeyboard) ToHere()              { f.add("here") }
func (f *fakeKeyboard) ToPeer() bool         { f.add("peer"); return !f.stuck }
func (f *fakeKeyboard) SetSwap(on bool)      { f.add(map[bool]string{true: "swap", false: "keep"}[on]) }
func (f *fakeKeyboard) Confirm(same bool) {
	f.add(map[bool]string{true: "same", false: "differs"}[same])
}

func (f *fakeKeyboard) take() []string {
	did := f.did
	f.did = nil
	return did
}

func keyboardPanel(t *testing.T) (*panel, *fakeKeyboard) {
	if !canShareKeyboard {
		t.Skip("not on this system")
	}
	home := t.TempDir() // where the computer's key gets written
	t.Setenv("HOME", home)
	t.Setenv("AppData", home)
	p, _ := testPanel(t)
	k := &fakeKeyboard{status: kvm.Status{Connected: true, Peer: "DESKTOP", Trusted: true}}
	p.maxContent = 1000
	p.s.keyboard = k
	p.s.prefs.Tab = "keyboard"
	p.s.prefs.Keyboard = keyboardSettings{On: true, Swap: true, Peer: kvm.Peer{ID: "id", Name: "DESKTOP"}}
	return p, k
}

func TestKeyboardFollowsInput(t *testing.T) {
	p, k := keyboardPanel(t)
	s := p.s
	s.keyboardFollows(s.output, 29)
	if did := k.take(); did != nil {
		t.Errorf("without the other computer's input: %q", did)
	}
	s.prefs.display(s.monitor.Key).PeerInput = 29
	s.keyboardFollows(s.output, 29)
	s.keyboardFollows(s.output, 23)
	if did := k.take(); !slices.Equal(did, []string{"peer", "here"}) || s.notice != "" {
		t.Errorf("did %q, notice %q", did, s.notice)
	}
	k.stuck = true
	for _, connected := range []bool{true, false} {
		k.status.Connected = connected
		s.keyboardFollows(s.output, 29)
		if later := s.notice == "另一台电脑还没连上。先用接在它上面的键盘登录，键鼠随后会自动跟过去"; s.notice == "" || later == connected {
			t.Errorf("connected %v: notice %q", connected, s.notice)
		}
	}
	k.status.Connected = true
	if s.keyboardChanged(); s.notice != "" {
		t.Errorf("connected since, still says %q", s.notice)
	}
	k.take()
	s.prefs.Keyboard.On = false
	s.keyboardFollows(s.output, 29)
	if did := k.take(); did != nil {
		t.Errorf("turned off: %q", did)
	}
}

// TestGoToPeer: the button switches the picture, which the keyboard follows
// once the display answers (TestKeyboardFollowsInput). It does nothing until
// the other computer is connected.
func TestGoToPeer(t *testing.T) {
	p, k := keyboardPanel(t)
	s := p.s
	s.link = mitv.New("127.0.0.1") // nothing answers there
	s.prefs.display(s.monitor.Key).PeerInput = 29
	before := s.input
	k.status.Connected = false
	tt := newTester(p)
	tt.Click("立即切过去") // may refuse, as the button is disabled
	if did := k.take(); s.input != before || did != nil {
		t.Errorf("not connected: input %d, did %q", s.input, did)
	}
	k.status.Connected = true
	tt.Frame()
	if err := tt.Click("立即切过去"); err != nil {
		t.Fatal(err)
	}
	if did := k.take(); s.input != 29 || did != nil {
		t.Errorf("input %d, did %q before the display answered", s.input, did)
	}
}

func TestKeyboardCard(t *testing.T) {
	p, k := keyboardPanel(t)
	k.status = kvm.Status{Peer: "DESKTOP", Code: "123 456", Trusted: true}
	p.s.prefs.Keyboard.Peer = kvm.Peer{}
	tt := newTester(p)
	if !tt.HasText("123 456") {
		t.Fatalf("no code in %q", tt.Texts())
	}
	if err := tt.Click("一样，配对"); err != nil {
		t.Fatal(err)
	}
	k.status, p.s.prefs.Keyboard.Peer = kvm.Status{Connected: true, Peer: "DESKTOP", Trusted: true}, kvm.Peer{ID: "id", Name: "DESKTOP"}
	for range 3 {
		tt.Frame()
	}
	for _, want := range []string{"已连接 DESKTOP", "另一台电脑的输入源"} {
		if !tt.HasText(want) {
			t.Errorf("missing %q in %q", want, tt.Texts())
		}
	}
	if !tt.HasText("还差一步：选择另一台电脑接在显示器的哪个接口，否则切换时键鼠不会跟随") {
		t.Error("no word of the input to choose")
	}
	for _, open := range []bool{true, false} {
		if err := tt.Click(map[bool]string{true: "展开", false: "收起"}[open]); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tt.HasText("首次设置（只需一次）") != open {
			t.Errorf("help open: want %v in %q", open, tt.Texts())
		}
	}
	inputs := p.s.inputs
	p.s.inputs = nil
	if tt.Frame(); !tt.HasText("这台显示器的输入源不能在 MonitorBar 里切换，键鼠只能用「立即切过去」切换") {
		t.Errorf("no word of the missing inputs in %q", tt.Texts())
	}
	p.s.inputs = inputs
	tt.Frame()
	if err := tt.Click("立即切过去"); err != nil {
		t.Fatal(err)
	}
	if did := k.take(); !slices.Equal(did, []string{"same", "peer"}) {
		t.Errorf("did %q", did)
	}
	if err := tt.Click("取消配对"); err != nil {
		t.Fatal(err)
	}
	if p.s.prefs.Keyboard.Peer != (kvm.Peer{}) {
		t.Error("still paired")
	}
}

func TestKeyboardSettings(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AppData", t.TempDir())
	s := loadSettings()
	if s.Keyboard != (keyboardSettings{}) {
		t.Errorf("on or swapping from the start: %+v", s.Keyboard)
	}
	if err := json.Unmarshal([]byte(`{"keyboard":{"on":true,"swap":true,"peer":{"id":"x","name":"PC"}}}`), s); err != nil ||
		s.Keyboard != (keyboardSettings{On: true, Swap: true, Peer: kvm.Peer{ID: "x", Name: "PC"}}) {
		t.Errorf("settings read back: %+v, %v", s.Keyboard, err)
	}
}

// TestKeyboardSnapshots writes the card's states to $MONITORBAR_SNAPSHOTS, to
// look at.
func TestKeyboardSnapshots(t *testing.T) {
	dir := os.Getenv("MONITORBAR_SNAPSHOTS")
	if dir == "" {
		t.Skip("set MONITORBAR_SNAPSHOTS to a directory")
	}
	for name, st := range map[string]kvm.Status{
		"waiting": {}, "pairing": {Code: "123 456", Peer: "DESKTOP-01"}, "connected": {Connected: true, Peer: "DESKTOP-01"},
		"help": {Connected: true, Peer: "DESKTOP-01"}, "absent": {},
	} {
		p, k := keyboardPanel(t)
		k.status = st
		if !st.Connected && name != "absent" {
			p.s.prefs.Keyboard.Peer = kvm.Peer{}
		}
		if name != "help" {
			p.s.prefs.display("mi").PeerInput = 29
		}
		p.keyboardHelp = name == "help"
		tt := newTester(p)
		tt.SetScale(2)
		tt.Frame()
		img := tt.Image()
		f, err := os.Create(filepath.Join(dir, "keyboard-"+name+"-"+runtime.GOOS+".png"))
		if err != nil {
			t.Fatal(err)
		}
		if err := png.Encode(f, img.SubImage(image.Rect(0, 200, img.Bounds().Dx(), 1300))); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}
