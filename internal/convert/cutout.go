package convert

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

const (
	OperationCutout = "cutout"
	MaxCutoutInput  = 16 << 20
	MaxCutoutOutput = 64 << 20
	cutoutScript    = "/opt/cutout/segment.py"
)

var cutoutColor = regexp.MustCompile(`^(?:transparent|white|#[0-9a-fA-F]{6})$`)

func cutoutBackground(opts map[string]any) (string, error) {
	if len(opts) == 0 {
		return "transparent", nil
	}
	bg, ok := opts["background"].(string)
	if len(opts) != 1 || !ok || !cutoutColor.MatchString(bg) {
		return "", errors.New("invalid cutout background")
	}
	return bg, nil
}

// CutoutOptions accepts only the public background field. Other operations
// continue to reject nonempty parameters.
func CutoutOptions(raw []byte) (map[string]any, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var opts map[string]any
	if jsonv2.Unmarshal(raw, &opts) != nil || opts == nil {
		return nil, errors.New("invalid cutout parameters")
	}
	_, err := cutoutBackground(opts)
	return opts, err
}

type CutoutConverter struct{ Image *LibvipsConverter }

func (CutoutConverter) Operation() string { return OperationCutout }

func (CutoutConverter) Pairs() []Pair {
	return []Pair{{"jpg", "png"}, {"jpg", "webp"}, {"png", "png"}, {"png", "webp"}, {"webp", "png"}, {"webp", "webp"}}
}

// Use a separate engine and grants. Converting and rendering with vips never
// need the model or the Python runtime.
func (c CutoutConverter) run(ctx context.Context, dir string, args ...string) error {
	if c.Image == nil || !c.Image.sandbox.confines() {
		return ErrEngineSandboxUnavailable
	}
	work, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	ro := append([]string{"/usr/local/lib", "/opt/cutout", "/sys/devices/system/cpu"}, imageReadOnly...)
	engine := c.Image.sandbox.forJobRW(work, nil, ro, []string{"python3"}).withEnv([]string{
		"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "HOME=" + work, "TMPDIR=" + work,
		"OPENBLAS_NUM_THREADS=1", "OMP_NUM_THREADS=1",
	})
	_, err = engine.run(ctx, "python3", append([]string{"-I", "-B", cutoutScript}, args...)...)
	return err
}

func (c CutoutConverter) Preflight(ctx context.Context) error {
	dir, err := os.MkdirTemp("", "cutout-check-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	return c.run(ctx, dir, "--check")
}

func (c CutoutConverter) Convert(ctx context.Context, input, output string, opts map[string]any) error {
	bg, err := cutoutBackground(opts)
	if err != nil {
		return err
	}
	return c.run(ctx, filepath.Dir(input), input, output, bg)
}
