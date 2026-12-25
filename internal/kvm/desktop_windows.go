//go:build windows

package kvm

import (
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procOpenInputDesktop         = user32.NewProc("OpenInputDesktop")
	procGetThreadDesktop         = user32.NewProc("GetThreadDesktop")
	procSetThreadDesktop         = user32.NewProc("SetThreadDesktop")
	procCloseDesktop             = user32.NewProc("CloseDesktop")
	procGetUserObjectInformation = user32.NewProc("GetUserObjectInformationW")
)

// desktopInterval is how often to look whether Windows changed desktops, as
// it does to lock, or to ask for an administrator's consent.
const desktopInterval = 200 * time.Millisecond

// NewForService makes an engine for a process running as SYSTEM on the
// user's screen. It reaches the sign-in and lock screens, the consent of an
// administrator, and windows running as one.
func NewForService(changed func()) *Engine {
	s := &serviceSystem{typing: make(chan func())}
	go s.typist()
	go s.followHooks()
	return newEngine(s, changed, func(Peer) {})
}

// serviceSystem is winSystem on whichever desktop is in use. A thread is on
// one desktop, so typing has a thread that moves along, and the hooks start
// over on a thread of the new one.
type serviceSystem struct {
	winSystem // the typist's
	typing    chan func()

	mu    sync.Mutex
	taken *hookRun // by Grab or Watch until Release
	on    string   // the desktop its hooks are on, "" if they failed to follow
}

func (s *serviceSystem) typist() {
	runtime.LockOSThread()
	d := &desktop{}
	for do := range s.typing {
		d.follow() // should it fail, the one before is as good as any
		do()
	}
}

func (s *serviceSystem) do(f func()) {
	done := make(chan struct{})
	s.typing <- func() { f(); close(done) }
	<-done
}

// Trusted is always true: there is no desktop it doesn't reach.
func (s *serviceSystem) Trusted() bool { return true }

func (s *serviceSystem) Enter()              { s.do(s.winSystem.Enter) }
func (s *serviceSystem) Move(dx, dy float32) { s.do(func() { s.winSystem.Move(dx, dy) }) }
func (s *serviceSystem) Button(b uint8, down bool) {
	s.do(func() { s.winSystem.Button(b, down) })
}
func (s *serviceSystem) Wheel(dy, dx int32, continuous bool) {
	s.do(func() { s.winSystem.Wheel(dy, dx, continuous) })
}
func (s *serviceSystem) Key(usage uint32, down, repeat bool) {
	s.do(func() { s.winSystem.Key(usage, down, repeat) })
}

func (s *serviceSystem) Grab(h handler) error  { return s.take(h, true) }
func (s *serviceSystem) Watch(h handler) error { return s.take(h, false) }

func (s *serviceSystem) take(h handler, grab bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hook(h, grab)
}

func (s *serviceSystem) hook(h handler, grab bool) error {
	r := &hookRun{h: h, grab: grab, desktop: &desktop{}}
	if err := startHooks(r); err != nil {
		s.on = ""
		return err
	}
	s.taken, s.on = r, r.desktop.name
	return nil
}

func (s *serviceSystem) Release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.taken = nil
	s.winSystem.Release()
}

func (s *serviceSystem) followHooks() {
	for range time.Tick(desktopInterval) {
		s.mu.Lock()
		if s.taken != nil {
			if name := inputDesktop(); name != "" && name != s.on {
				s.winSystem.Release()
				s.hook(s.taken.h, s.taken.grab) // tried again next time if it fails
			}
		}
		s.mu.Unlock()
	}
}

// desktop is the one a thread moved to, which must have neither windows nor
// hooks when it does.
type desktop struct {
	name          string
	handle, first uintptr
}

// follow moves the calling thread to the desktop in use.
func (d *desktop) follow() error {
	h, name, err := openInputDesktop()
	if err != nil {
		return err
	}
	if name == d.name {
		procCloseDesktop.Call(h)
		return nil
	}
	if d.first == 0 {
		d.first, _, _ = procGetThreadDesktop.Call(uintptr(windows.GetCurrentThreadId()))
	}
	if ok, _, err := procSetThreadDesktop.Call(h); ok == 0 {
		procCloseDesktop.Call(h)
		return err
	}
	if d.handle != 0 {
		procCloseDesktop.Call(d.handle)
	}
	d.handle, d.name = h, name
	return nil
}

// close moves the thread back to where it began.
func (d *desktop) close() {
	procSetThreadDesktop.Call(d.first)
	procCloseDesktop.Call(d.handle)
}

func openInputDesktop() (handle uintptr, name string, err error) {
	const genericAll = 0x10000000 // less is refused while Windows is locked
	handle, _, err = procOpenInputDesktop.Call(0, 0, genericAll)
	if handle == 0 {
		return 0, "", err
	}
	const uoiName = 2
	var buf [256]uint16
	var need uint32
	procGetUserObjectInformation.Call(handle, uoiName, uintptr(unsafe.Pointer(&buf)), unsafe.Sizeof(buf), uintptr(unsafe.Pointer(&need)))
	return handle, windows.UTF16ToString(buf[:]), nil
}

// inputDesktop is the name of the desktop in use, "" if it can't be told.
func inputDesktop() string {
	h, name, err := openInputDesktop()
	if err != nil {
		return ""
	}
	procCloseDesktop.Call(h)
	return name
}
