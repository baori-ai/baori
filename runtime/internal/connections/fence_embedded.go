package connections

import "net/netip"

// specialIPv4 are the IPv4 ranges Go reads as global unicast that no public HTTPS API is served from: this network
// (0.0.0.0/8), IETF protocol assignments (192.0.0.0/24), benchmarking (198.18.0.0/15) and reserved (240.0.0.0/4).
func specialIPv4() []netip.Prefix {
	return []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),
		netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("240.0.0.0/4"),
	}
}

// localLayouts are the byte positions of the embedded IPv4 address under each RFC 6052 prefix length that fits
// inside 64:ff9b:1::/48: /48, /56, /64 and /96. Byte 8 (bits 64 to 71) is never part of the address.
func localLayouts() [][4]int {
	return [][4]int{{6, 7, 9, 10}, {7, 9, 10, 11}, {9, 10, 11, 12}, {12, 13, 14, 15}}
}

func within(prefix string, address netip.Addr) bool {
	return netip.MustParsePrefix(prefix).Contains(address)
}

// uOctet is the index of the byte RFC 6052 reserves as zero in every embedding.
const uOctet = 8

func special(address netip.Addr) bool {
	for _, prefix := range specialIPv4() {
		if prefix.Contains(address) {
			return true
		}
	}
	return false
}

func pick(address netip.Addr, at [4]int) netip.Addr {
	whole := address.As16()
	return netip.AddrFrom4([4]byte{whole[at[0]], whole[at[1]], whole[at[2]], whole[at[3]]})
}

// hidden is the IPv4 a closed fence refuses inside an IPv6 address, which a translator or tunnel on the dial path
// would reach, with the name of the form. A local-use NAT64 address is read at every prefix length it may carry,
// since the fence cannot know the translator's, and one non-public reading refuses it.
func hidden(address netip.Addr) (string, string) {
	switch {
	case within("64:ff9b::/96", address):
		return "a NAT64 address that embeds ", closedIPv4(pick(address, [4]int{12, 13, 14, 15}))
	case within("64:ff9b:1::/48", address):
		return localNAT64(address)
	case within("2002::/16", address):
		return "a 6to4 address that embeds ", closedIPv4(pick(address, [4]int{2, 3, 4, 5}))
	case within("::/96", address) && !address.IsLoopback() && !address.IsUnspecified():
		return "an IPv4-compatible address that embeds ", closedIPv4(pick(address, [4]int{12, 13, 14, 15}))
	}
	return "", ""
}

func localNAT64(address netip.Addr) (string, string) {
	if address.As16()[uOctet] != 0 {
		return "a NAT64 address with ", "its reserved bits 64 to 71 set"
	}
	for _, layout := range localLayouts() {
		if why := closedIPv4(pick(address, layout)); why != "" {
			return "a NAT64 address that embeds ", why
		}
	}
	return "", ""
}

// closedIPv4 checks a hidden IPv4 address as a closed fence does, so neither test-only switch opens it.
func closedIPv4(address netip.Addr) string {
	return Fence{}.closed(address)
}

// reserved names why a special-use IPv4 address, an IPv6 address that hides a non-public IPv4 address, or a Teredo
// tunnel address may not be reached, or is empty for any other address.
func reserved(address netip.Addr) string {
	if special(address) {
		return "a special-use address"
	}
	if within("2001::/32", address) {
		return "a Teredo tunnel address"
	}
	form, why := hidden(address)
	if why == "" {
		return ""
	}
	return form + why
}
