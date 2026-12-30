package convert

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tileforge/octoconv-worker-image/internal/sandbox"
)

func TestOptimizeCodecs(t *testing.T) {
	if worker := os.Getenv("IMAGE_TEST_WORKER"); worker != "" {
		Current().WithSandbox([]string{worker, sandbox.ExecMode})
		t.Cleanup(func() { Current().WithSandbox(nil) })
	}
	dir := t.TempDir()
	m := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	for y := range 128 {
		for x := range 128 {
			m.SetNRGBA(x, y, color.NRGBA{17, 120, byte(y * x), byte(x * 2)})
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&buf, m); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "in.")
	if err := os.WriteFile(src+"png", buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	buf.Reset()
	if err := jpeg.Encode(&buf, m, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src+"jpg", buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	for format, tool := range map[string]string{"webp": "cwebp", "png": "optipng", "jpg": "jpegtran"} {
		t.Run(format, func(t *testing.T) {
			for _, cmd := range []string{tool, "vips"} {
				if _, err := exec.LookPath(cmd); err != nil && os.Getenv("IMAGE_TEST_WORKER") == "" {
					t.Skip(err)
				}
			}
			in := src + format
			if format == "webp" {
				if err := optimizerRunner(dir)(t.Context(), "cwebp", "-exact", "-lossless", "-m", "0", src+"png", "-o", in); err != nil {
					t.Fatal(err)
				}
			}
			before, size := readRaster(t, in)
			for _, q := range []int{0, 1, 80, 100} {
				var opts map[string]any
				if q > 0 {
					if format == "png" {
						break
					}
					opts = map[string]any{"mode": "lossy", "quality": q}
				}
				out := filepath.Join(dir, "out."+format)
				if err := (OptimizeConverter{}).Convert(t.Context(), in, out, opts); err != nil {
					t.Fatal(err)
				}
				after, n := readRaster(t, out)
				t.Logf("quality %d: %d -> %d", q, size, n)
				if n > size || after.Bounds() != before.Bounds() || (q == 0 && !reflect.DeepEqual(before, after)) {
					t.Fatal("size, dimensions or decoded pixels changed unexpectedly")
				}
				for y := range 128 {
					for x := range 128 {
						_, _, _, a := before.At(x, y).RGBA()
						_, _, _, b := after.At(x, y).RGBA()
						if a != b {
							t.Fatal("alpha changed")
						}
					}
				}
				if err := os.Remove(out); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
