package push

import (
	"errors"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// ErrAddress means that a name led to an address that isn't public.
var ErrAddress = errors.New("the push service has no public address")

// Browsers choose the services, so a name could lead into the network that this
// server is in. These ranges look public to net/netip, but aren't.
var special = func() (all []netip.Prefix) {
	for _, s := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20",
	} {
		all = append(all, netip.MustParsePrefix(s))
	}
	return all
}()

// Everything else in IPv6 is local, reserved or stands for an IPv4 address.
var global = netip.MustParsePrefix("2000::/3")

func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.Zone() != "" || ip.Is6() && !global.Contains(ip) {
		return false
	}
	for _, p := range special {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

func publicName(host string) bool {
	host = strings.TrimSuffix(host, ".")
	last := host[strings.LastIndexByte(host, '.')+1:]
	// Without a dot it's a name in the local network. A last part that starts
	// with a digit belongs to an IP address, also in the odd ways to write one.
	return len(last) < len(host) && last != "" && (last[0] < '0' || last[0] > '9') && !strings.ContainsAny(host, ":%")
}

// Transport connects only to public addresses, on port 443. It checks the one
// that it is about to connect to, because a name can lead anywhere.
func Transport() *http.Transport {
	dialer := net.Dialer{Timeout: 3 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		to, err := netip.ParseAddrPort(address)
		if err != nil || to.Port() != 443 || !public(to.Addr()) {
			return ErrAddress
		}
		return nil
	}}
	return &http.Transport{
		DialContext:            dialer.DialContext,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    3 * time.Second,
		MaxResponseHeaderBytes: 16 << 10,
		MaxIdleConns:           20,
		IdleConnTimeout:        time.Minute,
	}
}
