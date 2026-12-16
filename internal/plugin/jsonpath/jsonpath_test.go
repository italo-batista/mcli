package jsonpath

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const doc = `{
  "items": [
    {"metadata": {"name": "a", "namespace": "shop"},
     "status": {"containerStatuses": [{"state": {"waiting": {"reason": "CrashLoopBackOff"}}}, {"state": {"running": {}}}],
                "restarts": 3, "ready": false}},
    {"metadata": {"name": "b"}, "status": {}}
  ],
  "spec": {"containers": [{"image": "x"}, {"image": "y"}]}
}`

func decode(t *testing.T) any {
	var v any
	if err := json.Unmarshal([]byte(doc), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEval(t *testing.T) {
	v := decode(t)
	cases := []struct {
		path string
		want []string
	}{
		{"items[].metadata.name", []string{"a", "b"}},
		{"items[].metadata.namespace", []string{"shop"}},
		{"items[0].status.containerStatuses[].state.waiting.reason", []string{"CrashLoopBackOff"}},
		{"spec.containers[1].image", []string{"y"}},
		{"spec.containers[5].image", nil},
		{"items[0].status.restarts", []string{"3"}},
		{"items[0].status.ready", []string{"false"}},
		{"missing.key", nil},
		{"items[].metadata", nil}, // objects are skipped by Strings
	}
	for _, c := range cases {
		got := MustCompile(c.path).Strings(v)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestIdentityAndItems(t *testing.T) {
	v := decode(t)
	if got := MustCompile("").Eval(v); len(got) != 1 {
		t.Fatalf("identity returned %d values", len(got))
	}
	if got := MustCompile("items[]").Eval(v); len(got) != 2 {
		t.Fatalf("items[] returned %d values", len(got))
	}
}

func TestCompileErrors(t *testing.T) {
	bad := []string{"a..b", "a[", "a[x]", "a b", "$.a", "a[?(@.x)]", strings.Repeat("a.", 12) + "a", "a[12345]"}
	for _, p := range bad {
		if _, err := Compile(p); err == nil {
			t.Errorf("%q compiled", p)
		}
	}
}

func TestNonObjectTraversal(t *testing.T) {
	var v any
	_ = json.Unmarshal([]byte(`{"a": "str", "b": [1,2]}`), &v)
	if got := MustCompile("a.b").Eval(v); len(got) != 0 {
		t.Fatal("traversed into a string")
	}
	if got := MustCompile("b[].c").Eval(v); len(got) != 0 {
		t.Fatal("traversed into numbers")
	}
}
