package main

import (
	"errors"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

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

// keyboardSharer is kvm.Engine, or a test's.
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
	s.prefs.Keyboard.Peer, s.dirty = kvm.Peer{}, true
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

// keyboard is the card of the keyboard and mouse that follow the input.
func (p *panel) keyboard(c *ui.Context) {
	s := p.s
	k := &s.prefs.Keyboard
	if !canShareKeyboard || !k.On && len(s.sources()) == 0 { // no input to follow
		return
	}
	note := func(text string) { ui.Text(c, text).FontSize(10).TextColor(c.Theme().TextMuted) }
	card(c.Key("keyboard-card"), func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			icon(c, "keyboard").FontSize(13)
			ui.Text(c, locales.Keyboard()).FontSize(12).FontWeight(600)
			help := chip(c.Key("keyboard-help"), p.keyboardHelp).Size(20, 20).Radius(10).
				Tooltip(locales.KeyboardHelp()).Label(locales.KeyboardHelp())
			help.Children(func() { icon(c, "help").FontSize(12) })
			if help.Clicked() {
				p.keyboardHelp = !p.keyboardHelp
			}
			ui.Box(c).Grow(1)
			if on := k.On; ui.Switch(c.Key("keyboard"), &on).Label(locales.Keyboard()).Changed() {
				s.setKeyboard(on)
			}
		})
		if p.keyboardHelp {
			keyboardHelp(c)
		}
		if !k.On || s.keyboard == nil {
			note(locales.KeyboardNote())
			return
		}
		st := s.keyboard.Status()
		if runtime.GOOS == "windows" && !st.Connected && st.Code == "" {
			p.keyboardAddress(c)
		}
		note(keyboardStatus(st, k))
		if st.Code != "" {
			ui.Text(c, st.Code).FontSize(26).FontWeight(600).FontFeatures("tnum").LetterSpacing(2)
			if !st.Confirmed {
				ui.Row(c).Gap(6).Children(func() {
					for _, same := range []bool{true, false} {
						label := locales.KeyboardCodeSame()
						if !same {
							label = locales.KeyboardCodeDiffers()
						}
						e := chip(c.Key(label), same).Height(30).Grow(1).Basis(0)
						e.Children(func() { ui.Text(c, label).FontSize(11).FontWeight(500).SingleLine() })
						if e.Clicked() {
							s.keyboard.Confirm(same)
						}
					}
				})
			}
			return
		}
		if k.Peer.ID == "" {
			return
		}
		p.keyboardInput(c)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.KeyboardSwap()).FontSize(11).Grow(1)
			if ui.Switch(c.Key("keyboard-swap"), &k.Swap).Label(locales.KeyboardSwap()).Changed() {
				s.dirty = true
				s.keyboard.SetSwap(k.Swap)
			}
		})
		ui.Row(c).Gap(6).Children(func() {
			can := st.Connected || s.peerInput() != 0 // the picture goes to one that is off or locked too
			e := chip(c.Key("keyboard-go"), false).Height(30).Grow(1).Basis(0).Disabled(!can)
			e.Children(func() { ui.Text(c, locales.KeyboardGo()).FontSize(11).FontWeight(500).SingleLine() })
			if e.Clicked() && can {
				s.goToPeer()
			}
			e = chip(c.Key("keyboard-unpair"), false).Height(30).Grow(1).Basis(0)
			e.Children(func() { ui.Text(c, locales.KeyboardUnpair()).FontSize(11).FontWeight(500).SingleLine() })
			if e.Clicked() {
				s.unpairKeyboard()
			}
		})
		note(locales.KeyboardEscape())
	})
}

// keyboardHelp explains setting it up and using it. It stays open meanwhile,
// as a tooltip would not: the steps go back and forth between two computers.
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
	ui.Column(c.Key("keyboard-help-text")).Gap(6).Padding(10).Radius(9).Background(tint(c, 0.05)).Children(func() {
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

// keyboardStatus says how the connection to the other computer is, and what
// to do about it.
func keyboardStatus(st kvm.Status, k *keyboardSettings) string {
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
