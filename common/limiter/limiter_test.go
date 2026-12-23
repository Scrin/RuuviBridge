package limiter

import (
	"testing"
	"time"

	"github.com/barcar/RuuviBridge/parser"
)

func TestCheck(t *testing.T) {
	limiter := New(time.Hour)
	first := parser.Measurement{CommonData: parser.CommonData{Mac: "AA:BB"}}
	if !limiter.Check(first) {
		t.Fatal("first measurement should pass")
	}
	if limiter.Check(first) {
		t.Fatal("measurement within interval should be limited")
	}
	if !limiter.Check(parser.Measurement{CommonData: parser.CommonData{Mac: "CC:DD"}}) {
		t.Fatal("a different tag should have an independent interval")
	}
	if !New(0).Check(first) || !New(-time.Second).Check(first) {
		t.Fatal("nonpositive interval should allow immediate measurements")
	}
}
