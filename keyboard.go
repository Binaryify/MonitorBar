package main

import (
	"errors"
	"io"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/binaryify/MonitorBar/internal/inputservice"
	"github.com/binaryify/MonitorBar/internal/kvm"
	"github.com/binaryify/MonitorBar/internal/mediakeys"
	"github.com/binaryify/MonitorBar/internal/mitv"
	"github.com/binaryify/MonitorBar/locales"
)

// keyboardSettings are for lending the keyboard and mouse to the other
// computer on the display, as its input changes.
type keyboardSettings struct {
	On      bool     `json:"on"`
	Address string   `json:"address,omitempty"` // the Mac's, on Windows
	Peer    kvm.Peer `json:"peer,omitzero"`     // the computer paired with
	Swap    bool     `json:"swap"`              // Ctrl and Command trade places there
}

// keyboardSharer is kvm.Engine, the service that has one, or a test's.
type keyboardSharer interface {
	Start(kvm.Config)
	Stop()
	Status() kvm.Status
	Confirm(same bool)
	SetSwap(on bool)
	ToPeer() bool
	ToHere()
}

const canShareKeyboard = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// keyboardService is the Windows service that shares the keyboard in place
// of MonitorBar, to reach the lock screen and administrators' windows.
type keyboardService struct {
	present bool // installed
	busy    bool // being installed or removed, as the user is asked for consent
}

// openKeyboard begins sharing, through the service if there is one.
func (s *store) openKeyboard() {
	changed := func() { s.post(s.keyboardChanged) }
	if s.service.present {
		s.keyboard = inputservice.NewClient(changed)
	} else {
		s.keyboard = kvm.New(changed, func(p kvm.Peer) { s.post(func() { s.keyboardPaired(p) }) })
	}
	s.startKeyboard()
}

// closeKeyboard ends what MonitorBar does itself: the service goes on.
func (s *store) closeKeyboard() {
	if c, ok := s.keyboard.(io.Closer); ok {
		c.Close()
	} else {
		s.keyboard.Stop()
	}
}

// setKeyboardService installs the service, again if it is outdated, or
// removes it, and then does what depends on that.
func (s *store) setKeyboardService(on bool, then func()) {
	if s.service.busy {
		return
	}
	s.service.busy = true
	s.dirty = true
	s.save()          // the service reads the settings
	s.closeKeyboard() // two of this computer would take turns
	go func() {
		var err error
		if on {
			err = inputservice.Install(dataDir())
		} else {
			err = inputservice.Uninstall()
		}
		present := inputservice.Installed()
		s.post(func() {
			s.service = keyboardService{present: present}
			if err != nil {
				s.notice = locales.NoticeKeyboardService()
			} else if then != nil {
				then()
			}
			s.openKeyboard()
		})
	}()
}

// startKeyboard connects to the other computer, or stops, as the settings
// say. The Mac listens and Windows connects, whose firewall would ask about
// a program that listens.
func (s *store) startKeyboard() {
	if s.keyboard == nil {
		return
	}
	k := s.prefs.Keyboard
	if !k.On {
		s.keyboard.Stop()
		return
	}
	id, err := kvm.LoadIdentity(dataDir())
	if err != nil {
		s.notice = locales.NoticeKeyboardKey()
		return
	}
	name, _ := os.Hostname()
	cfg := kvm.Config{Name: strings.TrimSuffix(name, ".local"), Identity: id, Peer: k.Peer, Swap: k.Swap}
	if runtime.GOOS == "darwin" {
		cfg.Listen = kvm.ListenAddress
	} else {
		cfg.Dial = k.Address
	}
	s.keyboard.Start(cfg)
}

func (s *store) setKeyboard(on bool) {
	s.prefs.Keyboard.On, s.dirty = on, true
	if on && mediakeys.Supported && s.keyboard != nil && !mediakeys.Trusted() {
		mediakeys.RequestAccess()
	}
	s.startKeyboard()
	s.checkKeyboardAccess()
}

// checkKeyboardAccess runs every second, as the media keys' check does.
func (s *store) checkKeyboardAccess() {
	s.keyboardDenied = s.prefs.Keyboard.On && s.keyboard != nil && mediakeys.Supported && !mediakeys.Trusted()
}

func (s *store) keyboardPaired(p kvm.Peer) {
	s.prefs.Keyboard.Peer, s.dirty = p, true
	s.save()
}

func (s *store) unpairKeyboard() {
	forget := func() { s.prefs.Keyboard.Peer, s.dirty = kvm.Peer{}, true }
	if s.service.present { // it knows no other computer
		s.setKeyboardService(false, forget)
		return
	}
	forget()
	s.startKeyboard()
}

// keyboardFollows takes the keyboard and mouse where a display's picture
// went: to the other computer with its input, else back here.
func (s *store) keyboardFollows(o *output, input int) {
	peer := s.prefs.display(o.monitor.Key).PeerInput
	if s.keyboard == nil || !s.prefs.Keyboard.On || peer == 0 {
		return
	}
	if input != peer {
		s.keyboard.ToHere()
	} else if !s.keyboard.ToPeer() {
		s.keyboardStayed()
	}
}

// keyboardStayed says why the keyboard didn't follow.
func (s *store) keyboardStayed() {
	s.notice = locales.NoticeKeyboardStayed()
	if !s.keyboard.Status().Connected { // it goes once someone signs in there
		s.notice = locales.NoticeKeyboardLater()
	}
}

// keyboardChanged hears of every change of the engine's status.
func (s *store) keyboardChanged() {
	if s.notice == locales.NoticeKeyboardLater() && s.keyboard.Status().Connected {
		s.notice = ""
	}
}

// peerInput is the input the other computer is on, 0 when it isn't known.
func (s *store) peerInput() int {
	peer := s.prefs.display(s.monitor.Key).PeerInput
	if slices.ContainsFunc(s.sources(), func(src mitv.Source) bool { return src.ID == peer }) {
		return peer
	}
	return 0
}

// goToPeer switches to the other computer: the display's picture, with the
// keyboard and mouse after it, or only those when its input isn't known.
func (s *store) goToPeer() {
	if peer := s.peerInput(); peer != 0 {
		s.switchInput(peer)
	} else if !s.keyboard.ToPeer() {
		s.keyboardStayed()
	}
}

// MARK: 键鼠

// keyboard is the tab of the keyboard and mouse that follow the input.
func (p *panel) keyboard(c *ui.Context) {
	p.keyboardStatus(c)
	if k := &p.s.prefs.Keyboard; k.On && p.s.keyboard != nil && k.Peer.ID != "" {
		p.keyboardOptions(c)
	}
	p.keyboardHelpCard(c)
}

// keyboardNote is a remark below what it is about.
func keyboardNote(c *ui.Context, text string) {
	ui.Text(c, text).FontSize(10).TextColor(c.Theme().TextMuted)
}

// keyboardStatus turns sharing on, pairs, and hands the keyboard over.
func (p *panel) keyboardStatus(c *ui.Context) {
	s := p.s
	k := &s.prefs.Keyboard
	card(c.Key("keyboard-card"), func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			icon(c, "keyboard").FontSize(13)
			ui.Text(c, locales.Keyboard()).FontSize(12).FontWeight(600).Grow(1)
			if on := k.On; ui.Switch(c.Key("keyboard"), &on).Label(locales.Keyboard()).Changed() {
				s.setKeyboard(on)
			}
		})
		if !k.On || s.keyboard == nil {
			keyboardNote(c, locales.KeyboardNote())
			return
		}
		st := s.keyboard.Status()
		if runtime.GOOS == "windows" && !st.Connected && st.Code == "" {
			p.keyboardAddress(c)
		}
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			dot := ui.Box(c).Size(7, 7).Radius(4).Background(tint(c, 0.3))
			if st.Connected {
				dot.Background(c.Theme().Accent)
			}
			ui.Text(c, keyboardState(st, k)).FontSize(11).Grow(1).Basis(0)
		})
		if st.Code != "" {
			p.keyboardCode(c, st)
			return
		}
		if k.Peer.ID == "" {
			return
		}
		// Without a connection only the picture would go, which Overview's inputs do.
		e := chip(c.Key("keyboard-go"), st.Connected).Height(34).Disabled(!st.Connected)
		e.Children(func() { ui.Text(c, locales.KeyboardGo()).FontSize(12).FontWeight(500).SingleLine() })
		if e.Clicked() && st.Connected {
			s.goToPeer()
		}
		keyboardNote(c, locales.KeyboardEscape())
	})
}

// keyboardCode is for the user to compare on both computers.
func (p *panel) keyboardCode(c *ui.Context, st kvm.Status) {
	ui.Text(c, st.Code).FontSize(26).FontWeight(600).FontFeatures("tnum").LetterSpacing(2)
	if st.Confirmed {
		return
	}
	ui.Row(c).Gap(6).Children(func() {
		for _, same := range []bool{true, false} {
			label := locales.KeyboardCodeSame()
			if !same {
				label = locales.KeyboardCodeDiffers()
			}
			e := chip(c.Key(label), same).Height(30).Grow(1).Basis(0)
			e.Children(func() { ui.Text(c, label).FontSize(11).FontWeight(500).SingleLine() })
			if e.Clicked() {
				p.s.keyboard.Confirm(same)
			}
		}
	})
}

// keyboardOptions are for the computer paired with.
func (p *panel) keyboardOptions(c *ui.Context) {
	s := p.s
	k := &s.prefs.Keyboard
	card(c.Key("keyboard-options"), func() {
		cardTitle(c, locales.KeyboardOptions(), "sliders", "")
		p.keyboardInput(c)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.KeyboardSwap()).FontSize(11).Grow(1)
			if ui.Switch(c.Key("keyboard-swap"), &k.Swap).Label(locales.KeyboardSwap()).Changed() {
				s.dirty = true
				s.keyboard.SetSwap(k.Swap)
			}
		})
		if inputservice.Supported {
			p.keyboardServiceRow(c)
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.KeyboardPairedWith(k.Peer.Name)).FontSize(11).Grow(1).Basis(0).SingleLine()
			e := chip(c.Key("keyboard-unpair"), false).Height(28).PaddingX(12)
			e.Children(func() { ui.Text(c, locales.KeyboardUnpair()).FontSize(11).FontWeight(500).SingleLine() })
			if e.Clicked() {
				s.unpairKeyboard()
			}
		})
	})
}

// keyboardHelpCard explains setting it up and using it: open until the
// computers are paired, then for the user to open.
func (p *panel) keyboardHelpCard(c *ui.Context) {
	open := p.keyboardHelp != (p.s.prefs.Keyboard.Peer.ID == "")
	card(c.Key("keyboard-help-card"), func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			icon(c, "help").FontSize(13)
			ui.Text(c, locales.KeyboardHelp()).FontSize(12).FontWeight(600).Grow(1)
			label := locales.KeyboardHelpShow()
			if open {
				label = locales.KeyboardHelpHide()
			}
			e := chip(c.Key("keyboard-help"), false).Height(24).PaddingX(10)
			e.Children(func() { ui.Text(c, label).FontSize(10).FontWeight(500).SingleLine() })
			if e.Clicked() {
				p.keyboardHelp = !p.keyboardHelp
			}
		})
		if open {
			keyboardHelp(c)
		}
	})
}

// keyboardServiceRow offers the service, and to replace one that is too old.
func (p *panel) keyboardServiceRow(c *ui.Context) {
	s := p.s
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.KeyboardService()).FontSize(11).Grow(1)
		on := s.service.present != s.service.busy // where it is going
		if ui.Switch(c.Key("keyboard-service"), &on).Label(locales.KeyboardService()).Disabled(s.service.busy).Changed() {
			s.setKeyboardService(on, nil)
		}
	})
	old, _ := s.keyboard.(interface{ Outdated() bool })
	text := locales.KeyboardServiceNote()
	switch {
	case s.service.busy:
		text = locales.KeyboardServiceBusy()
	case old != nil && old.Outdated():
		text = locales.KeyboardServiceOutdated()
		e := chip(c.Key("keyboard-service-update"), true).Height(28)
		e.Children(func() { ui.Text(c, locales.KeyboardServiceUpdate()).FontSize(11).FontWeight(500).SingleLine() })
		if e.Clicked() {
			s.setKeyboardService(true, nil)
		}
	}
	keyboardNote(c, text)
}

// keyboardHelp is what the help card says.
func keyboardHelp(c *ui.Context) {
	list := func(title string, numbered bool, items ...string) {
		ui.Text(c, title).FontSize(11).FontWeight(600)
		for i, item := range items {
			mark := "•"
			if numbered {
				mark = strconv.Itoa(i+1) + "."
			}
			ui.Row(c).Gap(4).AlignItems(ui.Start).Children(func() {
				ui.Text(c, mark).FontSize(11).TextColor(c.Theme().TextMuted).Width(14)
				ui.Text(c, item).FontSize(11).Grow(1).Basis(0)
			})
		}
	}
	ui.Column(c.Key("keyboard-help-text")).Gap(6).Children(func() {
		list(locales.KeyboardHelpSetup(), true, locales.KeyboardHelpTurnOn(), locales.KeyboardHelpConnect(),
			locales.KeyboardHelpPair(), locales.KeyboardHelpInput())
		list(locales.KeyboardHelpUse(), false, locales.KeyboardHelpGo(), locales.KeyboardHelpBack(),
			locales.KeyboardHelpSwap(), locales.KeyboardHelpRescue(), locales.KeyboardHelpLimits())
	})
}

// keyboardAddress is where Windows finds the Mac.
func (p *panel) keyboardAddress(c *ui.Context) {
	s := p.s
	k := &s.prefs.Keyboard
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		input := ui.TextInput(c.Key("keyboard-address"), &k.Address).Label(locales.KeyboardAddress()).
			Placeholder(locales.KeyboardAddress()).Grow(1)
		if input.Changed() {
			s.dirty = true
		}
		e := chip(c.Key("keyboard-connect"), false).Height(28).PaddingX(12)
		e.Children(func() { ui.Text(c, locales.KeyboardConnect()).FontSize(11).FontWeight(500).SingleLine() })
		if e.Clicked() || input.Submitted() {
			k.Address = strings.TrimSpace(k.Address)
			s.startKeyboard()
		}
	})
}

// keyboardInput chooses the input the other computer is on.
func (p *panel) keyboardInput(c *ui.Context) {
	s := p.s
	sources := s.sources()
	if len(sources) == 0 {
		keyboardNote(c, locales.KeyboardNoInputs())
		return
	}
	d := s.prefs.display(s.monitor.Key)
	labels := []string{locales.KeyboardInputNone()}
	for _, src := range sources {
		labels = append(labels, src.Name)
	}
	chosen := labels[0]
	for i, src := range sources {
		if src.ID == d.PeerInput {
			chosen = labels[i+1]
		}
	}
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.KeyboardInput()).FontSize(11).Grow(1)
		if ui.Select(c.Key("keyboard-input"), &chosen, labels).Label(locales.KeyboardInput()).Width(130).Changed() {
			d.PeerInput, s.dirty = 0, true
			if i := slices.Index(labels, chosen); i > 0 {
				d.PeerInput = sources[i-1].ID
			}
		}
	})
	if d.PeerInput == 0 { // connected, but nothing would happen yet
		ui.Text(c, locales.KeyboardInputMissing()).FontSize(10).TextColor(c.Theme().Accent)
	}
}

// keyboardState says how the connection to the other computer is, and what
// to do about it.
func keyboardState(st kvm.Status, k *keyboardSettings) string {
	switch {
	case st.Confirmed:
		return locales.KeyboardConfirmThere(st.Peer)
	case st.Code != "":
		return locales.KeyboardCompare(st.Peer)
	case st.Mode == kvm.Controlling:
		return locales.KeyboardThere(st.Peer)
	case st.Mode == kvm.Controlled:
		return locales.KeyboardHere(st.Peer)
	case st.Connected:
		return locales.KeyboardConnected(st.Peer)
	case errors.Is(st.Err, kvm.ErrPairedElsewhere):
		return locales.KeyboardPairedElsewhere()
	case errors.Is(st.Err, kvm.ErrRefused):
		return locales.KeyboardRefused()
	case runtime.GOOS == "darwin":
		if st.Err != nil {
			return locales.KeyboardPortTaken(kvm.Port)
		}
		if k.Peer.ID != "" {
			return locales.KeyboardAbsent(k.Peer.Name)
		}
		return locales.KeyboardWaiting(strings.Join(kvm.LocalAddresses(), " / "))
	case k.Address == "":
		return locales.KeyboardNoAddress()
	case st.Err != nil:
		return locales.KeyboardUnreachable(k.Address)
	}
	return locales.KeyboardConnecting()
}
