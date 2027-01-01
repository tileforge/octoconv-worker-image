package convert

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"
)

func TestOptimizeOptions(t *testing.T) {
	for _, tc := range []struct {
		format, params string
		want           int
	}{
		{"jpg", "", 0}, {"webp", "{}", 0}, {"png", `{"mode":"lossless"}`, 0},
		{"jpg", `{"mode":"lossy"}`, 80}, {"webp", `{"mode":"lossy","quality":1}`, 1},
		{"jpg", `{"mode":"lossy","quality":100}`, 100}, {"png", `{"mode":"lossy"}`, -1},
		{"jpg", `{"quality":80}`, -1}, {"webp", `{"quality":80,"mode":"lossless"}`, -1},
		{"webp", `{"mode":"lossy","quality":0}`, -1}, {"jpg", `{"mode":"lossy","quality":101}`, -1},
		{"jpg", `{"mode":"lossy","quality":45.5}`, -1}, {"jpg", `{"mode":"lossy","quality":"80"}`, -1},
		{"jpg", `{"mode":"lossy","quality":null}`, -1}, {"jpg", `{"mode":"lossy","mode":"lossy"}`, -1},
		{"jpg", `{"mode":"lossy","flag":true}`, -1}, {"png", "null", -1}, {"jpg", `{"mode":""}`, -1},
	} {
		opts, err := OptimizeOptions(tc.format, []byte(tc.params))
		if (err != nil) != (tc.want == -1) {
			t.Errorf("%+v: %v", tc, err)
		}
		if err == nil {
			if q, err := optimizeQuality(tc.format, opts); err != nil || q != tc.want {
				t.Errorf("%+v: quality %d, %v", tc, q, err)
			}
		}
	}
}

func TestOptimizeRejectsInvalidInput(t *testing.T) {
	png, err := preflightPNG()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.png"), filepath.Join(dir, "out.png")
	write := func(data []byte) {
		if err := os.WriteFile(in, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	c := OptimizeConverter{}
	write(png)
	if err := c.Convert(t.Context(), in, out+".jpg", nil); !errors.Is(err, errOptimizeImage) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := c.Convert(ctx, in, out, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := os.Truncate(in, MaxFileBytes+1); err != nil {
		t.Fatal(err)
	}
	if err := c.Convert(t.Context(), in, out, nil); !errors.Is(err, ErrInputTooLarge) {
		t.Fatal(err)
	}
	bomb := bytes.Clone(png)
	binary.BigEndian.PutUint32(bomb[16:20], 100_000_001)
	binary.BigEndian.PutUint32(bomb[29:33], crc32.ChecksumIEEE(bomb[12:29]))
	apng := append(bytes.Clone(png[:33]), []byte("\x00\x00\x00\x08acTL\x00\x00\x00\x02\x00\x00\x00\x00")...)
	apng = binary.BigEndian.AppendUint32(apng, crc32.ChecksumIEEE(apng[37:]))
	for _, data := range [][]byte{bomb, append(apng, png[33:]...), png[:len(png)-1], []byte("not png")} {
		write(data)
		if err := c.Convert(t.Context(), in, out, nil); !errors.Is(err, errOptimizeImage) {
			t.Errorf("invalid PNG: %v", err)
		}
	}
	webp := []byte("RIFF\x16\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\x01\x00\x00\x01\x00\x00")
	in, out = in+".webp", out+".webp"
	write(webp)
	if err := c.Convert(t.Context(), in, out, nil); !errors.Is(err, errOptimizeImage) {
		t.Errorf("animated WebP: %v", err)
	}
	in, out = in+".jpg", out+".jpg"
	frame := optimizeJPEGFrame(t)
	write(frame)
	if err := c.Convert(ctx, in, out, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, tail := range [][]byte{nil, {0xff}, {0xff, 0xfe, 0, 1}, {0xff, 0xfe, 0, 8, 0xff, 0xd9}} {
		write(append(bytes.Clone(frame[:len(frame)-2]), tail...))
		if err := c.Convert(t.Context(), in, out, nil); !errors.Is(err, errOptimizeImage) {
			t.Errorf("invalid JPEG tail %x: %v", tail, err)
		}
	}
}
