package entities_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/entities"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/telemetry"
	"github.com/italo-batista/mcli/internal/testutil"
)

var (
	podArgv = []string{"kubectl", "get", "pods", "-n", "shop", "-o", "json"}
	ctxArgv = []string{"kubectl", "config", "view", "--minify", "-o", "json"}
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func setup(t *testing.T) (*entities.Manager, *testutil.FakeRunner, *clock) {
	t.Helper()
	r := testutil.NewFakeRunner()
	r.Set(podArgv, testutil.Response{Stdout: testutil.ReadFile(t, "internal/plugin/testdata/kubectl_pods_crashloop.json")})
	r.Set(ctxArgv, testutil.Response{Stdout: testutil.ReadFile(t, "internal/plugin/testdata/kubectl_config_view.json")})
	p, err := plugin.Load(testutil.ReadFile(t, "internal/plugin/testdata/kubectl.json"), r)
	if err != nil {
		t.Fatal(err)
	}
	c := &clock{t: time.Unix(1_000_000, 0)}
	m := entities.NewManager([]core.CLIPlugin{p}, entities.Options{
		TTL: 5 * time.Second, Timeout: 500 * time.Millisecond, Now: c.now, Metrics: telemetry.NewRegistry(),
	})
	t.Cleanup(m.Close)
	return m, r, c
}

func TestGetNeverBlocksAndRefreshesOnce(t *testing.T) {
	m, r, _ := setup(t)
	r.Set(podArgv, testutil.Response{Stdout: testutil.ReadFile(t, "internal/plugin/testdata/kubectl_pods_crashloop.json"), Delay: 50 * time.Millisecond})
	start := time.Now()
	for i := 0; i < 20; i++ {
		snap := m.Get("kubectl", "pod", "shop")
		if len(snap.Entities) != 0 {
			t.Fatal("unexpected data before refresh")
		}
	}
	if time.Since(start) > 20*time.Millisecond {
		t.Fatalf("Get blocked for %v", time.Since(start))
	}
	m.Wait()
	if n := r.CallCount(podArgv); n != 1 {
		t.Fatalf("probe ran %d times, want 1 (deduplicated)", n)
	}
	snap := m.Get("kubectl", "pod", "shop")
	if len(snap.Entities) != 5 || snap.Stale || snap.Err != nil {
		t.Fatalf("snapshot %+v", snap)
	}
}

func TestTTLExpiryServesStaleAndRefreshes(t *testing.T) {
	m, r, c := setup(t)
	m.Get("kubectl", "pod", "shop")
	m.Wait()
	c.add(6 * time.Second)
	snap := m.Get("kubectl", "pod", "shop")
	if !snap.Stale || len(snap.Entities) != 5 {
		t.Fatalf("expected stale data, got %+v", snap)
	}
	m.Wait()
	if r.CallCount(podArgv) != 2 {
		t.Fatalf("calls %d", r.CallCount(podArgv))
	}
	if snap := m.Get("kubectl", "pod", "shop"); snap.Stale {
		t.Fatal("still stale after refresh")
	}
}

func TestTimeoutKeepsPreviousDataAndNotifies(t *testing.T) {
	m, r, c := setup(t)
	m.Get("kubectl", "pod", "shop")
	m.Wait()
	r.Set(podArgv, testutil.Response{Stdout: []byte(`{}`), Delay: 3 * time.Second})
	c.add(6 * time.Second)
	m.Get("kubectl", "pod", "shop")
	m.Wait()
	snap := m.Get("kubectl", "pod", "shop")
	var pe *core.ProbeError
	if !errors.As(snap.Err, &pe) || pe.Class != core.ProbeTimeout || len(snap.Entities) != 5 || !snap.Stale {
		t.Fatalf("snapshot %+v", snap)
	}
	if n := recvNotice(t, m); n.Clear || n.Plugin != "kubectl" || n.Text == "" {
		t.Fatalf("notice %+v", n)
	}
}

func TestUnreachableThenRecovered(t *testing.T) {
	m, r, c := setup(t)
	r.Set(podArgv, testutil.Response{Stderr: []byte("The connection to the server 127.0.0.1:6443 was refused"), Err: errors.New("exit status 1")})
	m.Get("kubectl", "pod", "shop")
	m.Wait()
	var pe *core.ProbeError
	if snap := m.Get("kubectl", "pod", "shop"); !errors.As(snap.Err, &pe) || pe.Class != core.ProbeUnreachable {
		t.Fatalf("snapshot %+v", snap)
	}
	if n := recvNotice(t, m); n.Clear {
		t.Fatal("first notice should be an error")
	}
	// Cluster comes back: next refresh clears the notice automatically.
	r.Set(podArgv, testutil.Response{Stdout: testutil.ReadFile(t, "internal/plugin/testdata/kubectl_pods_crashloop.json")})
	c.add(6 * time.Second)
	m.Get("kubectl", "pod", "shop")
	m.Wait()
	if n := recvNotice(t, m); !n.Clear || n.Plugin != "kubectl" {
		t.Fatalf("expected clear notice, got %+v", n)
	}
	if snap := m.Get("kubectl", "pod", "shop"); snap.Err != nil || len(snap.Entities) != 5 {
		t.Fatalf("snapshot %+v", snap)
	}
}

func TestBinaryMissingThenFound(t *testing.T) {
	m, r, c := setup(t)
	r.SetMissing("kubectl", true)
	m.Get("kubectl", "pod", "shop")
	m.Wait()
	var pe *core.ProbeError
	if snap := m.Get("kubectl", "pod", "shop"); !errors.As(snap.Err, &pe) || pe.Class != core.ProbeBinaryMissing {
		t.Fatalf("snapshot %+v", snap)
	}
	r.SetMissing("kubectl", false)
	c.add(6 * time.Second)
	m.Get("kubectl", "pod", "shop")
	m.Wait()
	if snap := m.Get("kubectl", "pod", "shop"); snap.Err != nil {
		t.Fatalf("not recovered: %+v", snap)
	}
}

func TestActiveScopeAndRefreshWait(t *testing.T) {
	m, _, _ := setup(t)
	if s := m.ActiveScope("kubectl"); s != "" {
		t.Fatalf("scope before refresh %q", s)
	}
	m.RefreshWait(context.Background(), "kubectl", []string{"shop"}, time.Second)
	if s := m.ActiveScope("kubectl"); s != "shop" {
		t.Fatalf("active scope %q", s)
	}
	if snap := m.Get("kubectl", "pod", "shop"); len(snap.Entities) != 5 {
		t.Fatalf("RefreshWait did not load pods: %+v", snap)
	}
}

func TestRefreshWaitRespectsBudget(t *testing.T) {
	m, r, _ := setup(t)
	r.Set(podArgv, testutil.Response{Stdout: []byte(`{"items":[]}`), Delay: 80 * time.Millisecond})
	start := time.Now()
	m.RefreshWait(context.Background(), "kubectl", []string{"shop"}, 20*time.Millisecond)
	if el := time.Since(start); el > 60*time.Millisecond {
		t.Fatalf("RefreshWait exceeded budget: %v", el)
	}
	m.Wait()
}

func TestUnknownPluginOrKind(t *testing.T) {
	m, _, _ := setup(t)
	if snap := m.Get("docker", "container", ""); len(snap.Entities) != 0 || snap.Err != nil {
		t.Fatalf("snapshot %+v", snap)
	}
	if snap := m.Get("kubectl", "node", ""); len(snap.Entities) != 0 {
		t.Fatalf("snapshot %+v", snap)
	}
}

func TestConcurrentAccess(t *testing.T) {
	m, _, c := setup(t)
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 50; j++ {
				m.Get("kubectl", "pod", fmt.Sprintf("ns%d", j%3))
				m.ActiveScope("kubectl")
				if j%10 == 0 {
					c.add(time.Second)
					m.Refresh("kubectl", "shop")
				}
			}
		}(i)
	}
	wg.Wait()
	m.Wait()
}

func TestContextKindServedFromContextProbe(t *testing.T) {
	m, _, _ := setup(t)
	m.Get("kubectl", core.KindContext, "")
	m.Wait()
	snap := m.Get("kubectl", core.KindContext, "")
	if len(snap.Entities) != 1 || snap.Entities[0].Name != "dev" {
		t.Fatalf("contexts %+v", snap)
	}
}

// recvNotice waits for a notice without ever hanging the test binary.
func recvNotice(t *testing.T, m *entities.Manager) entities.Notice {
	t.Helper()
	select {
	case n := <-m.Notices():
		return n
	case <-time.After(5 * time.Second):
		t.Fatal("no notice emitted")
		return entities.Notice{}
	}
}

func TestFailingProbeBacksOff(t *testing.T) {
	m, r, c := setup(t)
	r.Set(podArgv, testutil.Response{Stderr: []byte("The connection to the server 127.0.0.1:6443 was refused"), Err: errors.New("exit status 1")})
	for i := 0; i < 10; i++ {
		m.Get("kubectl", "pod", "shop")
		m.Wait()
	}
	if n := r.CallCount(podArgv); n != 1 {
		t.Fatalf("failing probe retried %d times within one TTL", n)
	}
	c.add(6 * time.Second)
	m.Get("kubectl", "pod", "shop")
	m.Wait()
	if n := r.CallCount(podArgv); n != 2 {
		t.Fatalf("no retry after TTL: %d", n)
	}
	m.Refresh("kubectl", "shop") // explicit refresh after a command is never throttled
	m.Wait()
	if n := r.CallCount(podArgv); n != 3 {
		t.Fatalf("explicit refresh skipped: %d", n)
	}
}
