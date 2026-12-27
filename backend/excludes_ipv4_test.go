package backend

import "testing"

func TestExcludeRequiresIPv4Mask(t *testing.T) {
	// To4() alone accepts mapped addresses whose masks are still 128-bit.
	// In particular /96 could be normalized to an IPv4 default route.
	for _, cidr := range []string{"::ffff:192.0.2.1/96", "::ffff:192.0.2.1/120", "::ffff:192.0.2.1/32"} {
		if _, out, err := NormalizeExclude(cidr); err == nil {
			t.Errorf("%s unexpectedly became %s", cidr, out)
		}
		if out, ok := validExcludeNet(cidr); ok {
			t.Errorf("accepted %s as %s", cidr, out)
		}
		if got := aggregateNets([]string{cidr}); len(got) != 0 {
			t.Errorf("aggregated %s as %v", cidr, got)
		}
	}
}
