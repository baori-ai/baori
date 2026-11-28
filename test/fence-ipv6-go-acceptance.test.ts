// The connection fence refuses every IPv6 form that hides a non-public IPv4 address, every Teredo address and the
// four special-use IPv4 ranges, on the address it dials, proven by the Go tests named below.
import { test } from 'node:test'

import { goProof } from './go-proofs/runner.js'

const fence = 'internal/connections/'

// @obligation AC-5
// @obligation SV-10
void test(
  'AC-5: NAT64 64:ff9b::/96 of a non-public IPv4 is refused before a byte is sent, also on a redirect, and NAT64 of a public IPv4 is reached',
  goProof(
    `${fence}TestAC5NAT64OfANonPublicIPv4IsRefusedBeforeAByteIsSentAndNAT64OfAPublicOneIsReached`,
    `${fence}TestAC5ARedirectToANameAnsweringNAT64OfTheMetadataAddressIsRefusedAtItsDial`,
    `${fence}TestAC2EveryAddressOffThePublicInternetIsRefusedBeforeAByteIsSent`,
  ),
)
// @obligation AC-6
// @obligation SV-11
void test(
  'AC-6: 64:ff9b:1::/48 hiding a non-public IPv4 at any RFC 6052 prefix length is refused and a public one is reached',
  goProof(
    `${fence}TestAC6LocalUseNAT64HidingANonPublicIPv4AtAnyPrefixLengthIsRefusedAndAPublicOneIsReached`,
  ),
)
// @obligation AC-7
// @obligation SV-12
void test(
  'AC-7: a 6to4 2002::/16 address hiding a non-public IPv4 is refused',
  goProof(
    `${fence}TestAC7A6to4AddressHidingANonPublicIPv4IsRefusedAndOneHidingAPublicIPv4IsReached`,
  ),
)
// @obligation AC-8
// @obligation SV-13
void test(
  'AC-8: an IPv4-compatible ::a.b.c.d address hiding a non-public IPv4 is refused',
  goProof(`${fence}TestAC8AnIPv4CompatibleAddressHidingANonPublicIPv4IsRefused`),
)
// @obligation AC-9
// @obligation SV-14
void test(
  'AC-9: 0.0.0.0/8, 192.0.0.0/24, 198.18.0.0/15, 240.0.0.0/4 and every Teredo 2001::/32 address are refused',
  goProof(`${fence}TestAC9TheFourSpecialUseIPv4RangesAndEveryTeredoAddressAreRefused`),
)
