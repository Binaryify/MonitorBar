package kvm

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Port is where the listening computer waits for the other.
const Port = 24820

// ListenAddress is every address of this computer, at Port.
var ListenAddress = ":" + strconv.Itoa(Port)

const (
	handshakeTime = 5 * time.Second
	pairingTime   = 10 * time.Minute // the user goes to the other computer meanwhile
	pingInterval  = time.Second
	linkTimeout   = 3 * time.Second // without a word the other computer is gone
	flushInterval = 4 * time.Millisecond
	maxQueued     = 64 << 10
)

var (
	// ErrPairedElsewhere means the other computer is paired with another one.
	ErrPairedElsewhere = errors.New("kvm: the other computer is paired with another one")
	// ErrRefused means a user said the pairing codes differ.
	ErrRefused = errors.New("kvm: pairing refused")

	errBusy    = errors.New("kvm: already pairing")
	errTimeout = errors.New("kvm: pairing timed out")
)

// Peer is a computer the user paired with: the hash of its public key, and
// its name.
type Peer struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name,omitempty"`
}

// Config is how to reach the other computer.
type Config struct {
	Name     string // this computer's, shown on the other
	Identity tls.Certificate
	Peer     Peer   // the computer paired with, zero before any
	Listen   string // the address to wait for it on, or
	Dial     string // the one to connect to
	Swap     bool   // Ctrl and Command trade places
	Fixed    bool   // connect with Peer only, never pair
}

// Start connects with cfg, in place of any connection before.
func (e *Engine) Start(cfg Config) {
	e.Stop()
	ctx, cancel := context.WithCancel(context.Background())
	e.mu.Lock()
	e.cfg, e.cancel = cfg, cancel
	e.mu.Unlock()
	go e.attend(ctx)
	switch {
	case cfg.Listen != "":
		go e.listen(ctx, cfg.Listen)
	case cfg.Dial != "":
		if _, _, err := net.SplitHostPort(cfg.Dial); err != nil {
			cfg.Dial = net.JoinHostPort(cfg.Dial, strconv.Itoa(Port))
		}
		go e.dial(ctx, cfg.Dial)
	}
}

// Stop disconnects, bringing the keyboard and mouse back.
func (e *Engine) Stop() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.cancel == nil {
		return
	}
	e.cancel()
	if e.mode != Local {
		e.toLocal()
	}
	e.cancel, e.link, e.pairing, e.err, e.resume = nil, nil, nil, nil, time.Time{}
	e.away = false
	e.notify()
}

// Confirm answers whether both computers show the same pairing code.
func (e *Engine) Confirm(same bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if p := e.pairing; p != nil && !p.confirmed {
		p.confirmed = same
		p.answer <- same
		e.notify()
	}
}

// setErr keeps why the connection failed, unless it is up or was stopped.
func (e *Engine) setErr(ctx context.Context, err error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() == nil && e.link == nil && e.err != err {
		e.err = err
		e.notify()
	}
}

func (e *Engine) listen(ctx context.Context, address string) {
	for ctx.Err() == nil {
		ln, err := net.Listen("tcp", address)
		if err != nil { // the port may take a moment to be free again
			e.setErr(ctx, err)
			sleep(ctx, time.Second)
			continue
		}
		e.setErr(ctx, nil)
		stop := context.AfterFunc(ctx, func() { ln.Close() })
		for {
			conn, err := ln.Accept()
			if err != nil {
				break
			}
			go func() {
				// A stranger's failure is not worth the user's attention.
				if err := e.serve(ctx, conn, true); errors.Is(err, ErrRefused) {
					e.setErr(ctx, err)
				}
			}()
		}
		stop()
		ln.Close()
		sleep(ctx, time.Second)
	}
}

func (e *Engine) dial(ctx context.Context, address string) {
	for wait := time.Second; ctx.Err() == nil; wait = min(wait*2, 5*time.Second) {
		d := net.Dialer{Timeout: handshakeTime}
		conn, err := d.DialContext(ctx, "tcp", address)
		if err == nil {
			started := time.Now()
			err = e.serve(ctx, conn, false)
			if time.Since(started) > handshakeTime {
				wait = time.Second
			}
		}
		e.setErr(ctx, err)
		if errors.Is(err, ErrRefused) {
			return // asking again at once would only pester
		}
		sleep(ctx, wait)
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}

// What a hello says of the computer it goes to.
const (
	helloNew     = iota // not paired with any
	helloTrusted        // paired with it
	helloOther          // paired with another
)

// serve runs one connection until it ends.
func (e *Engine) serve(ctx context.Context, raw net.Conn, server bool) error {
	defer raw.Close()
	defer context.AfterFunc(ctx, func() { raw.Close() })()

	e.mu.Lock()
	cfg := e.cfg
	e.mu.Unlock()
	raw.SetDeadline(time.Now().Add(handshakeTime))
	conn, err := secure(ctx, raw, cfg.Identity, server)
	if err != nil {
		return err
	}
	state := conn.ConnectionState()
	peer := Peer{ID: identityOf(state.PeerCertificates[0])}

	trust := byte(helloOther)
	switch cfg.Peer.ID {
	case "":
		trust = helloNew
	case peer.ID:
		trust = helloTrusted
	}
	if _, err := conn.Write(appendMessage(nil, msgHello, append([]byte{trust}, truncate(cfg.Name, 100)...)...)); err != nil {
		return err
	}
	r := bufio.NewReader(conn)
	hello, err := expect(r, msgHello)
	if err != nil || len(hello) == 0 {
		return errors.Join(err, errMessage)
	}
	peer.Name = truncate(string(hello[1:]), 100)
	if trust == helloOther || hello[0] == helloOther {
		return ErrPairedElsewhere
	}
	if trust != helloTrusted || hello[0] != helloTrusted {
		if cfg.Fixed {
			return ErrPairedElsewhere
		}
		if err := e.pair(ctx, conn, r, state, peer, server); err != nil {
			return err
		}
	}

	raw.SetDeadline(time.Time{})
	l := &link{conn: conn, wake: make(chan struct{}, 1)}
	if !e.adopt(ctx, l, peer) {
		return ctx.Err()
	}
	done := make(chan struct{})
	defer close(done)
	go l.write(done)
	for {
		conn.SetReadDeadline(time.Now().Add(linkTimeout))
		var kind byte
		var body []byte
		if kind, body, err = readMessage(r); err == nil {
			err = e.message(l, kind, body)
		}
		if err != nil {
			e.drop(l)
			return err
		}
	}
}

// secure is TLS 1.3 with a certificate on both sides. Neither is checked
// here: the peer's key is compared with the one paired, or by the user.
func secure(ctx context.Context, raw net.Conn, id tls.Certificate, server bool) (*tls.Conn, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS13, Certificates: []tls.Certificate{id},
		ClientAuth: tls.RequireAnyClientCert, InsecureSkipVerify: true, SessionTicketsDisabled: true}
	conn := tls.Client(raw, cfg)
	if server {
		conn = tls.Server(raw, cfg)
	}
	if err := conn.HandshakeContext(ctx); err != nil {
		return nil, err
	}
	if len(conn.ConnectionState().PeerCertificates) == 0 {
		return nil, errors.New("kvm: no certificate")
	}
	return conn, nil
}

// pairing is a code waiting for the user to compare it.
type pairing struct {
	peer      Peer
	code      string
	confirmed bool
	answer    chan bool
}

// pair has the user compare a code on both computers. The code comes from
// the connection's own secret and a nonce of each side, and the dialer
// commits to its nonce before it sees the other's: someone in between, with
// a connection to each side, gets one guess in a million at equal codes.
func (e *Engine) pair(ctx context.Context, conn *tls.Conn, r *bufio.Reader, state tls.ConnectionState, peer Peer, server bool) error {
	mine := make([]byte, 32)
	rand.Read(mine)
	send := func(kind byte, body ...byte) error {
		_, err := conn.Write(appendMessage(nil, kind, body...))
		return err
	}
	dialer, listener := mine, mine
	if server {
		commit, err := expect(r, msgCommit)
		if err == nil {
			err = send(msgNonce, mine...)
		}
		if err == nil {
			dialer, err = expect(r, msgNonce)
		}
		if err != nil {
			return err
		}
		if sum := sha256.Sum256(dialer); subtle.ConstantTimeCompare(sum[:], commit) != 1 {
			return errMessage
		}
	} else {
		sum := sha256.Sum256(mine)
		err := send(msgCommit, sum[:]...)
		if err == nil {
			listener, err = expect(r, msgNonce)
		}
		if err == nil {
			err = send(msgNonce, mine...)
		}
		if err != nil {
			return err
		}
	}
	if len(dialer) != 32 || len(listener) != 32 {
		return errMessage
	}
	secret, err := state.ExportKeyingMaterial("EXPORTER-MonitorBar-pairing", nil, 32)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(append(append(secret, dialer...), listener...))
	n := binary.BigEndian.Uint32(sum[:]) % 1_000_000
	p := &pairing{peer: peer, code: fmt.Sprintf("%03d %03d", n/1000, n%1000), answer: make(chan bool, 1)}

	e.mu.Lock()
	if ctx.Err() != nil || e.pairing != nil || e.link != nil {
		e.mu.Unlock()
		return errBusy
	}
	e.pairing, e.err = p, nil
	e.notify()
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		if e.pairing == p {
			e.pairing = nil
			e.notify()
		}
		e.mu.Unlock()
	}()

	conn.SetDeadline(time.Now().Add(pairingTime))
	type reply struct {
		same bool
		err  error
	}
	replies := make(chan reply, 1)
	go func() {
		body, err := expect(r, msgConfirm)
		replies <- reply{len(body) == 1 && body[0] == 1, err}
	}()
	for here, there := false, false; !here || !there; {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pairingTime):
			return errTimeout
		case same := <-p.answer:
			if err := send(msgConfirm, flag(same)); err != nil {
				return err
			}
			if !same {
				return ErrRefused
			}
			here = true
		case got := <-replies:
			if got.err != nil {
				return got.err
			}
			if !got.same {
				return ErrRefused
			}
			there = true
		}
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	e.cfg.Peer = peer
	go e.paired(peer)
	return nil
}

func expect(r *bufio.Reader, want byte) ([]byte, error) {
	kind, body, err := readMessage(r)
	if err == nil && kind != want {
		err = errMessage
	}
	return body, err
}

// adopt makes l the connection. A newer one takes over from one whose other
// end went away without a word.
func (e *Engine) adopt(ctx context.Context, l *link, peer Peer) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if ctx.Err() != nil || e.cfg.Peer.ID != peer.ID {
		return false
	}
	if e.link != nil {
		e.lose()
	}
	e.link, e.err = l, nil
	e.notify()
	if time.Now().Before(e.resume) {
		e.cross()
	}
	return true
}

func (e *Engine) drop(l *link) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.link == l {
		e.lose()
	}
}

// lose ends the connection: the keyboard works here again, and goes back
// should the connection return soon.
func (e *Engine) lose() {
	if e.mode == Controlling {
		e.resume = time.Now().Add(resumeTime)
	}
	if e.mode != Local {
		e.toLocal()
	}
	e.link.conn.Close()
	e.link = nil
	e.notify()
}

// link is an open connection. Its senders never wait for the network, as
// the system holds all input until they return.
type link struct {
	conn net.Conn
	wake chan struct{}

	mu     sync.Mutex
	queue  []byte
	dx, dy float32 // movement not queued yet, to go as one message
}

func (l *link) send(kind byte, body ...byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.queueMove()
	l.queue = appendMessage(l.queue, kind, body...)
	if len(l.queue) > maxQueued {
		go l.conn.Close() // the network is stuck
	}
	l.signal()
}

func (l *link) move(dx, dy float32) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.dx, l.dy = l.dx+dx, l.dy+dy
	l.signal()
}

func (l *link) queueMove() {
	if l.dx != 0 || l.dy != 0 {
		l.queue = appendMessage(l.queue, msgMove, moveBody(l.dx, l.dy)...)
		l.dx, l.dy = 0, 0
	}
}

func (l *link) signal() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

func (l *link) write(done <-chan struct{}) {
	ping := time.NewTicker(pingInterval)
	defer ping.Stop()
	for {
		select {
		case <-done:
			return
		case <-ping.C:
			l.send(msgPing)
		case <-l.wake:
		}
		l.mu.Lock()
		l.queueMove()
		out := l.queue
		l.queue = nil
		l.mu.Unlock()
		if len(out) == 0 {
			continue
		}
		l.conn.SetWriteDeadline(time.Now().Add(linkTimeout))
		if _, err := l.conn.Write(out); err != nil {
			l.conn.Close()
			return
		}
		time.Sleep(flushInterval) // a mouse reports up to 8000 times a second
	}
}

// MARK: Identity

// KeyFile is where LoadIdentity keeps the key.
const KeyFile = "keyboard-key.pem"

// LoadIdentity reads this computer's key from dir, making one the first time.
func LoadIdentity(dir string) (tls.Certificate, error) {
	path := filepath.Join(dir, KeyFile)
	var key *ecdsa.PrivateKey
	if data, err := os.ReadFile(path); err == nil {
		if block, _ := pem.Decode(data); block != nil {
			parsed, _ := x509.ParsePKCS8PrivateKey(block.Bytes)
			key, _ = parsed.(*ecdsa.PrivateKey)
		}
	}
	if key == nil {
		var err error
		if key, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader); err != nil {
			return tls.Certificate{}, err
		}
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			return tls.Certificate{}, err
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return tls.Certificate{}, err
		}
		if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
			return tls.Certificate{}, err
		}
	}
	// Only the key counts, so the certificate around it is made anew.
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, nil
}

func identityOf(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.RawSubjectPublicKeyInfo)
	return hex.EncodeToString(sum[:])
}

// LocalAddresses are this computer's IPv4 addresses on private networks.
func LocalAddresses() []string {
	var list []string
	interfaces, _ := net.Interfaces()
	for _, i := range interfaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		addrs, _ := i.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				list = append(list, n.IP.String())
			}
		}
	}
	return list
}

// truncate keeps at most n bytes of s, in whole characters.
func truncate(s string, n int) string {
	return strings.ToValidUTF8(s[:min(len(s), n)], "")
}
