package netguard

import (
	"net/netip"
	"testing"

	"pgregory.net/rapid"
)

var nonPublicRanges = map[string][]netip.Prefix{
	"this network": {netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("::/96")},
	"private":      {netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"), netip.MustParsePrefix("fc00::/7")},
	"loopback":     {netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("::1/128")},
	"link-local":   {netip.MustParsePrefix("169.254.0.0/16"), netip.MustParsePrefix("fe80::/10")},
	"CGNAT":        {netip.MustParsePrefix("100.64.0.0/10")},
	"benchmarking": {netip.MustParsePrefix("198.18.0.0/15")},
	"reserved":     {netip.MustParsePrefix("240.0.0.0/4")},
	"multicast":    {netip.MustParsePrefix("224.0.0.0/4"), netip.MustParsePrefix("ff00::/8")},
	"NAT64":        {netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48")},
	"6to4":         {netip.MustParsePrefix("2002::/16")},
	"Teredo":       {netip.MustParsePrefix("2001::/32")},
	"site-local":   {netip.MustParsePrefix("fec0::/10")},
}

func inANonPublicRange(addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, prefixes := range nonPublicRanges {
		for _, prefix := range prefixes {
			if prefix.Contains(addr) {
				return true
			}
		}
	}
	return false
}

func withHostBits(prefix netip.Prefix, host []byte) netip.Addr {
	base := prefix.Addr().AsSlice()
	for i := range base {
		fixed := min(max(prefix.Bits()-8*i, 0), 8)
		mask := byte(0xff << (8 - fixed))
		base[i] = base[i]&mask | host[i]&^mask
	}
	addr, _ := netip.AddrFromSlice(base)
	return addr
}

func addressIn(prefix netip.Prefix) *rapid.Generator[netip.Addr] {
	return rapid.Custom(func(t *rapid.T) netip.Addr {
		addr := withHostBits(prefix, rapid.SliceOfN(rapid.Byte(), prefix.Addr().BitLen()/8, prefix.Addr().BitLen()/8).Draw(t, "host bits"))
		if !prefix.Contains(addr) {
			t.Fatalf("generated %s outside %s", addr, prefix)
		}
		return addr
	})
}

func justOutside() []netip.Addr {
	var addrs []netip.Addr
	for _, prefixes := range nonPublicRanges {
		for _, prefix := range prefixes {
			ones := make([]byte, prefix.Addr().BitLen()/8)
			for i := range ones {
				ones[i] = 0xff
			}
			for _, addr := range []netip.Addr{prefix.Masked().Addr().Prev(), withHostBits(prefix, ones).Next()} {
				if addr.IsValid() {
					addrs = append(addrs, addr)
				}
			}
		}
	}
	return addrs
}

func anyAddress() *rapid.Generator[netip.Addr] {
	return rapid.OneOf(
		rapid.Map(rapid.SliceOfN(rapid.Byte(), 4, 4), func(b []byte) netip.Addr { return netip.AddrFrom4([4]byte(b)) }),
		rapid.Map(rapid.SliceOfN(rapid.Byte(), 16, 16), func(b []byte) netip.Addr { return netip.AddrFrom16([16]byte(b)) }),
		rapid.Map(rapid.SliceOfN(rapid.Byte(), 4, 4), func(b []byte) netip.Addr { return netip.AddrFrom16(netip.AddrFrom4([4]byte(b)).As16()) }),
	)
}

func TestPublicAddressRejectsEveryNonPublicRange(t *testing.T) {
	for name, prefixes := range nonPublicRanges {
		for _, prefix := range prefixes {
			t.Run(name+" "+prefix.String(), func(t *testing.T) {
				rapid.Check(t, func(t *rapid.T) {
					addr := addressIn(prefix).Draw(t, "address")
					if PublicAddress(addr) {
						t.Fatalf("%s is public", addr)
					}
					if addr.Is4() && PublicAddress(netip.AddrFrom16(addr.As16())) {
						t.Fatalf("%s mapped to IPv6 is public", addr)
					}
				})
			})
		}
	}
}

func TestPublicAddressAcceptsEverythingOutsideTheNonPublicRanges(t *testing.T) {
	var public int
	rapid.Check(t, func(t *rapid.T) {
		addr := anyAddress().Draw(t, "address")
		want := !inANonPublicRange(addr)
		if got := PublicAddress(addr); got != want {
			t.Fatalf("PublicAddress(%s) = %v, want %v", addr, got, want)
		}
		if want {
			public++
		}
	})
	if public == 0 {
		t.Error("no public address was drawn")
	}
}

func TestPublicAddressAcrossTheAddressSpace(t *testing.T) {
	for high := range 1 << 16 {
		for _, addr := range []netip.Addr{
			netip.AddrFrom4([4]byte{byte(high >> 8), byte(high), 128, 1}),
			netip.AddrFrom16([16]byte{byte(high >> 8), byte(high), 0x12, 0x34, 15: 9}),
		} {
			if want := !inANonPublicRange(addr); PublicAddress(addr) != want {
				t.Errorf("PublicAddress(%s) = %v, want %v", addr, !want, want)
			}
		}
	}
}

func TestPublicAddressAtTheEdgesOfEveryRange(t *testing.T) {
	for _, addr := range justOutside() {
		if want := !inANonPublicRange(addr); PublicAddress(addr) != want {
			t.Errorf("PublicAddress(%s) = %v, want %v", addr, !want, want)
		}
	}
}
