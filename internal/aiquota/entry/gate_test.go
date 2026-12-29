package entry

import (
	"net"
	"net/netip"
	"testing"
)

func TestClientAddress(t *testing.T) {
	proxy := netip.MustParseAddr("10.1.1.1")
	trusted := []netip.Addr{proxy}
	for _, tc := range []struct {
		peer string
		xff  []string
		want string
	}{
		{"10.1.1.1", []string{"203.0.113.5"}, "203.0.113.5"},
		{"::ffff:10.1.1.1", []string{"::ffff:203.0.113.5"}, "203.0.113.5"},
		{"10.1.1.2", []string{"203.0.113.5"}, "10.1.1.2"},
		{"10.1.1.1", []string{"203.0.113.5, 203.0.113.6"}, "10.1.1.1"},
		{"10.1.1.1", []string{"203.0.113.5", "203.0.113.6"}, "10.1.1.1"},
		{"10.1.1.1", []string{"::"}, "10.1.1.1"},
		{"10.1.1.1", []string{"fe80::1%en1"}, "10.1.1.1"},
		{"10.1.1.1", []string{"127.0.0.1:80"}, "10.1.1.1"},
		{"10.1.1.1", nil, "10.1.1.1"},
		{"0.0.0.0", []string{"203.0.113.5"}, "invalid IP"},
		{"2001:db8::1", nil, "2001:db8::1"},
	} {
		var headers [][]byte
		for _, s := range tc.xff {
			headers = append(headers, []byte(s))
		}
		got := clientAddress(&net.TCPAddr{IP: net.ParseIP(tc.peer)}, headers, trusted)
		if got.String() != tc.want {
			t.Errorf("%v %v -> %v", tc.peer, tc.xff, got)
		}
	}
	if clientAddress(nil, nil, trusted).IsValid() {
		t.Error("missing peer")
	}
}
