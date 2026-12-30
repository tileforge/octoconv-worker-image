package convert

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
)

const OperationOptimize = "optimize"

var errOptimizeOptions = errors.New("invalid image optimization parameters")

// OptimizeOptions rejects duplicate fields and non-integer JSON quality values
// before the worker downloads the source file.
func OptimizeOptions(format string, raw []byte) (map[string]any, error) {
	var fields map[string]jsontext.Value
	if len(raw) != 0 && (jsonv2.Unmarshal(raw, &fields) != nil || fields == nil) {
		return nil, errOptimizeOptions
	}
	opts := make(map[string]any)
	for name, value := range fields {
		switch name {
		case "mode":
			var mode string
			if jsonv2.Unmarshal(value, &mode) != nil {
				return nil, errOptimizeOptions
			}
			opts[name] = mode
		case "quality":
			var q int
			if jsonv2.Unmarshal(value, &q) != nil {
				return nil, errOptimizeOptions
			}
			opts[name] = q
		default:
			return nil, errOptimizeOptions
		}
	}
	_, err := optimizeQuality(format, opts)
	return opts, err
}

// A zero quality selects the lossless encoder.
func optimizeQuality(format string, opts map[string]any) (int, error) {
	if format != "jpg" && format != "png" && format != "webp" {
		return 0, errOptimizeOptions
	}
	if len(opts) == 0 || (len(opts) == 1 && opts["mode"] == "lossless") {
		return 0, nil
	}
	if format == "png" || opts["mode"] != "lossy" {
		return 0, errOptimizeOptions
	}
	if len(opts) == 1 {
		return 80, nil
	}
	q, ok := opts["quality"].(int)
	if len(opts) != 2 || !ok || q < 1 || q > 100 {
		return 0, errOptimizeOptions
	}
	return q, nil
}
