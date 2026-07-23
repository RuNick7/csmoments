package processing

import (
	"bytes"
	"strings"
	"testing"
)

// A corrupt/non-demo file must fail cleanly (return an error, not panic),
// so the worker can mark the demo 'failed' instead of crashing — this is
// the exact scenario the M4 milestone's verification step calls for.
func TestParseDemo_CorruptFile_FailsCleanly(t *testing.T) {
	garbage := bytes.Repeat([]byte{0x00, 0xFF, 0x42, 0x13}, 1024) // 4KB of non-demo bytes

	var log bytes.Buffer
	result, err := ParseDemo(bytes.NewReader(garbage), &log)

	if err == nil {
		t.Fatalf("expected ParseDemo to return an error for a corrupt file, got result: %+v", result)
	}
}

func TestParseDemo_EmptyFile_FailsCleanly(t *testing.T) {
	var log bytes.Buffer
	_, err := ParseDemo(strings.NewReader(""), &log)
	if err == nil {
		t.Fatal("expected ParseDemo to return an error for an empty file")
	}
}
