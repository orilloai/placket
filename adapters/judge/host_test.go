package judge_test

import (
	"errors"
	"testing"

	"github.com/orilloai/placket/adapters/judge"
)

// TestAHostOfDigitsIsNoHost reads configs whose host ends in a label of digits alone: a short form
// of an IPv4 literal, or a name no DNS name can be. Each is config-host.
func TestAHostOfDigitsIsNoHost(t *testing.T) {
	t.Parallel()
	for _, h := range []string{"127.1", "10.0.1", "h.123", "h.example.1:443"} {
		cfg, hash, err := judge.ReadConfig(configOf(t, map[string]any{"host": h}))
		var je *judge.Error
		if !errors.As(err, &je) || je.Code != judge.CodeConfigHost || hash != "" || cfg != (judge.Config{}) {
			t.Fatalf("%s: got %+v, %q, %v; want config-host", h, cfg, hash, err)
		}
	}
}
