package convert

import (
	"errors"
	"testing"
)

func TestCutoutOptions(t *testing.T) {
	for _, tc := range []struct{ raw, want string }{
		{"", "transparent"}, {`{}`, "transparent"}, {`{"background":"#a123C4"}`, "#a123C4"},
		{`{"background":"transparent"}`, "transparent"}, {`{"background":"white"}`, "white"},
		{`null`, ""}, {`{"background":false}`, ""}, {`{"background":"#abcd"}`, ""},
		{`{"url":"file"}`, ""}, {`{"background":"white","background":"white"}`, ""},
	} {
		opts, err := CutoutOptions([]byte(tc.raw))
		if (err != nil) != (tc.want == "") {
			t.Errorf("%s: %v", tc.raw, err)
			continue
		}
		if err == nil {
			if got, _ := cutoutBackground(opts); got != tc.want {
				t.Errorf("got %q", got)
			}
		}
	}
}

func TestCutoutRequiresIsolationAndOwnOperation(t *testing.T) {
	c := CutoutConverter{Image: &LibvipsConverter{}}
	if !errors.Is(c.Preflight(t.Context()), ErrEngineSandboxUnavailable) {
		t.Fatal("unconfined model accepted")
	}
	r := NewRegistry()
	r.Register(c)
	for _, p := range c.Pairs() {
		if _, ok := r.LookupOp(OperationCutout, p.From, p.To); !ok {
			t.Error(p)
		}
		if _, ok := r.LookupOp(OperationConvert, p.From, p.To); ok {
			t.Error("leaked into conversion")
		}
	}
	if _, ok := r.LookupOp(OperationCutout, "jpg", "jpg"); ok {
		t.Fatal("jpeg output loses transparency")
	}
}
