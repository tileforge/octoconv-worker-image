package convert

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

func init() {
	Default.Register(OptimizeConverter{})
}

// OptimizeConverter recompresses single-frame images in their original format.
type OptimizeConverter struct{ run commandRunner }

func (OptimizeConverter) Operation() string { return OperationOptimize }

func (OptimizeConverter) Pairs() []Pair {
	return []Pair{{"jpg", "jpg"}, {"png", "png"}, {"webp", "webp"}}
}

func (c OptimizeConverter) Convert(ctx context.Context, input, output string, opts map[string]any) error {
	format := strings.TrimPrefix(filepath.Ext(input), ".")
	if filepath.Ext(input) != filepath.Ext(output) || filepath.Dir(input) != filepath.Dir(output) || input == output {
		return errOptimizeImage
	}
	quality, err := optimizeQuality(format, opts)
	if err != nil {
		return err
	}
	source, err := inspectRaster(ctx, input, format, true)
	if err != nil {
		return err
	}
	if c.run == nil {
		c.run = optimizerRunner(filepath.Dir(output))
	}
	candidate := output + ".candidate." + format
	defer os.Remove(candidate)
	name, args := optimizer(format, quality, input, candidate)
	if err := c.run(ctx, name, args...); err != nil {
		return err
	}
	result, err := inspectRaster(ctx, candidate, format, false)
	if err != nil {
		return err
	}
	if result.dimensions != source.dimensions {
		return errOptimizeImage
	}
	// Force full decoding, including the last scanline, even when we expect
	// to discard the candidate. Decoder errors must never trigger fallback.
	if err := c.run(ctx, "vips", "avg", candidate+"[fail-on=error]"); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if result.size >= source.size {
		return os.Link(input, output)
	}
	return os.Rename(candidate, output)
}

func optimizer(format string, quality int, input, candidate string) (string, []string) {
	switch format {
	case "jpg":
		if quality == 0 {
			return "jpegtran", []string{"-strict", "-copy", "all", "-optimize", "-outfile", candidate, input}
		}
		return "vips", []string{"jpegsave", input + "[fail-on=warning]", candidate, "--Q", strconv.Itoa(quality), "--optimize-coding"}
	case "png":
		return "optipng", []string{"-quiet", "-nx", "-force", "-out", candidate, input}
	default: // WebP
		args := []string{"-quiet", "-exact", "-metadata", "all", "-m", "6"}
		if quality == 0 {
			args = append(args, "-lossless")
		} else {
			args = append(args, "-q", strconv.Itoa(quality))
		}
		return "cwebp", append(args, input, "-o", candidate)
	}
}

func optimizerRunner(dir string) commandRunner {
	return func(ctx context.Context, name string, args ...string) error {
		ex := Current().jobEngines(dir, []string{name})
		if _, err := ex.run(ctx, name, args...); err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return errors.New("image optimization failed")
		}
		return nil
	}
}
