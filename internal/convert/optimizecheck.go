package convert

import (
	"context"
	"encoding/binary"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"os"

	"golang.org/x/image/webp"
)

var errOptimizeImage = errors.New("expected a valid single-frame image")

type raster struct {
	size       int64
	dimensions image.Point
}

// Bound dimensions before the codec allocates a pixel buffer. Keep this in
// sync with Core's default MAX_IMAGE_PIXELS.
func inspectRaster(ctx context.Context, path, format string, source bool) (raster, error) {
	file, info, err := OpenJobFile(path)
	if err != nil {
		return raster{}, err
	}
	defer file.Close()
	if source && info.Size() > MaxFileBytes {
		return raster{}, ErrInputTooLarge
	}
	var cfg image.Config
	switch format {
	case "jpg":
		cfg, err = jpeg.DecodeConfig(file)
	case "png":
		cfg, err = png.DecodeConfig(file)
	case "webp":
		cfg, err = webp.DecodeConfig(file)
	}
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || uint64(cfg.Width)*uint64(cfg.Height) > 100_000_000 {
		return raster{}, errOptimizeImage
	}
	if format == "jpg" {
		err = checkJPEG(ctx, file, info.Size())
	} else {
		err = checkChunks(ctx, file, info.Size(), format)
	}
	if err != nil {
		return raster{}, err
	}
	return raster{info.Size(), image.Pt(cfg.Width, cfg.Height)}, ctx.Err()
}

// Walk length-delimited chunks so that compressed data and metadata containing
// a chunk name cannot be mistaken for animation.
func checkChunks(ctx context.Context, file *os.File, size int64, format string) error {
	var header [8]byte
	offset := int64(8)
	if format == "webp" {
		if _, err := file.ReadAt(header[:], 0); err != nil || int64(binary.LittleEndian.Uint32(header[4:]))+8 != size {
			return errOptimizeImage
		}
		offset = 12
	}
	for offset < size {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := file.ReadAt(header[:], offset); err != nil {
			return errOptimizeImage
		}
		if format == "png" {
			switch string(header[4:]) {
			case "acTL", "fcTL", "fdAT":
				return errOptimizeImage
			}
			offset += 12 + int64(binary.BigEndian.Uint32(header[:4]))
			continue
		}
		switch string(header[:4]) {
		case "ANIM", "ANMF":
			return errOptimizeImage
		case "VP8X":
			var flags [1]byte
			if _, err := file.ReadAt(flags[:], offset+8); err != nil || flags[0]&2 != 0 {
				return errOptimizeImage
			}
		}
		n := int64(binary.LittleEndian.Uint32(header[4:]))
		offset += 8 + n + n%2
	}
	if offset != size {
		return errOptimizeImage
	}
	return nil
}
