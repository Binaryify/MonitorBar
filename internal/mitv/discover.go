package mitv

import (
	"errors"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrNotFound means no HyperOS monitor answered on the local network.
var ErrNotFound = errors.New("mitv: no monitor found")

// IsMonitor tells a monitor from the other devices with the same remote
// API, such as TVs: MonitorBar must never switch a TV in another room. A
// monitor's name says so, unless its owner renamed it (#5); then its DP or
// USB-C input does, which TVs don't have.
func (l *Link) IsMonitor() bool {
	name, err := l.DeviceName()
	if err != nil {
		return false
	}
	if namedMonitor(name) {
		return true
	}
	sources, err := l.Sources()
	return err == nil && hasMonitorInput(sources)
}

func namedMonitor(name string) bool {
	return strings.Contains(name, "显示器") || strings.Contains(strings.ToLower(name), "monitor")
}

func hasMonitorInput(sources []Source) bool {
	return slices.ContainsFunc(sources, func(s Source) bool { return s.ID == SourceDP || s.ID == SourceUSBC })
}

// Discover returns the IPv4 addresses of the HyperOS monitors, in address
// order, by probing every address of the local /24 subnets for the remote
// API. (The device answers mDNS only by multicast to port 5353, which the
// system's own responder holds, so a scan is the portable way.)
func Discover() ([]string, error) {
	var (
		mu       sync.Mutex
		monitors []string
		wg       sync.WaitGroup
	)
	for _, host := range candidates() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if !reachable(net.JoinHostPort(host, strconv.Itoa(Port)), scanTimeout) {
				return
			}
			if New(host).IsMonitor() {
				mu.Lock()
				monitors = append(monitors, host)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(monitors) == 0 {
		return nil, ErrNotFound
	}
	slices.SortFunc(monitors, func(a, b string) int {
		return netip.MustParseAddr(a).Compare(netip.MustParseAddr(b))
	})
	return monitors, nil
}

// scanTimeout is how long a scan waits on each address: a monitor whose
// Wi-Fi is just waking from power saving answers in over a second.
const scanTimeout = 1500 * time.Millisecond

// Wake reports whether the device answers within d, trying every second:
// a HyperOS monitor's Wi-Fi sleeps while the screen shows a computer, and
// only a run of requests brings it back.
func (l *Link) Wake(d time.Duration) bool {
	return wake(net.JoinHostPort(l.Host, strconv.Itoa(Port)), d, time.Second)
}

func wake(addr string, d, every time.Duration) bool {
	for deadline := time.Now().Add(d); ; {
		start := time.Now()
		if reachable(addr, every) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(every - time.Since(start)) // a refusal comes at once
	}
}

// reachable reports whether addr takes a TCP connection within timeout.
func reachable(addr string, timeout time.Duration) bool {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return false
	}
	conn.Close()
	return true
}

// candidates lists the other addresses of each private IPv4 /24 we are on.
func candidates() []string {
	var hosts []string
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ipnet, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip := ipnet.IP.To4()
		if ip == nil || ip.IsLoopback() || !ip.IsPrivate() {
			continue
		}
		for last := 1; last < 255; last++ {
			if byte(last) != ip[3] {
				hosts = append(hosts, net.IPv4(ip[0], ip[1], ip[2], byte(last)).String())
			}
		}
	}
	return hosts
}
