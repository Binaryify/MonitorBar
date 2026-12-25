package inputservice

import (
	"errors"
	"net"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/binaryify/MonitorBar/internal/kvm"
)

// fakeEngine records what it is asked.
type fakeEngine struct {
	mu     sync.Mutex
	did    []string
	status kvm.Status
}

func (f *fakeEngine) add(what string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.did = append(f.did, what)
}

func (f *fakeEngine) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	did := f.did
	f.did = nil
	return did
}

func (f *fakeEngine) Start(cfg kvm.Config) { f.add("start " + cfg.Dial) }
func (f *fakeEngine) Stop()                { f.add("stop") }
func (f *fakeEngine) SetSwap(on bool)      { f.add(map[bool]string{true: "swap", false: "keep"}[on]) }
func (f *fakeEngine) ToPeer() bool         { f.add("peer"); return true }
func (f *fakeEngine) ToHere()              { f.add("here") }
func (f *fakeEngine) Status() kvm.Status {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.status
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(8 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("never:", what)
}

func TestClientStandsInForEngine(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var kept []Settings
	e := &fakeEngine{}
	r := newRemote(func(s Settings) kvm.Config { return kvm.Config{Dial: s.Address, Swap: s.Swap} },
		func(s Settings) { kept = append(kept, s) })
	r.engine = e
	r.apply(Settings{On: true, Address: "mac"}, true) // before anyone signed in
	go r.serve(ln)

	var conns []net.Conn
	c := newClient(func() (net.Conn, error) {
		conn, err := net.Dial("tcp", ln.Addr().String())
		conns = append(conns, conn)
		return conn, err
	}, func() {})
	if c.ToPeer() && c.Status().Connected {
		t.Error("answers for the service")
	}
	cfg := kvm.Config{Dial: "mac", Peer: kvm.Peer{ID: "id", Name: "Mac"}}
	c.Start(cfg)
	e.mu.Lock()
	e.status = kvm.Status{Connected: true, Mode: kvm.Controlled}
	e.mu.Unlock()
	r.changed()
	waitFor(t, "connected", func() bool {
		st := c.Status()
		return st.Connected && st.Mode == kvm.Controlled && st.Peer == "Mac" && !c.Outdated()
	})
	e.take()
	c.Start(cfg)
	c.SetSwap(true)
	if !c.ToPeer() {
		t.Error("didn't go")
	}
	c.ToHere()
	cfg.Dial, cfg.Swap = "mac2", true
	c.Start(cfg)
	c.Stop()
	if did, want := e.take(), []string{"swap", "peer", "here", "start mac2", "stop"}; !slices.Equal(did, want) {
		t.Errorf("did %q, want %q", did, want)
	}
	if want := (Settings{Address: "mac2", Swap: true}); len(kept) == 0 || !reflect.DeepEqual(kept[len(kept)-1], want) {
		t.Errorf("kept %+v, want %+v last", kept, want)
	}

	e.mu.Lock()
	e.status = kvm.Status{Err: kvm.ErrPairedElsewhere}
	e.mu.Unlock()
	r.changed()
	waitFor(t, "the reason", func() bool { return errors.Is(c.Status().Err, kvm.ErrPairedElsewhere) })

	conns[len(conns)-1].Close() // as when the agent restarts
	e.mu.Lock()
	e.status = kvm.Status{Connected: true}
	e.mu.Unlock()
	waitFor(t, "back again", func() bool { return c.Status().Connected })
	c.Close()
}
