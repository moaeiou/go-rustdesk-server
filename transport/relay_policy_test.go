package transport

import "testing"

func BenchmarkEmptyAddressList(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		addressListed("[2001:db8::1]:21117", nil)
	}
}
