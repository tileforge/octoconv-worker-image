package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/jpeg"
	"os"
	"os/exec"
	"reflect"
	"testing"

	"github.com/tileforge/octoconv-worker-image/internal/convert"
	"github.com/tileforge/octoconv-worker-image/internal/sandbox"
)

func TestOptimizeManifestAndAssignments(t *testing.T) {
	data, err := os.ReadFile("../../schema/manifest-image-optimize.json")
	if err != nil {
		t.Fatal(err)
	}
	op, err := manifestOperation(data)
	if err != nil || op != "optimize" {
		t.Fatalf("manifest: %s %v", op, err)
	}
	for _, tc := range []struct{ from, to, params string }{
		{"jpg", "png", "{}"}, {"png", "png", `{"mode":"lossy"}`},
		{"jpeg", "jpeg", "{}"}, {"../jpg", "../jpg", "{}"}, {"gif", "gif", "{}"},
	} {
		rec := &recordingConverter{}
		fails, puts := runImageAssignment(t, op, nil, tc.from, tc.to, []byte(tc.params), rec, 1024)
		if fails != 1 || len(puts) != 0 {
			t.Errorf("accepted %+v", tc)
		}
	}
}

func TestOptimizeJPEGAssignment(t *testing.T) {
	if worker := os.Getenv("IMAGE_TEST_WORKER"); worker != "" {
		convert.Current().WithSandbox([]string{worker, sandbox.ExecMode})
		t.Cleanup(func() { convert.Current().WithSandbox(nil) })
	} else {
		for _, tool := range []string{"vips", "jpegtran"} {
			if _, err := exec.LookPath(tool); err != nil {
				t.Skip(err)
			}
		}
	}
	var src bytes.Buffer
	if err := jpeg.Encode(&src, image.NewGray(image.Rect(0, 0, 128, 64)), nil); err != nil {
		t.Fatal(err)
	}
	exif := []byte("Exif\x00\x00II*\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	icc := []byte("ICC_PROFILE\x00\x01\x01test-profile")
	input := []byte{0xff, 0xd8}
	for i, marker := range [][]byte{exif, icc} {
		input = append(input, 0xff, 0xe1+byte(i))
		input = binary.BigEndian.AppendUint16(input, uint16(len(marker)+2))
		input = append(input, marker...)
	}
	input = append(input, src.Bytes()[2:]...)
	run := func(data []byte, limit int64) (int, []putBody) {
		return runImageAssignment(t, "optimize", data, "jpg", "jpg", nil, nil, limit)
	}
	fails, puts := run(input, convert.MaxFileBytes)
	if fails != 0 || len(puts) != 1 || puts[0].contentType != "image/jpeg" {
		t.Fatalf("failures %d, uploads %d", fails, len(puts))
	}
	out := puts[0].body
	if len(out) >= len(input) || !bytes.Contains(out, exif) || !bytes.Contains(out, icc) {
		t.Fatalf("expected smaller JPEG preserving markers, %d -> %d", len(input), len(out))
	}
	before, err := jpeg.Decode(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	after, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatalf("decoded JPEG changed: %v", err)
	}
	for _, tc := range []struct {
		data  []byte
		limit int64
	}{
		{input, 1}, {input[:len(input)-5], convert.MaxFileBytes}, {[]byte("corrupt"), 100},
	} {
		if fails, puts := run(tc.data, tc.limit); fails != 1 || len(puts) != 0 {
			t.Fatal("invalid or oversized image uploaded")
		}
	}
}
