package backend

import (
	"errors"
	"net/netip"
	"os"
	"time"

	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

// Listen separately from rtSock, whose read side is shut down. Loss of
// notifications is tolerable: a periodic full reconciliation remains in place.
func routeNotifications() (chan struct{}, func()) {
	events := make(chan struct{}, 1)
	noop := func() {}
	fd, err := unix.Socket(unix.AF_ROUTE, unix.SOCK_RAW, unix.AF_UNSPEC)
	if err != nil {
		return nil, noop
	}
	unix.CloseOnExec(fd)
	if unix.SetNonblock(fd, true) != nil {
		unix.Close(fd)
		return nil, noop
	}
	f := os.NewFile(uintptr(fd), "uwdt-route-events")
	if f.SetReadDeadline(time.Time{}) != nil {
		f.Close()
		return nil, noop
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var buf [8192]byte
		for {
			n, err := f.Read(buf[:])
			if err != nil && !errors.Is(err, unix.ENOBUFS) {
				return
			}
			if err == nil && !relevantPathEvent(buf[:n]) {
				continue
			}
			select {
			case events <- struct{}{}:
			default:
			}
		}
	}()
	return events, func() { f.Close(); <-done }
}

func relevantPathEvent(data []byte) bool {
	if len(data) < 4 || data[2] != unix.RTM_VERSION {
		return false
	}
	switch data[3] {
	case unix.RTM_IFINFO, unix.RTM_NEWADDR, unix.RTM_DELADDR:
		return true
	case unix.RTM_ADD, unix.RTM_DELETE, unix.RTM_CHANGE:
	default:
		return false
	}
	msgs, err := route.ParseRIB(route.RIBTypeRoute, data)
	if err != nil {
		return false
	}
	for _, msg := range msgs {
		m, ok := msg.(*route.RouteMessage)
		if !ok || m.ID == uintptr(os.Getpid()) || len(m.Addrs) <= unix.RTAX_DST {
			continue
		}
		dst, ok := m.Addrs[unix.RTAX_DST].(*route.Inet4Addr)
		if !ok {
			continue
		}
		addr := netip.AddrFrom4(dst.IP)
		if addr.IsUnspecified() {
			return true
		}
		if m.Flags&unix.RTF_HOST != 0 {
			if isTunnelDNS(addr.String()) {
				return true
			}
			continue
		}
		// A new broader route may include one of our DNS addresses.
		if len(m.Addrs) > unix.RTAX_NETMASK {
			if mask, ok := m.Addrs[unix.RTAX_NETMASK].(*route.Inet4Addr); ok {
				for _, resolver := range tunnelDNSDefault {
					ip := netip.MustParseAddr(resolver).As4()
					match := true
					for i, b := range mask.IP {
						if ip[i]&b != dst.IP[i]&b {
							match = false
							break
						}
					}
					if match {
						return true
					}
				}
			}
		}
	}
	return false
}

// Coalesce bursts. Events accelerate confirmation but never bypass the
// two-observation rule for a new gateway/interface pair.
func (g *helperGuard) watch(stop <-chan struct{}, paths chan<- string) {
	events, closeEvents := routeNotifications()
	defer closeEvents()
	fallback := time.NewTicker(20 * time.Second)
	defer fallback.Stop()
	var pending <-chan time.Time
	for {
		select {
		case <-stop:
			return
		case <-events:
			if pending == nil {
				pending = time.After(750 * time.Millisecond)
			}
			continue
		case <-pending:
			pending = nil
		case <-fallback.C:
		}
		gw, iface := physicalGatewayDarwin()
		if !g.stableGateway(gw, iface) {
			if gw != "" && iface != "" {
				pending = time.After(time.Second)
			} else {
				// Wake-up without a physical default, or another VPN took it.
				// Invalidate stale DNS health without mutating either service.
				select {
				case paths <- "":
				case <-stop:
					return
				}
			}
			continue
		}
		g.check(gw, iface)
		select {
		case paths <- iface:
		case <-stop:
			return
		}
	}
}
