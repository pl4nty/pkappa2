package builder

import (
	"fmt"
	"net"
	"os"
	"path"
	"reflect"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcapgo"
	"github.com/spq/pkappa2/internal/index/streams"
)

var (
	t1 time.Time
)

func init() {
	var err error
	t1, err = time.Parse(time.RFC3339, "2020-01-01T00:00:00Z")
	if err != nil {
		panic(err)
	}
}

func TestSnapshots(t *testing.T) {
	for _, tc := range []struct {
		name     string
		snapshot []*snapshot
	}{
		{
			name:     "empty",
			snapshot: []*snapshot{},
		},
		{
			name:     "nil",
			snapshot: nil,
		},
		{
			name: "single",
			snapshot: []*snapshot{
				{
					timestamp:         t1,
					referencedPackets: map[string][]uint64{"a": {1, 2, 3}},
					chunkCount:        42,
				},
			},
		},
		{
			name: "multiple",
			snapshot: []*snapshot{
				{
					timestamp:         t1,
					referencedPackets: map[string][]uint64{"a": {1, 2, 3}},
					chunkCount:        42,
				},
				{
					timestamp:         t1.Add(time.Hour),
					referencedPackets: map[string][]uint64{"b": {4, 5, 6}},
					chunkCount:        43,
				},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn := path.Join(t.TempDir(), "test.snap")
			if err := saveSnapshots(fn, tc.snapshot); err != nil {
				t.Fatalf("saveSnapshots failed: %v", err)
			}
			got, err := loadSnapshots(fn)
			if err != nil {
				t.Fatalf("loadSnapshots failed: %v", err)
			}
			if len(got) != len(tc.snapshot) {
				t.Fatalf("len(got)=%d, want %d", len(got), len(tc.snapshot))
			}
			for i, want := range tc.snapshot {
				got := *got[i]
				if got.timestamp.UTC() != want.timestamp.UTC() {
					t.Errorf("got=%v, want %v", got.timestamp, want.timestamp)
				}
				if got.chunkCount != want.chunkCount {
					t.Errorf("got=%v, want %v", got.chunkCount, want.chunkCount)
				}
				if !reflect.DeepEqual(got.referencedPackets, want.referencedPackets) {
					t.Errorf("got=%v, want %v", got.referencedPackets, want.referencedPackets)
				}
			}
		})
	}
}

// Connections are split into separate streams after being inactive for too long.
func TestFromPcapInactivityTimeout(t *testing.T) {
	timeout := -streams.InactivityTimeout
	for _, proto := range []layers.IPProtocol{layers.IPProtocolTCP, layers.IPProtocolUDP} {
		for _, tc := range []struct {
			name        string
			offsets     []time.Duration
			wantStreams int
		}{
			{"active", []time.Duration{0, timeout / 2, timeout, timeout * 3 / 2}, 1},
			{"at timeout", []time.Duration{0, timeout}, 1},
			{"after timeout", []time.Duration{0, timeout + 2*time.Second}, 2},
			{"timeout twice", []time.Duration{0, 2 * timeout, 4 * timeout}, 3},
		} {
			t.Run(fmt.Sprintf("%s %s", proto, tc.name), func(t *testing.T) {
				pcapDir := t.TempDir()
				writePcap(t, path.Join(pcapDir, "test.pcap"), proto, tc.offsets)
				b, err := New(t.TempDir(), t.TempDir(), t.TempDir(), nil)
				if err != nil {
					t.Fatalf("New failed: %v", err)
				}
				_, _, indexes, _, _, _, err := b.FromPcap(pcapDir, []string{"test.pcap"}, nil)
				if err != nil {
					t.Fatalf("FromPcap failed: %v", err)
				}
				got := 0
				for _, idx := range indexes {
					got += idx.StreamCount()
					if err := idx.Close(); err != nil {
						t.Errorf("Close failed: %v", err)
					}
				}
				if got != tc.wantStreams {
					t.Errorf("got %d streams, want %d", got, tc.wantStreams)
				}
			})
		}
	}
}

// writePcap creates a pcap with packets of a single connection at the given offsets.
func writePcap(t *testing.T, filename string, proto layers.IPProtocol, offsets []time.Duration) {
	t.Helper()
	f, err := os.Create(filename)
	if err != nil {
		t.Fatal(err)
	}
	w := pcapgo.NewWriter(f)
	if err := w.WriteFileHeader(0xffff, layers.LinkTypeIPv4); err != nil {
		t.Fatal(err)
	}
	for _, offset := range offsets {
		ip := &layers.IPv4{
			Version:  4,
			TTL:      64,
			Protocol: proto,
			SrcIP:    net.IP{10, 0, 0, 1},
			DstIP:    net.IP{10, 0, 0, 2},
		}
		var transport gopacket.SerializableLayer
		switch proto {
		case layers.IPProtocolTCP:
			transport = &layers.TCP{SrcPort: 1234, DstPort: 80, SYN: true, Seq: 1}
		case layers.IPProtocolUDP:
			transport = &layers.UDP{SrcPort: 1234, DstPort: 53}
		}
		buf := gopacket.NewSerializeBuffer()
		if err := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true}, ip, transport); err != nil {
			t.Fatal(err)
		}
		ci := gopacket.CaptureInfo{
			Timestamp:     t1.Add(offset),
			CaptureLength: len(buf.Bytes()),
			Length:        len(buf.Bytes()),
		}
		if err := w.WritePacket(ci, buf.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
