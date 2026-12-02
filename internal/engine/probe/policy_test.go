package probe

import (
	"net/netip"
	"testing"
)

func TestPolicy_Allowed(t *testing.T) {
	tests := []struct {
		addr        string
		prod, devel bool
	}{
		// Private and public targets are what monitoring is for.
		{"10.0.0.1", true, true},
		{"192.168.1.10", true, true},
		{"172.16.5.4", true, true},
		{"100.64.0.1", true, true}, // CGNAT stays allowed; only the Alibaba metadata address is denied
		{"8.8.8.8", true, true},
		{"2001:db8::1", true, true},
		{"fd12:3456::1", true, true},
		{"::ffff:10.0.0.1", true, true},
		{"64:ff9b::a00:1", true, true}, // NAT64 of 10.0.0.1

		// Loopback only in development.
		{"127.0.0.1", false, true},
		{"127.10.20.30", false, true},
		{"::1", false, true},
		{"::ffff:127.0.0.1", false, true},

		// Always denied.
		{"0.0.0.0", false, false},
		{"0.1.2.3", false, false},
		{"::", false, false},
		{"169.254.169.254", false, false},
		{"169.254.1.1", false, false},
		{"fe80::1", false, false},
		{"fe80::1%eth0", false, false},
		{"fd00:ec2::254", false, false},
		{"100.100.100.200", false, false},
		{"168.63.129.16", false, false},
		{"224.0.0.1", false, false},
		{"239.255.255.250", false, false},
		{"ff02::1", false, false},
		{"255.255.255.255", false, false},

		// Bypass attempts through embedded IPv4 forms.
		{"::ffff:169.254.169.254", false, false},
		{"::ffff:0.0.0.0", false, false},
		{"64:ff9b::a9fe:a9fe", false, false}, // NAT64 of 169.254.169.254
		{"64:ff9b::7f00:1", false, true},     // NAT64 of 127.0.0.1
	}
	prod, devel := Policy{}, Policy{AllowLoopback: true}
	for _, tt := range tests {
		t.Run(tt.addr, func(t *testing.T) {
			addr := netip.MustParseAddr(tt.addr)
			if got := prod.Allowed(addr); got != tt.prod {
				t.Errorf("production Allowed(%s) = %v, want %v", tt.addr, got, tt.prod)
			}
			if got := devel.Allowed(addr); got != tt.devel {
				t.Errorf("development Allowed(%s) = %v, want %v", tt.addr, got, tt.devel)
			}
		})
	}
}

func TestPolicy_AllowedRejectsInvalid(t *testing.T) {
	if (Policy{AllowLoopback: true}).Allowed(netip.Addr{}) {
		t.Fatal("zero Addr must be denied")
	}
}
