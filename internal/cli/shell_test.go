package cli_test

import (
	"strings"
	"testing"
)

func TestShellRequiresTTY(t *testing.T) {
	e := newEnv(t)
	for _, args := range [][]string{nil, {"shell"}} {
		if code := e.run(args...); code != 2 || !strings.Contains(e.lastErr, "needs a terminal") {
			t.Fatalf("mcli %v: code %d stderr %q", args, code, e.lastErr)
		}
	}
}
