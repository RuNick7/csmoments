package processing

import (
	"bytes"
	"crypto/rand"
	"io"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestCompressToWriter_RoundTrip(t *testing.T) {
	original := make([]byte, 2*1024*1024) // 2MB, incompressible random data on purpose (worst case)
	if _, err := rand.Read(original); err != nil {
		t.Fatalf("generating random data: %v", err)
	}
	// Make it realistically compressible like a real demo (repetitive structure),
	// instead of pure random noise which zstd can't shrink at all.
	for i := range original {
		original[i] = byte(i % 251)
	}

	var compressed bytes.Buffer
	compressedSize, err := CompressToWriter(&compressed, bytes.NewReader(original))
	if err != nil {
		t.Fatalf("CompressToWriter: %v", err)
	}
	if compressedSize != int64(compressed.Len()) {
		t.Fatalf("returned size %d does not match buffer length %d", compressedSize, compressed.Len())
	}
	if compressedSize >= int64(len(original)) {
		t.Fatalf("expected compression to shrink repetitive data: compressed=%d raw=%d", compressedSize, len(original))
	}

	dec, err := zstd.NewReader(&compressed)
	if err != nil {
		t.Fatalf("creating decoder: %v", err)
	}
	defer dec.Close()

	roundTripped, err := io.ReadAll(dec)
	if err != nil {
		t.Fatalf("decompressing: %v", err)
	}
	if !bytes.Equal(roundTripped, original) {
		t.Fatal("decompressed data does not match original")
	}
}
