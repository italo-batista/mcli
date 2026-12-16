package main_test

// End-to-end validation of the interactive quickstart scenarios (quickstart.md 1, 2, 5,
// 6, 7, 9): the real mcli binary runs inside a pseudo-terminal against the fake
// docker/kubectl CLIs and a local file:// registry. No network, no real cluster.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/creack/pty"

	"github.com/italo-batista/mcli/internal/registry"
	"github.com/italo-batista/mcli/internal/testutil"
)

var ansi = regexp.MustCompile(`\x1b\[[0-9;?<>=]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(\x07|\x1b\\)|\x1b[()][A-Z0-9]|\x1b[=>78DEHM]`)

type qsEnv struct {
	t       *testing.T
	bin     string
	home    string
	path    string
	baseEnv []string
}

func newQS(t *testing.T) *qsEnv {
	if testing.Short() {
		t.Skip("end-to-end session test")
	}
	root := testutil.RepoRoot(t)
	dir := t.TempDir()
	bin := filepath.Join(dir, "mcli")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/mcli")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build mcli: %v\n%s", err, out)
	}
	fake := testutil.BuildFakeCLI(t, "docker", "kubectl")
	dist := t.TempDir()
	if _, err := registry.BuildDist(filepath.Join(root, "registry-seed", "plugins"), dist, "", time.Unix(0, 0).UTC()); err != nil {
		t.Fatal(err)
	}
	e := &qsEnv{t: t, bin: bin, home: t.TempDir(), path: fake + ":/usr/bin:/bin"}
	e.baseEnv = []string{"MCLI_HOME=" + e.home, "PATH=" + e.path, "HOME=" + e.home, "SHELL=/bin/sh",
		"TERM=xterm-256color", "LANG=en_US.UTF-8", "FAKECLI_SCENARIO=crashloop"}
	e.run("config", "set", "registry.url", "file://"+filepath.Join(dist, "index.json"))
	return e
}

func (e *qsEnv) run(args ...string) string {
	e.t.Helper()
	c := exec.Command(e.bin, args...)
	c.Env = e.baseEnv
	out, err := c.CombinedOutput()
	if err != nil {
		e.t.Fatalf("mcli %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// session is a running interactive mcli inside a PTY.
type session struct {
	t    *testing.T
	ptmx *os.File
	cmd  *exec.Cmd
	mu   sync.Mutex
	buf  bytes.Buffer
	done chan struct{}
}

func (e *qsEnv) start(extraEnv ...string) *session {
	e.t.Helper()
	c := exec.Command(e.bin)
	c.Env = append(append([]string(nil), e.baseEnv...), extraEnv...)
	c.Dir = e.home
	ptmx, err := pty.StartWithSize(c, &pty.Winsize{Rows: 40, Cols: 140})
	if err != nil {
		e.t.Fatal(err)
	}
	s := &session{t: e.t, ptmx: ptmx, cmd: c, done: make(chan struct{})}
	go func() {
		defer close(s.done)
		b := make([]byte, 4096)
		for {
			n, err := ptmx.Read(b)
			if n > 0 {
				s.mu.Lock()
				s.buf.Write(b[:n])
				s.mu.Unlock()
			}
			if err != nil {
				return
			}
		}
	}()
	e.t.Cleanup(func() {
		_ = c.Process.Kill()
		_ = ptmx.Close()
	})
	s.waitFor("type `help`")
	return s
}

func (s *session) screen() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ansi.ReplaceAllString(s.buf.String(), "")
}

// mark returns the current output length; waitAfter only looks at newer output.
func (s *session) mark() int { return len(s.screen()) }

func (s *session) waitFor(text string) { s.waitAfter(0, text) }

func (s *session) waitAfter(from int, text string) string {
	s.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		sc := s.screen()
		if from > len(sc) {
			from = len(sc)
		}
		if strings.Contains(sc[from:], text) {
			return sc[from:]
		}
		if time.Now().After(deadline) {
			s.t.Fatalf("timeout waiting for %q; recent output:\n%s", text, tail(sc, 2500))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}

func (s *session) send(keys string) {
	s.t.Helper()
	if _, err := s.ptmx.Write([]byte(keys)); err != nil {
		s.t.Fatal(err)
	}
}

// typeLine types text slowly enough for the UI to process each key, then Enter.
func (s *session) typeLine(text string) {
	for _, r := range text {
		s.send(string(r))
		time.Sleep(5 * time.Millisecond)
	}
	s.send("\r")
}

// do runs one command line, waits for expect in its output and then for the next
// suggestion panel rendered after the command. It returns the output after expect.
func (s *session) do(text, expect string) string {
	s.t.Helper()
	m := s.mark()
	s.typeLine(text)
	s.waitAfter(m, expect)
	at := m + strings.Index(s.screen()[m:], expect)
	return s.waitAfter(at, "Alt+1..5")
}

func (s *session) exit() {
	s.t.Helper()
	s.typeLine("exit")
	waited := make(chan error, 1)
	go func() { waited <- s.cmd.Wait() }()
	select {
	case err := <-waited:
		if err != nil {
			s.t.Fatalf("mcli exit: %v", err)
		}
	case <-time.After(10 * time.Second):
		s.t.Fatalf("session did not exit; output:\n%s", tail(s.screen(), 1500))
	}
}

func TestQuickstartInteractive(t *testing.T) {
	e := newQS(t)

	// Scenario 1: docker only → no kubectl completion or suggestion.
	e.run("init", "--plugins", "docker", "--yes")
	s := e.start()
	m := s.mark()
	s.send("kub")
	time.Sleep(400 * time.Millisecond)
	if strings.Contains(s.screen()[m:], "kubectl") {
		t.Fatalf("kubectl completed with only docker installed:\n%s", tail(s.screen(), 800))
	}
	s.send("\x03") // Ctrl-C clears the line, never exits
	out := s.do("docker ps", "CONTAINER ID")
	if strings.Contains(out, "[1] kubectl") {
		t.Fatal("kubectl suggested with only docker installed")
	}
	s.exit()

	// Scenario 2: add kubectl → failing pod prioritized; Alt+1 fills, Enter runs.
	e.run("add", "plugin", "kubectl")
	s = e.start()
	out = s.do("kubectl get pods", "RESTARTS")
	if !regexp.MustCompile(`\[1\] kubectl (logs( --previous)?|describe pod) (api-7f9c6d5b4-x2k8p|worker-2|migrate-job-abc12) -n shop`).MatchString(out) {
		t.Fatalf("top suggestion does not target a failing pod:\n%s", tail(out, 1500))
	}
	m = s.mark()
	s.send("\x1b1") // Alt+1
	time.Sleep(300 * time.Millisecond)
	if strings.Contains(s.screen()[m:], "panic: config missing") || strings.Contains(s.screen()[m:], "Name:") {
		t.Fatal("Alt+1 executed the suggestion")
	}
	s.send("\r")
	s.waitAfter(m, "Alt+1..5")
	if !strings.Contains(s.screen()[m:], "panic: config missing") && !strings.Contains(s.screen()[m:], "kubectl describe pod") {
		t.Fatalf("filled suggestion did not run on Enter:\n%s", tail(s.screen()[m:], 1200))
	}

	// Scenario 6: interactive and streaming commands keep the session alive.
	m = s.mark()
	s.typeLine("docker exec -it api sh")
	s.waitAfter(m, "/ # ")
	m = s.mark()
	s.typeLine("hello")
	s.waitAfter(m, "echo: hello")
	m = s.mark()
	s.typeLine("exit")
	s.waitAfter(m, "Alt+1..5")
	m = s.mark()
	s.typeLine("docker logs -f api")
	s.waitAfter(m, "api | log line") // stream output (not the "log lines" completion hint)
	s.send("\x03")                   // Ctrl-C reaches the child only
	s.waitAfter(m, "exit status 130")
	s.waitAfter(m, "Alt+1..5")
	s.do("echo still-alive", "still-alive")

	// Scenario 9: passthrough and built-ins.
	m = s.mark()
	s.typeLine("cd /tmp")
	time.Sleep(200 * time.Millisecond)
	s.do("pwd | cat", "/tmp\r\n")

	s.exit()

	// Scenario 7: personalization + sanitization (healthy containers, so no failing
	// entity outranks the learned transition).
	s = e.start("FAKECLI_SCENARIO=healthy")
	for i := 0; i < 5; i++ {
		s.do("docker ps", "CONTAINER ID")
		s.do("docker stats --no-stream", "MEM USAGE")
	}
	out = s.do("docker ps", "CONTAINER ID")
	if !strings.Contains(out, "[1] docker stats") {
		t.Fatalf("docker stats not promoted after 5 repetitions:\n%s", tail(out, 1500))
	}
	s.do("docker login -p hunter2 reg.io", "reg.io: ok")
	s.exit()
	hist, err := os.ReadFile(filepath.Join(e.home, "data", "history.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(hist, []byte("hunter2")) || !bytes.Contains(hist, []byte("<redacted>")) {
		t.Fatalf("history not sanitized:\n%s", hist)
	}
	if prof, err := os.ReadFile(filepath.Join(e.home, "data", "profile.json")); err != nil || !bytes.Contains(prof, []byte(`"docker stats"`)) {
		t.Fatalf("profile not flushed on exit: %v\n%s", err, prof)
	}

	// Scenario 5: daemon down → completion stays responsive and a notice appears.
	s = e.start("FAKECLI_SCENARIO=daemon_down")
	m = s.mark()
	start := time.Now()
	s.send("docker lo")
	s.waitAfter(m, "docker logs")
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("completion took %v with the daemon down", d)
	}
	s.waitAfter(m, "⚠")
	s.send("\x03")
	s.exit()
}
