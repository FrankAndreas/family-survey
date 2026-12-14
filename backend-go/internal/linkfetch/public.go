package linkfetch

import "net/netip"

func prefixes(texts ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(texts))
	for i, t := range texts {
		out[i] = netip.MustParsePrefix(t)
	}
	return out
}

func within(a netip.Addr, list []netip.Prefix) bool {
	for _, p := range list {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// The not globally reachable blocks of the IANA special-purpose registries, as Python 3.14's ipaddress lists them
// (is_private), with the exceptions inside them that are reachable. 3fff::/20 (RFC 9637) is new in it.
var (
	privateV4 = prefixes("0.0.0.0/8", "10.0.0.0/8", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24",
		"192.0.0.170/31", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"240.0.0.0/4", "255.255.255.255/32")
	exceptionsV4 = prefixes("192.0.0.9/32", "192.0.0.10/32")
	cgnat        = netip.MustParsePrefix("100.64.0.0/10")
	multicastV4  = netip.MustParsePrefix("224.0.0.0/4")

	privateV6 = prefixes("::1/128", "::/128", "::ffff:0:0/96", "64:ff9b:1::/48", "100::/64", "2001::/23",
		"2001:db8::/32", "2002::/16", "3fff::/20", "fc00::/7", "fe80::/10")
	exceptionsV6 = prefixes("2001:1::1/128", "2001:1::2/128", "2001:3::/32", "2001:4:112::/48", "2001:20::/28",
		"2001:30::/28")
	multicastV6 = netip.MustParsePrefix("ff00::/8")

	// NAT64: the well-known prefix carries an IPv4 address in its last 32 bits; the local-use prefix leads into a
	// network. Deprecated, so never a real web server's: IPv4-compatible (::a.b.c.d), site-local, and Teredo.
	nat64      = netip.MustParsePrefix("64:ff9b::/96")
	nat64Local = netip.MustParsePrefix("64:ff9b:1::/48")
	compatible = netip.MustParsePrefix("::/96")
	siteLocal  = netip.MustParsePrefix("fec0::/10")
	teredo     = netip.MustParsePrefix("2001::/32")
	sixToFour  = netip.MustParsePrefix("2002::/16")
)

// IsPublic is whether the address is on the public internet (is_public in linkfetch.py): not loopback, private,
// link-local, CGNAT, multicast, reserved or unspecified, also not hidden in an IPv6 address that carries an IPv4
// one (mapped, NAT64, 6to4, Teredo). An address that is not valid is not public.
func IsPublic(a netip.Addr) bool {
	if !a.IsValid() {
		return false
	}
	a = a.WithZone("")
	if a.Is4() {
		return publicV4(a)
	}
	if within(a, []netip.Prefix{nat64Local, compatible, siteLocal, teredo}) {
		return false
	}
	b := a.As16()
	switch {
	case nat64.Contains(a):
		return publicV4(netip.AddrFrom4([4]byte(b[12:16])))
	case a.Is4In6():
		return publicV4(a.Unmap())
	case sixToFour.Contains(a):
		return publicV4(netip.AddrFrom4([4]byte(b[2:6])))
	}
	private := within(a, privateV6) && !within(a, exceptionsV6)
	return !private && !multicastV6.Contains(a)
}

func publicV4(a netip.Addr) bool {
	private := within(a, privateV4) && !within(a, exceptionsV4)
	return !cgnat.Contains(a) && !private && !multicastV4.Contains(a)
}
