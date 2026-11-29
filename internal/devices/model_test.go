package devices

import "testing"

func TestNormalizeHost(t *testing.T) {
	t.Parallel()
	tests := []struct {
		in   string
		want string
		ok   bool
	}{
		{"10.0.0.1", "10.0.0.1", true},
		{" 192.168.1.10 ", "192.168.1.10", true},
		{"2001:DB8::0001", "2001:db8::1", true},
		{"::ffff:10.0.0.1", "10.0.0.1", true},
		{"Core-SW-01.Example.com.", "core-sw-01.example.com", true},
		{"router1", "router1", true},
		{"fe80::1%eth0", "", false},
		{"10.0.0.256", "", false},
		{"-bad.example.com", "", false},
		{"bad-.example.com", "", false},
		{"under_score.example.com", "", false},
		{"a..b", "", false},
		{"", "", false},
		{"http://10.0.0.1", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.in, func(t *testing.T) {
			t.Parallel()
			got, ok := NormalizeHost(tc.in)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("NormalizeHost(%q) = %q, %v; want %q, %v", tc.in, got, ok, tc.want, tc.ok)
			}
		})
	}
}
