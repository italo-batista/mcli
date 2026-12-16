package plugin_test

import (
	"context"
	"errors"
	"sort"
	"testing"
	"time"

	"github.com/italo-batista/mcli/internal/core"
	"github.com/italo-batista/mcli/internal/plugin"
	"github.com/italo-batista/mcli/internal/testutil"
)

func load(t *testing.T, name string, r core.Runner) *plugin.Plugin {
	t.Helper()
	p, err := plugin.Load(testutil.ReadFile(t, "internal/plugin/testdata/"+name+".json"), r)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func fixture(t *testing.T, name string) []byte {
	return testutil.ReadFile(t, "internal/plugin/testdata/"+name)
}

func probeOf(p core.CLIPlugin, kind core.EntityKind) core.EntityProbe {
	for _, pr := range append(p.Probes(), p.ContextProbes()...) {
		if pr.Kind() == kind {
			return pr
		}
	}
	return nil
}

func byName(ents []core.Entity) map[string]core.Entity {
	m := map[string]core.Entity{}
	for _, e := range ents {
		m[e.Name] = e
	}
	return m
}

func TestDockerPsParser(t *testing.T) {
	r := testutil.NewFakeRunner()
	r.Set([]string{"docker", "ps", "-a", "--format", "{{json .}}"}, testutil.Response{Stdout: fixture(t, "docker_ps.jsonl")})
	p := load(t, "docker", r)
	ents, err := probeOf(p, "container").Discover(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	m := byName(ents)
	if len(m) != 5 {
		t.Fatalf("got %d containers", len(m))
	}
	want := map[string]bool{"db": false, "api": false, "worker": true, "oneshot": false, "proxy": true}
	for name, failing := range want {
		e, ok := m[name]
		if !ok {
			t.Fatalf("missing %s", name)
		}
		if e.Failing != failing {
			t.Errorf("%s failing=%v (state %q, attrs %v), want %v", name, e.Failing, e.State, e.Attrs, failing)
		}
		if e.Kind != "container" || e.Plugin != "docker" || e.SeenAt.IsZero() {
			t.Errorf("bad entity %+v", e)
		}
	}
	if m["worker"].State != "Exited (1) 3 minutes ago" || m["api"].Attrs["image"] != "shop/api:1.4" {
		t.Fatalf("fields not extracted: %+v", m["worker"])
	}
}

func TestDockerImagesLinesParser(t *testing.T) {
	r := testutil.NewFakeRunner()
	r.Set([]string{"docker", "images", "--format", "{{.Repository}}:{{.Tag}}"}, testutil.Response{Stdout: fixture(t, "docker_images.txt")})
	ents, err := probeOf(load(t, "docker", r), "image").Discover(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		names = append(names, e.Name)
	}
	sort.Strings(names)
	if len(names) != 4 || names[0] != "nginx:latest" {
		t.Fatalf("images %v (<none> must be skipped)", names)
	}
}

func TestKubectlPodsCrashLoop(t *testing.T) {
	r := testutil.NewFakeRunner()
	r.Set([]string{"kubectl", "get", "pods", "-n", "shop", "-o", "json"}, testutil.Response{Stdout: fixture(t, "kubectl_pods_crashloop.json")})
	ents, err := probeOf(load(t, "kubectl", r), "pod").Discover(context.Background(), "shop")
	if err != nil {
		t.Fatal(err)
	}
	m := byName(ents)
	want := map[string]bool{
		"api-7f9c6d5b4-x2k8p": true,  // CrashLoopBackOff
		"web-1":               false, // running
		"worker-2":            true,  // ImagePullBackOff
		"migrate-job-abc12":   true,  // phase Failed / terminated Error
		"cron-ok-xyz":         false, // Succeeded
	}
	for name, failing := range want {
		e, ok := m[name]
		if !ok {
			t.Fatalf("missing pod %s", name)
		}
		if e.Failing != failing {
			t.Errorf("%s failing=%v (state=%q attrs=%v), want %v", name, e.Failing, e.State, e.Attrs, failing)
		}
		if e.Scope != "shop" {
			t.Errorf("%s scope=%q", name, e.Scope)
		}
	}
	if m["api-7f9c6d5b4-x2k8p"].State != "CrashLoopBackOff" {
		t.Fatalf("state %q", m["api-7f9c6d5b4-x2k8p"].State)
	}
}

func TestKubectlDefaultScopeAndContext(t *testing.T) {
	r := testutil.NewFakeRunner()
	r.Set([]string{"kubectl", "get", "pods", "-n", "default", "-o", "json"}, testutil.Response{Stdout: []byte(`{"items":[]}`)})
	r.Set([]string{"kubectl", "config", "view", "--minify", "-o", "json"}, testutil.Response{Stdout: fixture(t, "kubectl_config_view.json")})
	r.Set([]string{"kubectl", "get", "namespaces", "-o", "json"}, testutil.Response{Stdout: fixture(t, "kubectl_namespaces.json")})
	p := load(t, "kubectl", r)
	if _, err := probeOf(p, "pod").Discover(context.Background(), ""); err != nil {
		t.Fatalf("default scope not applied: %v", err)
	}
	ctxs, err := probeOf(p, "context").Discover(context.Background(), "")
	if err != nil || len(ctxs) != 1 || ctxs[0].Name != "dev" || ctxs[0].Attrs["namespace"] != "shop" {
		t.Fatalf("context %+v err %v", ctxs, err)
	}
	ns, _ := probeOf(p, "namespace").Discover(context.Background(), "")
	if len(ns) != 3 {
		t.Fatalf("namespaces %+v", ns)
	}
}

func TestProbeErrorClasses(t *testing.T) {
	podArgv := []string{"kubectl", "get", "pods", "-n", "shop", "-o", "json"}
	cases := []struct {
		name  string
		setup func(r *testutil.FakeRunner)
		ctx   func() (context.Context, context.CancelFunc)
		scope string
		want  core.ProbeErrorClass
	}{
		{"binary missing", func(r *testutil.FakeRunner) { r.SetMissing("kubectl", true) }, nil, "shop", core.ProbeBinaryMissing},
		{"unreachable", func(r *testutil.FakeRunner) {
			r.Set(podArgv, testutil.Response{Stderr: []byte("The connection to the server 127.0.0.1:6443 was refused - did you specify the right host or port?"), Err: errors.New("exit status 1")})
		}, nil, "shop", core.ProbeUnreachable},
		{"forbidden", func(r *testutil.FakeRunner) {
			r.Set(podArgv, testutil.Response{Stderr: []byte(`Error from server (Forbidden): pods is forbidden: User "x" cannot list resource "pods"`), Err: errors.New("exit status 1")})
		}, nil, "shop", core.ProbePermission},
		{"timeout", func(r *testutil.FakeRunner) {
			r.Set(podArgv, testutil.Response{Stdout: []byte(`{}`), Delay: time.Second})
		}, func() (context.Context, context.CancelFunc) {
			return context.WithTimeout(context.Background(), 20*time.Millisecond)
		}, "shop", core.ProbeTimeout},
		{"parse error", func(r *testutil.FakeRunner) { r.Set(podArgv, testutil.Response{Stdout: []byte(`{not json`)}) }, nil, "shop", core.ProbeParseError},
		{"invalid scope", func(r *testutil.FakeRunner) {}, nil, "Bad;Scope", core.ProbeFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := testutil.NewFakeRunner()
			tc.setup(r)
			ctx, cancel := context.Background(), context.CancelFunc(func() {})
			if tc.ctx != nil {
				ctx, cancel = tc.ctx()
			}
			defer cancel()
			_, err := probeOf(load(t, "kubectl", r), "pod").Discover(ctx, tc.scope)
			var pe *core.ProbeError
			if !errors.As(err, &pe) || pe.Class != tc.want {
				t.Fatalf("got %v, want class %s", err, tc.want)
			}
			if pe.Notice() == "" {
				t.Fatal("empty notice")
			}
		})
	}
}

func TestDockerDaemonDown(t *testing.T) {
	r := testutil.NewFakeRunner()
	r.Set([]string{"docker", "ps", "-a", "--format", "{{json .}}"}, testutil.Response{
		Stderr: []byte("Cannot connect to the Docker daemon at unix:///var/run/docker.sock. Is the docker daemon running?"),
		Err:    errors.New("exit status 1")})
	_, err := probeOf(load(t, "docker", r), "container").Discover(context.Background(), "")
	var pe *core.ProbeError
	if !errors.As(err, &pe) || pe.Class != core.ProbeUnreachable {
		t.Fatalf("got %v", err)
	}
}

func TestEntityCap(t *testing.T) {
	r := testutil.NewFakeRunner()
	var b []byte
	for i := 0; i < plugin.MaxEntitiesPerProbe+50; i++ {
		b = append(b, []byte(`{"Names":"c`+itoa(i)+`","Status":"Up","State":"running"}`+"\n")...)
	}
	r.Set([]string{"docker", "ps", "-a", "--format", "{{json .}}"}, testutil.Response{Stdout: b})
	ents, err := probeOf(load(t, "docker", r), "container").Discover(context.Background(), "")
	if err != nil || len(ents) != plugin.MaxEntitiesPerProbe {
		t.Fatalf("got %d err %v", len(ents), err)
	}
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	var s []byte
	for i > 0 {
		s = append([]byte{byte('0' + i%10)}, s...)
		i /= 10
	}
	return string(s)
}
