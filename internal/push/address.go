package push

import (
	"errors"
	"net/http"
	"net/netip"
	"strings"

	"github.com/occupysaas/gidora/internal/outbound"
)

// ErrAddress means that a name led to an address that isn't public.
var ErrAddress = errors.New("the push service has no public address")

func publicName(host string) bool {
	host = strings.TrimSuffix(host, ".")
	last := host[strings.LastIndexByte(host, '.')+1:]
	// Without a dot it's a name in the local network. A last part that starts
	// with a digit belongs to an IP address, also in the odd ways to write one.
	return len(last) < len(host) && last != "" && (last[0] < '0' || last[0] > '9') && !strings.ContainsAny(host, ":%")
}

// Transport connects only to public addresses, on port 443. Browsers choose the
// services, so a name could lead into the network that this server is in.
func Transport() *http.Transport {
	return outbound.Transport(func(to netip.AddrPort) error {
		if to.Port() != 443 || !outbound.Public(to.Addr()) {
			return ErrAddress
		}
		return nil
	})
}
