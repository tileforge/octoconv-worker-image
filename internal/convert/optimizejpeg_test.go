package convert

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func optimizeJPEGFrame(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func jpegWithSegment(frame []byte, marker byte, payload []byte) []byte {
	header := binary.BigEndian.AppendUint16([]byte{0xff, 0xd8, 0xff, marker}, uint16(len(payload)+2))
	return bytes.Join([][]byte{header, payload, frame[2:]}, nil)
}

func TestOptimizeRejectsMultiPictureJPEG(t *testing.T) {
	frame := optimizeJPEGFrame(t)
	// APP2 MP Index with two MP entries. Offsets start at the TIFF header.
	index := []byte("MPF\x00MM\x00\x2a\x00\x00\x00\x08\x00\x03" +
		"\xb0\x00\x00\x07\x00\x00\x00\x040100" +
		"\xb0\x01\x00\x04\x00\x00\x00\x01\x00\x00\x00\x02" +
		"\xb0\x02\x00\x07\x00\x00\x00\x20\x00\x00\x00\x32\x00\x00\x00\x00")
	first := uint32(len(frame) + 4 + len(index) + 32)
	for _, field := range []uint32{0x20030000, first, 0, 0, 0, uint32(len(frame)), first - 10, 0} {
		index = binary.BigEndian.AppendUint32(index, field)
	}
	indexed := jpegWithSegment(frame, 0xe2, index)
	for name, data := range map[string][]byte{
		"mpo":                  append(bytes.Clone(indexed), frame...),
		"missing-second-image": indexed,
		"concatenated":         bytes.Repeat(frame, 2),
		"padded":               bytes.Join([][]byte{frame, frame}, make([]byte, 32768)),
		"another-scan":         append(bytes.Clone(frame), frame[bytes.Index(frame, []byte{0xff, 0xda}):]...),
		"another-frame":        append(bytes.Clone(frame[:len(frame)-2]), frame[2:]...),
	} {
		for _, mode := range []string{"lossless", "lossy"} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				dir := t.TempDir()
				in, out := filepath.Join(dir, "in.jpg"), filepath.Join(dir, "out.jpg")
				if err := os.WriteFile(in, data, 0600); err != nil {
					t.Fatal(err)
				}
				c := OptimizeConverter{run: func(_ context.Context, engine string, _ ...string) error {
					t.Fatalf("multi-picture JPEG reached %s", engine)
					return nil
				}}
				if err := c.Convert(t.Context(), in, out, map[string]any{"mode": mode}); !errors.Is(err, errOptimizeImage) {
					t.Fatalf("expected single-frame error, got %v", err)
				}
			})
		}
	}
}

func TestOptimizeSingleJPEG(t *testing.T) {
	frame := optimizeJPEGFrame(t)
	check := func(t *testing.T, data []byte) {
		t.Helper()
		path := filepath.Join(t.TempDir(), "single.jpg")
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := inspectRaster(t.Context(), path, "jpg", true); err != nil {
			t.Fatal(err)
		}
	}
	photo := jpegWithSegment(frame, 0xe1, append([]byte("Exif\x00\x00"), frame...))
	photo = jpegWithSegment(photo, 0xe2, append([]byte("ICC_PROFILE\x00MPF\x00"), frame...))
	photo = jpegWithSegment(photo, 0xfe, append([]byte("MPF\x00"), frame...))
	check(t, append(photo, 0, 0, 0xff))
	t.Run("progressive", func(t *testing.T) {
		if _, err := exec.LookPath("jpegtran"); err != nil {
			t.Skip(err)
		}
		cmd := exec.CommandContext(t.Context(), "jpegtran", "-progressive")
		cmd.Stdin = bytes.NewReader(frame)
		progressive, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		check(t, progressive)
	})
}
