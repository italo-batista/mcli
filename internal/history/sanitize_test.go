package history

import (
	"bufio"
	"os"
	"strings"
	"testing"
)

func readLines(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		l := s.Text()
		if strings.TrimSpace(l) == "" || strings.HasPrefix(l, "#") {
			continue
		}
		out = append(out, l)
	}
	return out
}

func TestSanitizeSecretCorpus(t *testing.T) {
	lines := readLines(t, "testdata/secrets.txt")
	if len(lines) < 30 {
		t.Fatalf("corpus too small: %d", len(lines))
	}
	for _, l := range lines {
		parts := strings.SplitN(l, " ||| ", 2)
		cmd, secret := parts[0], parts[1]
		got := Sanitize(cmd)
		if strings.Contains(got, secret) {
			t.Errorf("secret %q survived:\n in:  %s\n out: %s", secret, cmd, got)
		}
		if !strings.Contains(got, Redacted) {
			t.Errorf("no redaction marker in %q", got)
		}
	}
}

func TestSanitizeBenignUnchanged(t *testing.T) {
	for _, l := range readLines(t, "testdata/benign.txt") {
		if got := Sanitize(l); got != l {
			t.Errorf("benign line changed:\n in:  %s\n out: %s", l, got)
		}
	}
}

func TestSanitizeKeepsStructure(t *testing.T) {
	got := Sanitize("docker login -p hunter2 registry.example.com")
	if got != "docker login -p <redacted> registry.example.com" {
		t.Fatalf("got %q", got)
	}
	got = Sanitize("docker run -e DB_PASSWORD=x1 -e MODE=prod img")
	if got != "docker run -e DB_PASSWORD=<redacted> -e MODE=prod img" {
		t.Fatalf("got %q", got)
	}
}
