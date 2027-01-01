package convert

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
)

// DecodeConfig already checked the initial SOI. Visit every scan, skipping
// length-delimited segments so embedded thumbnails cannot look like pictures.
func checkJPEG(ctx context.Context, file io.ReaderAt, size int64) error {
	r := bufio.NewReaderSize(io.NewSectionReader(file, 2, size-2), 32<<10)
	var frame, scan, ended bool
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, err := r.ReadSlice(0xff)
		if err == bufio.ErrBufferFull {
			continue
		}
		marker := byte(0xff)
		for err == nil && marker == 0xff { // skip optional fill bytes
			if err := ctx.Err(); err != nil {
				return err
			}
			marker, err = r.ReadByte()
		}
		if err == io.EOF && ended {
			return nil
		}
		if err != nil {
			return errOptimizeImage
		}
		switch {
		case marker == 0xd8: // another SOI, even after padding
			return errOptimizeImage
		// SOF markers occupy 0xc0..0xcf except DHT, JPG and DAC.
		case marker >= 0xc0 && marker <= 0xcf && marker != 0xc4 && marker != 0xc8 && marker != 0xcc:
			if frame {
				return errOptimizeImage
			}
			frame = true
		case marker == 0xda: // progressive JPEG has multiple scans in one frame
			if ended || !frame {
				return errOptimizeImage
			}
			scan = true
		case ended: // tolerate unrelated trailing data
			continue
		case marker == 0xd9:
			if !scan {
				return errOptimizeImage
			}
			ended = true
			continue
		case marker == 0 || marker == 1 || marker >= 0xd0 && marker <= 0xd7:
			continue // stuffed byte, TEM or restart marker
		}
		if err := skipJPEGSegment(r, marker); err != nil {
			return err
		}
	}
}

func skipJPEGSegment(r *bufio.Reader, marker byte) error {
	length, err := r.Peek(2)
	if err != nil {
		return errOptimizeImage
	}
	n := int(binary.BigEndian.Uint16(length))
	if n < 2 {
		return errOptimizeImage
	}
	// Only a signature at the start of an APP2 payload identifies MPF.
	if marker == 0xe2 && n >= 6 {
		header, err := r.Peek(6)
		if err != nil || string(header[2:]) == "MPF\x00" {
			return errOptimizeImage
		}
	}
	if _, err := r.Discard(n); err != nil {
		return errOptimizeImage
	}
	return nil
}
