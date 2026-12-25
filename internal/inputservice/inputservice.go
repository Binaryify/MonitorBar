// Package inputservice runs the keyboard sharing of package kvm as a Windows
// service, which starts before anyone signs in and reaches what MonitorBar
// itself can't: the sign-in and lock screens, the consent of an
// administrator, and windows running as one.
//
// The service is a copy of MonitorBar.exe where only administrators can
// write. It starts an agent as SYSTEM on the screen in use, which holds the
// connection to the other computer. MonitorBar then only tells it what to
// do, through a named pipe.
//
// Any program of the user's can reach that pipe, so it must not let one act
// as an administrator: it neither types nor pairs. The computer to connect
// to is the one paired with when an administrator installed the service.
package inputservice

import (
	"errors"
	"net"
	"net/rpc"
	"sync"
	"time"

	"github.com/binaryify/MonitorBar/internal/kvm"
)

// Flag is the argument that makes MonitorBar.exe run Main.
const Flag = "--input-service"

// version is raised when the service has to be replaced, which asks the user
// for an administrator's consent: with a change here or in package kvm that
// matters to it, not with every release.
const version = 1

// Settings are what MonitorBar may change without an administrator.
type Settings struct {
	On      bool
	Address string // where the other computer is, known by its key wherever that is
	Swap    bool
}

// Report is kvm.Status in transit.
type Report struct {
	Serial    int // counts the changes
	Version   int
	Connected bool
	Mode      kvm.Mode
	Elsewhere bool   // the other computer is paired with another one
	Err       string // any other reason for there being no connection
}

const (
	statusTime = 20 * time.Second // the longest a Status waits for a change
	callTime   = 2 * time.Second  // the panel waits for an answer meanwhile
	redialTime = time.Second
)

// engine is kvm.Engine, or a test's.
type engine interface {
	Start(kvm.Config)
	Stop()
	Status() kvm.Status
	SetSwap(on bool)
	ToPeer() bool
	ToHere()
}

// MARK: The agent's end

// Remote is what MonitorBar can ask of the agent.
type Remote struct {
	engine engine
	config func(Settings) kvm.Config
	keep   func(Settings) // for the next start

	mu       sync.Mutex
	settings Settings
	serial   int
	change   chan struct{} // closed with the next one
}

func newRemote(config func(Settings) kvm.Config, keep func(Settings)) *Remote {
	return &Remote{config: config, keep: keep, change: make(chan struct{})}
}

// changed is the engine's callback.
func (r *Remote) changed() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.serial++
	close(r.change)
	r.change = make(chan struct{})
}

// apply starts, stops or adjusts the engine. The same settings again, as
// when MonitorBar opens, leave the connection alone.
func (r *Remote) apply(s Settings, first bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	before := r.settings
	r.settings = s
	switch {
	case s == before && !first:
		return
	case !s.On:
		r.engine.Stop()
	case first || !before.On || s.Address != before.Address:
		r.engine.Start(r.config(s))
	default:
		r.engine.SetSwap(s.Swap)
	}
	if !first {
		r.keep(s)
	}
}

func (r *Remote) Configure(s Settings, _ *struct{}) error {
	r.apply(s, false)
	return nil
}

func (r *Remote) ToPeer(_ struct{}, went *bool) error {
	*went = r.engine.ToPeer()
	return nil
}

func (r *Remote) ToHere(struct{}, *struct{}) error {
	r.engine.ToHere()
	return nil
}

// Status answers once there is a change after the one seen, or after a while.
func (r *Remote) Status(seen int, out *Report) error {
	r.mu.Lock()
	change, serial := r.change, r.serial
	r.mu.Unlock()
	if serial == seen {
		select {
		case <-change:
		case <-time.After(statusTime):
		}
		r.mu.Lock()
		serial = r.serial
		r.mu.Unlock()
	}
	st := r.engine.Status()
	*out = Report{Serial: serial, Version: version, Connected: st.Connected, Mode: st.Mode}
	switch {
	case errors.Is(st.Err, kvm.ErrPairedElsewhere):
		out.Elsewhere = true
	case st.Err != nil:
		out.Err = st.Err.Error()
	}
	return nil
}

func (r *Remote) serve(ln net.Listener) error {
	server := rpc.NewServer()
	if err := server.RegisterName("Input", r); err != nil {
		return err
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go server.ServeConn(conn)
	}
}

// MARK: MonitorBar's end

// Client stands in for kvm.Engine while the service has the connection.
type Client struct {
	dial    func() (net.Conn, error)
	changed func()
	closed  chan struct{}
	close   func()

	mu       sync.Mutex
	rpc      *rpc.Client // nil until connected to the agent
	settings *Settings   // nil until MonitorBar said
	peer     string
	report   Report
}

func newClient(dial func() (net.Conn, error), changed func()) *Client {
	c := &Client{dial: dial, changed: changed, closed: make(chan struct{})}
	c.close = sync.OnceFunc(func() { close(c.closed) })
	go c.run()
	return c
}

func (c *Client) run() {
	for {
		if conn, err := c.dial(); err == nil {
			c.follow(rpc.NewClient(conn))
		}
		select {
		case <-c.closed:
			return
		case <-time.After(redialTime):
		}
	}
}

// follow keeps the report up to date until the agent or the client is gone.
func (c *Client) follow(agent *rpc.Client) {
	defer agent.Close()
	c.mu.Lock()
	c.rpc = agent
	c.mu.Unlock()
	c.configure()
	for seen := -1; ; {
		var report Report
		call := agent.Go("Input.Status", seen, &report, make(chan *rpc.Call, 1))
		select {
		case <-c.closed:
			return
		case <-call.Done:
		}
		c.mu.Lock()
		if call.Error != nil {
			c.rpc, report = nil, Report{}
		}
		c.report = report
		c.mu.Unlock()
		c.changed()
		if call.Error != nil {
			return
		}
		seen = report.Serial
	}
}

// call returns whether the agent answered in time.
func (c *Client) call(method string, in, out any) bool {
	c.mu.Lock()
	agent := c.rpc
	c.mu.Unlock()
	if agent == nil {
		return false
	}
	select {
	case call := <-agent.Go("Input."+method, in, out, make(chan *rpc.Call, 1)).Done:
		return call.Error == nil
	case <-time.After(callTime):
		return false
	}
}

func (c *Client) configure() {
	c.mu.Lock()
	s := c.settings
	c.mu.Unlock()
	if s != nil {
		c.call("Configure", *s, &struct{}{})
	}
}

func (c *Client) set(change func(*Settings)) {
	c.mu.Lock()
	s := Settings{}
	if c.settings != nil {
		s = *c.settings
	}
	change(&s)
	c.settings = &s
	c.mu.Unlock()
	c.configure()
}

func (c *Client) Start(cfg kvm.Config) {
	c.mu.Lock()
	c.peer = cfg.Peer.Name
	c.mu.Unlock()
	c.set(func(s *Settings) { *s = Settings{On: true, Address: cfg.Dial, Swap: cfg.Swap} })
}

// Stop turns sharing off, also for the next start of the service.
func (c *Client) Stop() { c.set(func(s *Settings) { s.On = false }) }

// Close leaves the service to itself, as when MonitorBar quits.
func (c *Client) Close() error {
	c.close()
	return nil
}

func (c *Client) Status() kvm.Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := kvm.Status{Connected: c.report.Connected, Mode: c.report.Mode, Peer: c.peer, Trusted: true}
	switch {
	case c.report.Elsewhere:
		st.Err = kvm.ErrPairedElsewhere
	case c.report.Err != "":
		st.Err = errors.New(c.report.Err)
	}
	return st
}

// Outdated is whether the service is of a MonitorBar too old for this one.
func (c *Client) Outdated() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.rpc != nil && c.report.Version != 0 && c.report.Version < version
}

func (c *Client) SetSwap(on bool) { c.set(func(s *Settings) { s.Swap = on }) }
func (c *Client) Confirm(bool)    {} // the service doesn't pair
func (c *Client) ToHere()         { c.call("ToHere", struct{}{}, &struct{}{}) }
func (c *Client) ToPeer() (went bool) {
	return c.call("ToPeer", struct{}{}, &went) && went
}
