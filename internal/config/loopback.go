package config

import "net/netip"

// loopback reports whether host only reaches this machine.
func loopback(host string) bool {
	ip, err := netip.ParseAddr(host)

	return host == "localhost" || err == nil && ip.IsLoopback()
}
