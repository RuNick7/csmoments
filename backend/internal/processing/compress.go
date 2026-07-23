package processing

import (
	"fmt"
	"io"

	"github.com/klauspost/compress/zstd"
)

// CompressLevel is the zstd encoder speed/ratio tradeoff used for stored
// demos. klauspost/compress/zstd is pure Go (no cgo) but only exposes 4 named
// speed modes rather than the reference library's numeric 1-22 levels — see
// the M3 verification note in the project plan: SpeedBetterCompression vs
// SpeedBestCompression needs to be sanity-checked against real demo files for
// compression ratio vs CPU time before this default is treated as final.
const CompressLevel = zstd.SpeedBetterCompression

// CompressToWriter streams src through a zstd encoder into dst, without
// buffering the whole demo in memory. Returns the number of compressed bytes written.
func CompressToWriter(dst io.Writer, src io.Reader) (int64, error) {
	countingDst := &countingWriter{w: dst}

	enc, err := zstd.NewWriter(countingDst, zstd.WithEncoderLevel(CompressLevel))
	if err != nil {
		return 0, fmt.Errorf("creating zstd encoder: %w", err)
	}

	if _, err := io.Copy(enc, src); err != nil {
		enc.Close()
		return 0, fmt.Errorf("compressing: %w", err)
	}
	if err := enc.Close(); err != nil {
		return 0, fmt.Errorf("closing zstd encoder: %w", err)
	}

	return countingDst.n, nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}
