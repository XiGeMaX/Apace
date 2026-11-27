package logo

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestIconIsSquarePNG(t *testing.T) {
	t.Parallel()

	pngSignature := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	if len(Icon) < 24 || !bytes.Equal(Icon[:8], pngSignature) {
		t.Fatal("embedded icon is not a PNG")
	}
	if string(Icon[12:16]) != "IHDR" {
		t.Fatal("embedded icon is missing the IHDR chunk")
	}
	width := binary.BigEndian.Uint32(Icon[16:20])
	height := binary.BigEndian.Uint32(Icon[20:24])
	if width != 512 || height != 512 {
		t.Fatalf("embedded icon is %dx%d, want 512x512", width, height)
	}
}
