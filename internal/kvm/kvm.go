// Package kvm lends this computer's keyboard and mouse to the other computer
// on the same display, so that they go where the picture goes. Both run
// MonitorBar, and the one the keyboard is plugged into sends what is typed
// over the local network, encrypted, to be typed on the other.
//
// The key tables, and how input is taken and typed on either system, are
// ported from DuoInput (https://github.com/Eginn-33/DuoInput), MIT License,
// Copyright (c) 2026 VIATREE LLC: see LICENSE-DuoInput. DuoInput crosses at
// the screen's edge; here only switching the display's input does.
package kvm

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

// Mode is whose keyboard and mouse this computer is using.
type Mode int

const (
	Local       Mode = iota // its own
	Controlling             // its own go to the other computer
	Controlled              // the other computer's come here
)

// system is what the engine needs of macOS or Windows. Release may be called
// with nothing taken, and must not wait for a handler to return: the engine
// calls it with its lock held, which the handlers take.
type system interface {
	Trusted() bool        // whether input may be taken and typed at the moment
	Grab(h handler) error // take the keyboard and mouse for h
	Watch(h handler) error
	Release() // end a Grab or a Watch
	// LastClick is when this computer's mouse was last clicked, zero if
	// that can't be told.
	LastClick() time.Time

	Enter()              // the other computer's input starts coming
	Move(dx, dy float32) // as onMove tells it
	Button(b uint8, down bool)
	Wheel(dy, dx int32, continuous bool)
	Key(usage uint32, down, repeat bool)
}

// handler gets the input a system takes. Those with a result say whether to
// keep the event from this computer.
type handler interface {
	onKey(usage uint32, down, repeat bool) (take bool)
	onButton(b uint8, down bool) (take bool)
	// onMove tells a movement in widths of the display: the computers share
	// one, on which the mouse then goes as far for either, whatever their
	// resolutions.
	onMove(dx, dy float32)
	onWheel(dy, dx int32, continuous bool)
	onTouch() // someone used this computer's own keyboard or mouse during a Watch
}

// resumeTime is how long after a lost connection the keyboard still goes
// back to the other computer by itself. Later the user may have moved on.
const resumeTime = 10 * time.Second

// arrivalTime is how long after someone signed in to or unlocked a computer
// it asks for the keyboard that was meant for it. Its own keyboard, which
// typed the password, doesn't send the other back meanwhile, and makes the
// time start over: the user may go on with it, then plug it in over there.
const arrivalTime = time.Minute

// Engine connects to the other computer and moves the keyboard and mouse
// between the two.
type Engine struct {
	sys     system
	changed func()     // the status changed
	paired  func(Peer) // the user paired with another computer

	mu      sync.Mutex
	cfg     Config
	cancel  context.CancelFunc
	link    *link    // to the other computer, nil until connected
	pairing *pairing // waiting for the user, or nil
	err     error    // why there is no connection
	mode    Mode
	resume  time.Time // until when to cross as soon as connected

	// away is whether this computer's keyboard belongs with the other one,
	// where the picture is, even while it can't be there: the other computer
	// may be off or locked. It goes once someone arrives there.
	away     bool
	since    time.Time // when the keyboard last came back here, or was meant to go
	arriving bool      // nobody was seen here yet since the start, or since it was locked
	arrived  time.Time // until when someone counts as just arrived here

	sentKeys    map[uint32]uint32 // keys held here and sent, as the usage sent
	sentButtons map[uint8]bool
	keys        map[uint32]bool // keys the other computer holds here
	buttons     map[uint8]bool
}

// New makes an engine, stopped. Its callbacks run on goroutines of their own.
func New(changed func(), paired func(Peer)) *Engine { return newEngine(newSystem(), changed, paired) }

func newEngine(sys system, changed func(), paired func(Peer)) *Engine {
	return &Engine{sys: sys, changed: changed, paired: paired, arriving: true,
		sentKeys: map[uint32]uint32{}, sentButtons: map[uint8]bool{},
		keys: map[uint32]bool{}, buttons: map[uint8]bool{}}
}

// Status is what the panel shows.
type Status struct {
	Connected bool
	Mode      Mode
	Peer      string // the other computer's name, once known
	Code      string // the pairing code to compare, "" when not pairing
	Confirmed bool   // the user confirmed the code here, not there yet
	Trusted   bool
	Err       error
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := Status{Connected: e.link != nil, Mode: e.mode, Peer: e.cfg.Peer.Name, Trusted: e.sys.Trusted(), Err: e.err}
	if p := e.pairing; p != nil {
		st.Peer, st.Code, st.Confirmed = p.peer.Name, p.code, p.confirmed
	}
	return st
}

// SetSwap sets whether Ctrl and Command trade places on the other computer.
func (e *Engine) SetSwap(on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cfg.Swap = on
}

// ToPeer hands the keyboard and mouse to the other computer: this one's own,
// or back if they were the other's all along. It returns whether they went;
// if the connection comes up shortly, or someone arrives there, they go then.
func (e *Engine) ToPeer() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.away, e.since = e.cancel != nil && e.mode != Controlled, time.Now()
	return e.cross()
}

func (e *Engine) cross() bool {
	if e.link == nil {
		if e.cancel != nil {
			e.resume = time.Now().Add(resumeTime)
		}
		return false
	}
	e.resume = time.Time{}
	switch e.mode {
	case Controlled:
		e.giveBack()
	case Local:
		if !e.sys.Trusted() || e.sys.Grab(e) != nil {
			return false
		}
		clear(e.sentKeys)
		clear(e.sentButtons)
		e.setMode(Controlling)
		e.link.send(msgEnter)
	}
	return true
}

// usedSince is whether the user went on with this computer after the
// keyboard couldn't be with the other one, and would miss it here. A click
// tells: whoever waits for the other computer may well type or move the
// mouse, but clicks nothing on a screen they don't see.
func (e *Engine) usedSince() bool {
	const settling = time.Second // of the click that switched
	return e.sys.LastClick().After(e.since.Add(settling))
}

// ToHere brings this computer's keyboard and mouse back.
func (e *Engine) ToHere() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.resume, e.away = time.Time{}, false
	if e.mode == Controlling {
		e.link.send(msgLeave)
		e.toLocal()
	}
}

// giveBack returns the other computer's keyboard and mouse to it.
func (e *Engine) giveBack() {
	e.link.send(msgReturn)
	e.toLocal()
}

// toLocal stops taking or typing, letting go of every key held here for the
// other computer.
func (e *Engine) toLocal() {
	for b := range e.buttons {
		e.sys.Button(b, false)
	}
	for u := range e.keys {
		e.sys.Key(u, false, false)
	}
	clear(e.buttons)
	clear(e.keys)
	e.sys.Release()
	e.since = time.Now()
	e.setMode(Local)
}

func (e *Engine) setMode(m Mode) {
	e.mode = m
	e.notify()
}

// notify reports a change from another goroutine, as the lock is held.
func (e *Engine) notify() { go e.changed() }

// MARK: This computer's input, on the system's thread

// onKey sends a key. One pressed before the keyboard was handed over, such
// as those of the shortcut that did it, stays this computer's until it is
// let go, so neither computer is left with a key held down.
func (e *Engine) onKey(usage uint32, down, repeat bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mode != Controlling {
		return false
	}
	sent, held := e.sentKeys[usage]
	if !down {
		if held {
			delete(e.sentKeys, usage)
			e.link.send(msgKey, keyBody(sent, false, false)...)
		}
		return held
	}
	if repeat && !held {
		return false
	}
	if usage == 0 { // a key without a counterpart does nothing on either
		return true
	}
	if usage == keyEscape && e.escaping() { // the way back whatever happens
		e.away = false
		e.link.send(msgLeave)
		e.toLocal()
		return true
	}
	if !held {
		sent = usage
		if e.cfg.Swap {
			sent = swapCtrlCmd(usage)
		}
		e.sentKeys[usage] = sent
	}
	e.link.send(msgKey, keyBody(sent, true, held)...)
	return true
}

// escaping is whether Ctrl, Alt and Shift are held, for Ctrl+Alt+Shift+Esc.
func (e *Engine) escaping() bool {
	held := func(left uint32) bool {
		_, l := e.sentKeys[left]
		_, r := e.sentKeys[left+4]
		return l || r
	}
	return held(keyLeftCtrl) && held(keyLeftAlt) && held(keyLeftShift)
}

func (e *Engine) onButton(b uint8, down bool) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mode != Controlling {
		return false
	}
	if !down && !e.sentButtons[b] {
		return false // pressed before, as a click on the panel's button
	}
	if down {
		e.sentButtons[b] = true
	} else {
		delete(e.sentButtons, b)
	}
	e.link.send(msgButton, b, flag(down))
	return true
}

func (e *Engine) onMove(dx, dy float32) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mode == Controlling {
		e.link.move(dx, dy)
	}
}

func (e *Engine) onWheel(dy, dx int32, continuous bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mode == Controlling {
		e.link.send(msgWheel, wheelBody(dy, dx, continuous)...)
	}
}

func (e *Engine) onTouch() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.mode != Controlled {
		return
	}
	if now := time.Now(); now.Before(e.arrived) {
		e.arrived = now.Add(arrivalTime)
		return
	}
	e.giveBack()
}

// MARK: Whether this computer can be used

// attend looks every second whether input reaches this computer: not while
// Windows is locked, or asks for an administrator's consent.
func (e *Engine) attend(ctx context.Context) {
	for ctx.Err() == nil {
		e.check(ctx)
		sleep(ctx, pingInterval)
	}
}

func (e *Engine) check(ctx context.Context) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil {
		return
	}
	if !e.sys.Trusted() {
		e.arriving = true
		switch e.mode {
		case Controlling:
			e.away = false // whoever unlocks this computer needs its keyboard
			e.link.send(msgLeave)
			e.toLocal()
		case Controlled:
			e.link.send(msgReturn, returnForNow)
			e.toLocal()
		}
		return
	}
	if e.link == nil {
		return
	}
	if e.arriving {
		e.arriving, e.arrived = false, time.Now().Add(arrivalTime)
	}
	if time.Now().Before(e.arrived) {
		e.link.send(msgPing, pingArrived)
	}
}

// MARK: The other computer's input, on the connection's goroutine

var errMessage = errors.New("kvm: malformed message")

func (e *Engine) message(l *link, kind byte, body []byte) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.link != l {
		return net.ErrClosed
	}
	switch kind {
	case msgPing:
		if len(body) == 1 && body[0] == pingArrived && e.away && e.mode == Local {
			if e.away = !e.usedSince(); e.away {
				e.cross()
			}
		}
		return nil
	case msgEnter:
		e.away = false // the picture came here
		if e.mode != Local {
			e.toLocal()
		}
		if !e.sys.Trusted() || e.sys.Watch(e) != nil {
			l.send(msgReturn, returnForNow) // or the keyboard would type nowhere
			return nil
		}
		e.sys.Enter()
		e.setMode(Controlled)
		return nil
	case msgLeave:
		if e.mode == Controlled {
			e.toLocal()
		}
		return nil
	case msgReturn:
		e.away = e.away && len(body) == 1 && body[0] == returnForNow
		if e.mode == Controlling {
			e.toLocal()
		}
		return nil
	}
	in, err := parseInput(kind, body)
	if err != nil || e.mode != Controlled {
		return err // input still on its way after the keyboard went back is dropped
	}
	switch kind {
	case msgMove:
		e.sys.Move(in.dx, in.dy)
	case msgWheel:
		e.sys.Wheel(in.wheelY, in.wheelX, in.flag)
	case msgButton:
		if in.down {
			e.buttons[in.button] = true
		} else {
			delete(e.buttons, in.button)
		}
		e.sys.Button(in.button, in.down)
	case msgKey:
		if in.down {
			e.keys[in.usage] = true
		} else {
			delete(e.keys, in.usage)
		}
		e.sys.Key(in.usage, in.down, in.flag)
	}
	return nil
}
