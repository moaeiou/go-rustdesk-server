package transport

import (
	"bytes"
	"testing"
)

func BenchmarkEmptyAddressList(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		addressListed("[2001:db8::1]:21117", nil)
	}
}

func TestRelayChunkSize(t *testing.T) {
	for _, tc := range []struct {
		single, total int64
		want          int
	}{
		{0, 0, 32768}, {1, 0, 1250}, {0, 2, 2500}, {8, 4, 5000}, {4, 8, 5000}, {32, 100, 32768},
	} {
		if got := relayChunkSize(tc.single, tc.total); got != tc.want {
			t.Errorf("limits %d/%d: got %d, want %d", tc.single, tc.total, got, tc.want)
		}
	}
}

type chunkRecorder struct {
	data  bytes.Buffer
	sizes []int
}

func (r *chunkRecorder) Write(p []byte) (int, error) {
	r.sizes = append(r.sizes, len(p))
	return r.data.Write(p)
}

func TestPacedRelayPreservesStream(t *testing.T) {
	oldSingle, oldTotal := Config.SingleBandwidth, Config.TotalBandwidth
	defer func() { Config.SingleBandwidth, Config.TotalBandwidth = oldSingle, oldTotal }()
	Config.SingleBandwidth, Config.TotalBandwidth = 1, 0
	var dst chunkRecorder
	w := pacedWriter{dst: &dst, budget: newRelayBudget()}
	input := bytes.Repeat([]byte{0, 1, 2}, 834)
	n, err := w.Write(input)
	if err != nil || n != len(input) || !bytes.Equal(input, dst.data.Bytes()) {
		t.Fatalf("forwarded %d bytes, error %v", n, err)
	}
	if len(dst.sizes) != 3 || dst.sizes[0] != 1250 || dst.sizes[1] != 1250 || dst.sizes[2] != 2 {
		t.Fatalf("unexpected write sizes %v", dst.sizes)
	}
}
