package cli_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/history"
)

func seedHistory(t *testing.T, e *env) {
	t.Helper()
	d := e.dirs()
	if err := d.Ensure(); err != nil {
		t.Fatal(err)
	}
	if err := history.NewStore(d.HistoryFile(), 0).Append(history.Record{TS: time.Now(), Line: "docker ps", Plugin: "docker", Signature: "docker ps"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.ProfileFile(), []byte(`{"schema_version":1,"unigrams":{"docker ps":3}}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryClear(t *testing.T) {
	e := newEnv(t)
	seedHistory(t, e)
	out := e.mustRun("history", "clear", "--yes")
	if !strings.Contains(out, "cleared") {
		t.Fatalf("out %q", out)
	}
	if recs, _ := history.NewStore(e.dirs().HistoryFile(), 0).ReadAll(); len(recs) != 0 {
		t.Fatalf("history kept %v", recs)
	}
	if _, err := os.Stat(e.dirs().ProfileFile()); !os.IsNotExist(err) {
		t.Fatal("profile kept")
	}
}

func TestHistoryClearNeedsConfirmation(t *testing.T) {
	e := newEnv(t)
	seedHistory(t, e)
	if code := e.run("history", "clear"); code != 2 || !strings.Contains(e.lastErr, "--yes") {
		t.Fatalf("non-tty: code %d err %q", code, e.lastErr)
	}
	e.isTTY, e.stdin = true, "n\n"
	if code := e.run("history", "clear"); code != 1 {
		t.Fatalf("declined: code %d", code)
	}
	if _, err := os.Stat(e.dirs().ProfileFile()); err != nil {
		t.Fatal("profile removed although declined")
	}
	e.stdin = "y\n"
	e.mustRun("history", "clear")
	if _, err := os.Stat(e.dirs().ProfileFile()); !os.IsNotExist(err) {
		t.Fatal("profile kept after confirmation")
	}
}
