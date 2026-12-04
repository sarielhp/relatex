package zgzip

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"sync"
	"testing"
)

// gzipStream frames a raw deflate stream with an arbitrary header and the standard trailer.
func gzipStream(flags byte, headerExtra, name, comment []byte, plain, deflated []byte) []byte {
	stream := []byte{0x1f, 0x8b, 8, flags, 0, 0, 0, 0, 0, 3}
	if flags&0x04 != 0 {
		stream = binary.LittleEndian.AppendUint16(stream, uint16(len(headerExtra)))
		stream = append(stream, headerExtra...)
	}
	if name != nil {
		stream = append(stream, name...)
		stream = append(stream, 0)
	}
	if comment != nil {
		stream = append(stream, comment...)
		stream = append(stream, 0)
	}
	if flags&0x02 != 0 {
		stream = binary.LittleEndian.AppendUint16(stream, uint16(crc32.ChecksumIEEE(stream)))
	}
	stream = append(stream, deflated...)
	trailer := make([]byte, 8)
	binary.LittleEndian.PutUint32(trailer, crc32.ChecksumIEEE(plain))
	binary.LittleEndian.PutUint32(trailer[4:], uint32(len(plain)))
	return append(stream, trailer...)
}

func TestDecompressRejectsMalformedStreams(t *testing.T) {
	plain := bytes.Repeat([]byte("malformed gzip stream "), 20)
	deflated, err := Deflate(plain, Quick)
	if err != nil {
		t.Fatal(err)
	}
	valid := gzipStream(0, nil, nil, nil, plain, deflated)
	truncated := valid[:len(valid)-10]
	badCRC := bytes.Clone(valid)
	badCRC[len(badCRC)-8] ^= 0xff
	badSize := bytes.Clone(valid)
	badSize[len(badSize)-4] ^= 0xff
	nameTruncated := gzipStream(0x08, nil, []byte("a-name-that-never-ends"), nil, plain, deflated)
	nameTruncated = nameTruncated[:len(nameTruncated)-len(deflated)-8-1]
	cases := map[string][]byte{
		"nil":            nil,
		"empty":          {},
		"header only":    {0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 3},
		"bad magic":      {0x1e, 0x8b, 8, 0, 0, 0, 0, 0, 0, 3},
		"bad method":     {0x1f, 0x8b, 7, 0, 0, 0, 0, 0, 0, 3},
		"truncated":      truncated,
		"bad crc":        badCRC,
		"bad size":       badSize,
		"truncated name": nameTruncated,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decompress(data, int64(len(plain)+1)); err == nil {
				t.Fatal("malformed stream accepted")
			}
		})
	}
}

func TestDecompressAcceptsHeaderEdgeCases(t *testing.T) {
	plain := []byte("gzip header edge case")
	deflated, err := Deflate(plain, Quick)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][]byte{
		"extra":      gzipStream(0x04, []byte("ab"), nil, nil, plain, deflated),
		"name":       gzipStream(0x08, nil, []byte("document.json"), nil, plain, deflated),
		"comment":    gzipStream(0x10, nil, nil, []byte("comment"), plain, deflated),
		"header crc": gzipStream(0x02, nil, nil, nil, plain, deflated),
		"all":        gzipStream(0x1e, []byte("xy"), []byte("name"), []byte("comment"), plain, deflated),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			back, err := Decompress(data, int64(len(plain)+1))
			if err != nil || !bytes.Equal(back, plain) {
				t.Fatalf("round trip failed: %v", err)
			}
		})
	}
}

func TestDecompressLimitAndEmptyInput(t *testing.T) {
	empty, err := Compress(nil)
	if err != nil {
		t.Fatal(err)
	}
	if back, decompressErr := Decompress(empty, 16); decompressErr != nil || len(back) != 0 {
		t.Fatalf("empty stream: %v, %q", decompressErr, back)
	}
	plain := bytes.Repeat([]byte("0123456789"), 10)
	compressed, err := Compress(plain)
	if err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int64{0, 1, 9, 50} {
		back, err := Decompress(compressed, limit)
		if err != nil {
			t.Fatalf("limit %d: %v", limit, err)
		}
		if want := int(min(limit+1, int64(len(plain)))); len(back) != want {
			t.Fatalf("limit %d: %d bytes, want %d", limit, len(back), want)
		}
		if !bytes.Equal(back, plain[:len(back)]) {
			t.Fatalf("limit %d: prefix differs", limit)
		}
	}
}

func TestConcurrentCompressAndDecompressRoundTrips(t *testing.T) {
	shared := bytes.Repeat([]byte("shared concurrent gzip payload\n"), 64)
	sharedCompressed, err := Compress(shared)
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for worker := range 8 {
		group.Go(func() {
			for iteration := range 25 {
				plain := bytes.Repeat([]byte{byte('a' + (worker+iteration)%26)}, 512)
				compressed, err := Compress(plain)
				if err != nil {
					t.Errorf("worker %d compress: %v", worker, err)
					return
				}
				back, err := Decompress(compressed, int64(len(plain)))
				if err != nil || !bytes.Equal(back, plain) {
					t.Errorf("worker %d round trip: %v", worker, err)
					return
				}
				if back, err := Decompress(sharedCompressed, int64(len(shared))); err != nil || !bytes.Equal(back, shared) {
					t.Errorf("worker %d shared stream: %v", worker, err)
					return
				}
			}
		})
	}
	group.Wait()
}
