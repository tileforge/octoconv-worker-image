package convert

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func readRaster(t *testing.T, file string) (image.Image, int) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return m, len(data)
}

func TestOptimizeFallbackRequiresAValidCandidate(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 32, 32)), nil); err != nil {
		t.Fatal(err)
	}
	jpg := func(comment string) []byte {
		header := []byte{255, 216, 255, 254, 0, byte(len(comment) + 2)}
		return append(append(header, comment...), buf.Bytes()[2:]...)
	}
	original := jpg("abc")
	input := write("in.jpg", original)
	out := filepath.Join(dir, "out.jpg")
	failed := errors.New("simulated codec failure")
	for _, tc := range []struct {
		candidate        []byte
		encode, validate error
		valid            bool
	}{
		{jpg("abcde"), nil, nil, true},
		{jpg("xyz"), nil, nil, true},
		{jpg("xyz"), failed, nil, false},
		{jpg("xyz"), nil, failed, false},
		{bytes.Repeat(original, 2), nil, nil, false},
		{bytes.Repeat([]byte("x"), len(original)), nil, nil, false},
	} {
		c := OptimizeConverter{run: func(_ context.Context, engine string, args ...string) error {
			if engine == "vips" {
				return tc.validate
			}
			if err := os.WriteFile(args[len(args)-2], tc.candidate, 0600); err != nil {
				t.Fatal(err)
			}
			return tc.encode
		}}
		err := c.Convert(t.Context(), input, out, nil)
		data, readErr := os.ReadFile(out)
		if tc.valid {
			if err != nil || !bytes.Equal(data, original) {
				t.Fatalf("original not selected: %v", err)
			}
			if err := os.Remove(out); err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !os.IsNotExist(readErr) {
			t.Fatalf("invalid candidate succeeded: %v", err)
		}
	}
}
